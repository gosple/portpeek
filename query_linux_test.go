package main

import (
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestProcRowsRetainEveryListener(t *testing.T) {
	root := t.TempDir()
	mkdir := func(parts ...string) string {
		t.Helper()
		path := filepath.Join(append([]string{root}, parts...)...)
		if err := os.MkdirAll(path, 0755); err != nil {
			t.Fatal(err)
		}
		return path
	}
	write := func(path, data string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(data), 0644); err != nil {
			t.Fatal(err)
		}
	}
	link := func(target, path string) {
		t.Helper()
		if err := os.Symlink(target, path); err != nil {
			t.Fatal(err)
		}
	}
	netDir := mkdir("net")
	if _, err := queryProc(root, 3000); err == nil {
		t.Fatal("missing IPv4 table reported as an empty result")
	}
	header := "sl local_address rem_address st tx_queue tr retrnsmt uid timeout inode\n"
	tcpPath := filepath.Join(netDir, "tcp")
	write(tcpPath, header+"0: 00000000:0BB8 00000000:0000 01 0:0 0:0 0 0 0 99\n")
	if rows, err := queryProc(root, 3000); err != nil || len(rows) != 0 {
		t.Fatalf("established connection: rows=%v err=%v", rows, err)
	}
	write(tcpPath, header+
		"0: 00000000:0BB8 00000000:0000 0A 0:0 0:0 0 0 0 101\n"+
		"1: 00000000:0BB8 00000000:0000 0A 0:0 0:0 0 0 0 102\n"+
		"2: 00000000:1F90 00000000:0000 0A 0:0 0:0 0 0 0 104\n")
	write(filepath.Join(netDir, "tcp6"), header+
		"0: 00000000000000000000000000000000:0BB8 00:0 0A 0:0 0:0 0 0 0 103\n")
	projects := make(map[int]string)
	for _, pid := range []int{21, 22} {
		process := strconv.Itoa(pid)
		fd := mkdir(process, "fd")
		projects[pid] = mkdir("copies", process, "shop")
		link("socket:[101]", filepath.Join(fd, "4"))
		link("socket:[101]", filepath.Join(fd, "6"))
		link(projects[pid], filepath.Join(root, process, "cwd"))
		write(filepath.Join(root, process, "comm"), "web\n")
	}
	rows, err := queryProc(root, 3000)
	if err != nil || len(rows) != 4 {
		t.Fatalf("rows=%v err=%v", rows, err)
	}
	for _, row := range rows[:2] {
		if path, ok := projects[row.pid]; !ok || row.cwd != path || row.name != "web" || row.address != "0.0.0.0" {
			t.Fatalf("owner mismatch: %+v", row)
		}
		delete(projects, row.pid)
	}
	if rows[2].pid != -1 || rows[2].denied || rows[3].pid != -1 || rows[3].address != "::" {
		t.Fatalf("missing owners lost their endpoints: %v", rows[2:])
	}
	rows, err = queryProc(root, 0)
	if err != nil || len(rows) != 5 || rows[0].port != 3000 || rows[3].port != 8080 || rows[3].pid != -1 || rows[4].port != 3000 {
		t.Fatalf("all-port query lost an endpoint: rows=%v err=%v", rows, err)
	}
	write(filepath.Join(netDir, "tcp6"), "unrecognized table\n")
	if rows, err := queryProc(root, 3000); err == nil || len(rows) != 0 {
		t.Fatalf("broken IPv6 table returned a complete result: %v", rows)
	}
}

func TestLinuxDirectoryPermission(t *testing.T) {
	process := t.TempDir()
	if err := os.WriteFile(filepath.Join(process, "comm"), []byte("docker-proxy\n"), 0644); err != nil {
		t.Fatal(err)
	}
	row := linuxProcess(process, 42)
	if !row.forwarder || row.cwd != "" || row.denied {
		t.Fatalf("missing directory and port forwarder: %+v", row)
	}
	if os.Geteuid() == 0 {
		t.Skip("directory access check requires an unprivileged user")
	}
	locked := t.TempDir()
	target := filepath.Join(locked, "project")
	if err := os.Mkdir(target, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(process, "cwd")); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(locked, 0000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(locked, 0700) })
	if row := linuxProcess(process, 42); !row.denied || row.cwd != "" {
		t.Fatalf("directory access denied: %+v", row)
	}
}

func TestLinuxEntryNeedsSameMountNamespaceAndRoot(t *testing.T) {
	proc := t.TempDir()
	dir := filepath.Join(proc, "42")
	for _, name := range []string{"42/ns", "self/ns"} {
		if err := os.MkdirAll(filepath.Join(proc, name), 0755); err != nil {
			t.Fatal(err)
		}
	}
	link := func(target, path string) {
		t.Helper()
		if err := os.Symlink(target, path); err != nil {
			t.Fatal(err)
		}
	}
	write := func(path, value string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
	}
	selfNS := filepath.Join(proc, "self/ns/mnt")
	pidNS := filepath.Join(dir, "ns/mnt")
	write(selfNS, "")
	write(pidNS, "")
	link("/", filepath.Join(dir, "cwd"))
	link("/", filepath.Join(dir, "root"))
	exe := filepath.Join(proc, "node")
	write(exe, "")
	if err := os.Chmod(exe, 0755); err != nil {
		t.Fatal(err)
	}
	link(exe, filepath.Join(dir, "exe"))
	script := filepath.Join(proc, "server.js")
	write(script, "")
	write(filepath.Join(dir, "cmdline"), "node\x00"+script+"\x00")
	if row := linuxProcess(dir, 42); row.script != "" || row.exePath != "" {
		t.Fatalf("used host path across mount namespaces: %+v", row)
	}
	if err := os.Remove(pidNS); err != nil {
		t.Fatal(err)
	}
	link(selfNS, pidNS)
	if row := linuxProcess(dir, 42); row.cwd != "/" || row.script != script || row.exePath != exe {
		t.Fatalf("missing launch file: %+v", row)
	}
	if err := os.Remove(filepath.Join(dir, "root")); err != nil {
		t.Fatal(err)
	}
	link(proc, filepath.Join(dir, "root"))
	if row := linuxProcess(dir, 42); row.script != "" || row.exePath != "" {
		t.Fatalf("used host path across chroot: %+v", row)
	}
}

func TestLiveLinuxListener(t *testing.T) {
	for _, address := range []string{"127.0.0.1:0", "[::1]:0"} {
		t.Run(address, func(t *testing.T) {
			sock, err := net.Listen("tcp", address)
			if err != nil {
				if strings.HasPrefix(address, "[") {
					t.Skipf("IPv6 loopback unavailable: %v", err)
				}
				t.Fatal(err)
			}
			defer sock.Close()
			addr := sock.Addr().(*net.TCPAddr)
			cwd, err := os.Readlink("/proc/self/cwd")
			if err != nil {
				t.Fatal(err)
			}
			for _, filter := range []int{addr.Port, 0} {
				rows, err := query(filter)
				if err != nil {
					t.Fatal(err)
				}
				found := false
				for _, row := range rows {
					if row.pid == os.Getpid() && row.port == addr.Port && row.address == addr.IP.String() && row.cwd == cwd {
						found = true
						break
					}
				}
				if !found {
					t.Fatalf("missing current listener %s for filter %d, got %v", addr, filter, rows)
				}
			}
		})
	}
}
