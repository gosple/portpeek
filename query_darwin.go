package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/shirou/gopsutil/v4/process"
)

func query(port int) ([]listener, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	started := time.Now()
	cmd := exec.CommandContext(ctx, "/usr/sbin/lsof", "-nP", "-V", "-a",
		"-i"+lsofSelector(port), "-sTCP:LISTEN", "-F0pcftn")
	cmd.Env = append(os.Environ(), "LC_ALL=en_US.UTF-8")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	output, err := cmd.Output()
	if ctx.Err() != nil {
		return nil, errors.New(tr("Timed out waiting for lsof.", "等待系统命令 lsof 超时。"))
	}
	if err != nil {
		var status *exec.ExitError
		if !errors.As(err, &status) {
			return nil, fmt.Errorf(tr("Could not run lsof (%w).", "无法运行系统命令 lsof（%w）。"), err)
		}
		return nil, lsofExitError(status.ExitCode(), port, string(output), stderr.String())
	}

	rows, err := parseLsofListeners(string(output), port)
	if err != nil {
		return nil, err
	}
	// lsof groups all descriptors of each process into one record set.
	for i := 0; i < len(rows); {
		proc := rows[i]
		readDarwinEvidence(&proc, started)
		for i < len(rows) && rows[i].pid == proc.pid {
			proc.port, proc.address = rows[i].port, rows[i].address
			rows[i] = proc
			i++
		}
	}
	return rows, nil
}

func lsofSelector(port int) string {
	if port == 0 {
		return "TCP"
	}
	return "TCP:" + strconv.Itoa(port)
}

func lsofExitError(code, port int, output, stderr string) error {
	// lsof uses exit status 1 both for read failures and for no matches.
	detail := strings.TrimSpace(stderr)
	if code == 1 && detail == "" {
		missing := "lsof: Internet address not located: " + lsofSelector(port)
		onlyNoMatch := true
		for _, line := range strings.Split(strings.TrimSpace(output), "\n") {
			if line != missing && line != "lsof: TCP state not located: LISTEN" {
				onlyNoMatch = false
				break
			}
		}
		if onlyNoMatch {
			return nil
		}
	}
	if detail == "" {
		detail = fmt.Sprintf(tr("exit code %d", "退出码 %d"), code)
	}
	lower := strings.ToLower(detail)
	if strings.Contains(lower, "permission denied") || strings.Contains(lower, "operation not permitted") {
		return fmt.Errorf(tr("Permission denied running the lsof query (%s).", "系统拒绝了 lsof 查询所需的访问（%s）。"), detail)
	}
	return fmt.Errorf(tr("lsof could not complete the query (%s).", "系统命令 lsof 未能完成查询（%s）。"), detail)
}

func parseLsofListeners(output string, port int) ([]listener, error) {
	var rows []listener
	proc := listener{pid: -1}
	invalid := errors.New(tr("lsof returned an unrecognized listener record.", "lsof 返回了无法识别的监听记录。"))
	for _, record := range strings.Split(output, "\x00\n") {
		if record == "" {
			continue
		}
		fields := make(map[byte]string)
		for _, field := range strings.Split(record, "\x00") {
			if len(field) > 0 {
				fields[field[0]] = field[1:]
			}
		}
		if value, ok := fields['p']; ok {
			id, err := strconv.ParseInt(value, 10, 32)
			if err != nil || id <= 0 {
				return nil, invalid
			}
			proc.pid = int(id)
			proc.name = fields['c']
			switch proc.name {
			case "docker-proxy", "com.docker.backend", "com.docker.vpnkit", "vpnkit", "gvproxy", "OrbStack Helper":
				proc.forwarder = true
			default:
				proc.forwarder = false
			}
			continue
		}
		endpoint := fields['n']
		sep := strings.LastIndexByte(endpoint, ':')
		if proc.pid < 0 || fields['f'] == "" || sep <= 0 {
			return nil, invalid
		}
		number, err := strconv.ParseUint(endpoint[sep+1:], 10, 16)
		if err != nil || number == 0 || (port != 0 && int(number) != port) {
			return nil, invalid
		}
		address := endpoint[:sep]
		if address == "*" {
			switch fields['t'] {
			case "IPv4":
				address = "0.0.0.0"
			case "IPv6":
				address = "::"
			}
		} else {
			address = strings.TrimSuffix(strings.TrimPrefix(address, "["), "]")
		}
		proc.address, proc.port = address, int(number)
		rows = append(rows, proc)
	}
	if len(rows) == 0 {
		return nil, invalid
	}
	return rows, nil
}

func readDarwinEvidence(row *listener, listedAfter time.Time) {
	p := &process.Process{Pid: int32(row.pid)}
	cwd, err := p.Cwd()
	row.denied = errors.Is(err, process.ErrorNotPermitted) || errors.Is(err, os.ErrPermission)
	if err == nil && filepath.IsAbs(cwd) {
		row.cwd = cwd
	}
	exe, _ := p.Exe()
	row.exePath = verifiedUnixExecutable(exe)
	row.appPath = darwinApplication(row.exePath)
	if runtime := unixRuntime(row.exePath); !row.forwarder && runtime != "" {
		if argv, err := p.CmdlineSlice(); err == nil {
			script, denied := verifiedUnixEntry(unixEntryArgumentAt(runtime, argv, row.cwd))
			row.script = script
			row.denied = row.denied || denied
		}
	}
	if row.cwd == "" && row.script == "" && row.appPath == "" && row.exePath == "" {
		return
	}
	// A recycled PID could otherwise attribute a listener to a different project.
	created, err := p.CreateTime()
	if err != nil || created >= listedAfter.UnixMilli() {
		row.cwd, row.script, row.appPath, row.exePath, row.denied = "", "", "", "", false
	}
}

func darwinApplication(executable string) string {
	if !filepath.IsAbs(executable) || !strings.Contains(strings.ToLower(executable), ".app/") {
		return ""
	}
	realExe, err := filepath.EvalSymlinks(executable)
	if err != nil || !regularFile(realExe) {
		return ""
	}
	// Helpers can have their own nested .app. Show the containing application.
	var app string
	for dir := filepath.Dir(realExe); dir != "/"; dir = filepath.Dir(dir) {
		if filepath.Base(dir) != "Contents" {
			continue
		}
		bundle := filepath.Dir(dir)
		if strings.EqualFold(filepath.Ext(bundle), ".app") && regularFile(filepath.Join(dir, "Info.plist")) {
			app = bundle
		}
	}
	// CPython itself can live in a Python.app framework bundle.
	if unixRuntime(strings.TrimSuffix(filepath.Base(app), filepath.Ext(app))) != "" {
		return ""
	}
	return app
}
