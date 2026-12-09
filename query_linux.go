package main

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type linuxSocket struct {
	address string
	port    int
	inode   string
}

func query(port int) ([]listener, error) {
	return queryProc("/proc", port)
}

func queryProc(proc string, port int) ([]listener, error) {
	var sockets []linuxSocket
	for _, table := range []string{"tcp", "tcp6"} {
		path := filepath.Join(proc, "net", table)
		rows, err := readTCPTable(path, table == "tcp6", port)
		if err != nil {
			if table == "tcp6" && errors.Is(err, os.ErrNotExist) {
				continue // IPv6 can be disabled in the kernel.
			}
			if errors.Is(err, os.ErrPermission) {
				return nil, fmt.Errorf(tr("Permission denied reading %s.", "系统拒绝读取 %s。"), path)
			}
			return nil, fmt.Errorf(tr("Could not read %s (%w).", "无法读取 %s（%w）。"), path, err)
		}
		sockets = append(sockets, rows...)
	}
	if len(sockets) == 0 {
		return nil, nil
	}
	// Group by socket identity, not address. Several different TCP listeners
	// can reuse an endpoint, and forked processes can share one socket.
	owners := make(map[string][]listener)
	for _, sock := range sockets {
		owners["socket:["+sock.inode+"]"] = nil
	}
	findSocketOwners(proc, owners)
	var rows []listener
	for _, sock := range sockets {
		matches := owners["socket:["+sock.inode+"]"]
		if len(matches) == 0 {
			rows = append(rows, listener{address: sock.address, port: sock.port, pid: -1})
		}
		for _, row := range matches {
			row.address, row.port = sock.address, sock.port
			rows = append(rows, row)
		}
	}
	return rows, nil
}

func readTCPTable(path string, ipv6 bool, port int) ([]linuxSocket, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	lines := bufio.NewScanner(file)
	if !lines.Scan() || !strings.Contains(lines.Text(), "local_address") {
		if err := lines.Err(); err != nil {
			return nil, err
		}
		return nil, errors.New(tr("Unrecognized listener table header.", "无法识别监听表的表头"))
	}
	var rows []linuxSocket
	for lines.Scan() {
		fields := strings.Fields(lines.Text())
		if len(fields) < 10 {
			return nil, errors.New(tr("A listener record is missing fields.", "监听记录的字段不完整"))
		}
		if fields[3] != "0A" { // TCP_LISTEN
			continue
		}
		rawAddress, rawPort, ok := strings.Cut(fields[1], ":")
		localPort, err := strconv.ParseUint(rawPort, 16, 16)
		if !ok || err != nil {
			return nil, errors.New(tr("Unrecognized listening port.", "无法识别监听端口"))
		}
		if port != 0 && int(localPort) != port {
			continue
		}
		address, err := procAddress(rawAddress, ipv6)
		if err != nil {
			return nil, err
		}
		rows = append(rows, linuxSocket{address: address, port: int(localPort), inode: fields[9]})
	}
	return rows, lines.Err()
}

func procAddress(value string, ipv6 bool) (string, error) {
	size := 4
	if ipv6 {
		size = 16
	}
	if len(value) != size*2 {
		return "", errors.New(tr("Unexpected length for a listening address.", "无法识别监听地址的长度"))
	}
	raw := make([]byte, size)
	// procfs presents IPv4 and IPv6 as native-endian 32-bit words.
	for offset := 0; offset < size; offset += 4 {
		word, err := strconv.ParseUint(value[offset*2:offset*2+8], 16, 32)
		if err != nil {
			return "", errors.New(tr("Unrecognized listening address.", "无法识别监听地址"))
		}
		binary.NativeEndian.PutUint32(raw[offset:], uint32(word))
	}
	address, _ := netip.AddrFromSlice(raw)
	return address.String(), nil
}

func findSocketOwners(proc string, owners map[string][]listener) {
	processes, _ := os.ReadDir(proc)
	for _, process := range processes {
		pid, err := strconv.Atoi(process.Name())
		if err != nil || pid <= 0 {
			continue
		}
		dir := filepath.Join(proc, process.Name())
		fds, err := os.ReadDir(filepath.Join(dir, "fd"))
		if err != nil {
			continue // An unrelated process's permissions say nothing about the owner.
		}
		matches := make(map[string][]string)
		for _, fd := range fds {
			fdPath := filepath.Join(dir, "fd", fd.Name())
			target, err := os.Readlink(fdPath)
			if _, wanted := owners[target]; err == nil && wanted {
				matches[target] = append(matches[target], fdPath)
			}
		}
		if len(matches) == 0 {
			continue
		}
		row := linuxProcess(dir, pid)
		for target, paths := range matches {
			for _, path := range paths {
				// Check again after reading metadata in case the fd or PID was reused.
				if now, err := os.Readlink(path); err == nil && now == target {
					owners[target] = append(owners[target], row)
					break
				}
			}
		}
	}
}

func linuxProcess(dir string, pid int) listener {
	comm, _ := os.ReadFile(filepath.Join(dir, "comm"))
	name := strings.TrimSuffix(string(comm), "\n")
	exe, _ := os.Readlink(filepath.Join(dir, "exe"))
	if name == "" && exe != "" {
		name = filepath.Base(exe)
	}
	cwd, denied := linuxCWD(filepath.Join(dir, "cwd"))
	row := listener{pid: pid, name: name, cwd: cwd, denied: denied}
	switch name {
	case "docker-proxy", "rootlessport", "rootlesskit", "gvproxy", "slirp4netns", "vpnkit":
		row.forwarder = true
	}
	row.cwdOnly = !sameLinuxView(dir)
	if !row.cwdOnly {
		resolved := verifiedUnixExecutable(exe)
		if resolved != "" && sameLinuxFile(filepath.Join(dir, "exe"), resolved) {
			row.exePath = resolved
		}
	}
	if runtime := unixRuntime(row.exePath); !row.forwarder && runtime != "" {
		file, err := os.Open(filepath.Join(dir, "cmdline"))
		if err != nil {
			return row
		}
		defer file.Close()
		const maxArgs = 256 << 10
		raw, err := io.ReadAll(io.LimitReader(file, maxArgs+1))
		if err == nil && len(raw) <= maxArgs && len(raw) > 0 && raw[len(raw)-1] == 0 {
			argv := strings.Split(string(raw[:len(raw)-1]), "\x00")
			script, denied := verifiedUnixEntry(unixEntryArgument(runtime, argv))
			row.script, row.denied = script, row.denied || denied
		}
	}
	return row
}

// An absolute path in argv is only meaningful relative to the process root
// and its mount namespace. Skip the hint if either differs or is unreadable.
func sameLinuxView(dir string) bool {
	return sameLinuxFile(filepath.Join(dir, "ns/mnt"), filepath.Join(filepath.Dir(dir), "self/ns/mnt")) &&
		sameLinuxFile(filepath.Join(dir, "root"), "/")
}

func sameLinuxFile(left, right string) bool {
	a, err := os.Stat(left)
	if err != nil {
		return false
	}
	b, err := os.Stat(right)
	return err == nil && os.SameFile(a, b)
}

func linuxCWD(link string) (string, bool) {
	path, err := os.Readlink(link)
	if err != nil || !filepath.IsAbs(path) {
		return "", errors.Is(err, os.ErrPermission)
	}
	// A path from another mount namespace can point to a different project here.
	remote, err := os.Stat(link)
	if err != nil {
		return "", errors.Is(err, os.ErrPermission)
	}
	local, err := os.Stat(path)
	if err != nil {
		return "", errors.Is(err, os.ErrPermission)
	}
	if remote.IsDir() && os.SameFile(remote, local) {
		return path, false
	}
	return "", false
}
