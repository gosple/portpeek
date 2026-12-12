package main

import (
	"bufio"
	"context"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

func TestWindowsLiveListener(t *testing.T) {
	conn, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	port := conn.Addr().(*net.TCPAddr).Port
	rows, err := query(port)
	if err != nil {
		t.Fatal(err)
	}
	found := func(rows []listener, port int) bool {
		for _, row := range rows {
			if row.port == port && row.address == "127.0.0.1" && row.pid == os.Getpid() && row.name != "" && row.script == "" {
				return true
			}
		}
		return false
	}
	if !found(rows, port) {
		t.Fatalf("missing local Go test listener on %d", port)
	}
	second, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	secondPort := second.Addr().(*net.TCPAddr).Port
	rows, err = query(0)
	if err != nil {
		t.Fatal(err)
	}
	if !found(rows, port) || !found(rows, secondPort) {
		t.Fatalf("full snapshot missing port %d or %d", port, secondPort)
	}
}

func TestWindowsVerifiesOnlyAbsoluteLocalScript(t *testing.T) {
	for _, folder := range []string{"甲", "乙"} {
		dir := filepath.Join(t.TempDir(), folder, "same app")
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		file := filepath.Join(dir, "server.js")
		if err := os.WriteFile(file, nil, 0644); err != nil {
			t.Fatal(err)
		}
		for _, entry := range []string{file, "server.js", filepath.Join(dir, "missing.js")} {
			line := windows.ComposeCommandLine([]string{`C:\Program Files\nodejs\node.exe`, entry})
			launch, denied := windowsVerifiedLaunch("node.exe", line, 0, 0)
			got := launch.script
			if denied || entry == file && !strings.EqualFold(got, file) || entry != file && got != "" {
				t.Errorf("%q -> (%q, denied=%v)", entry, got, denied)
			}
		}
	}
}

func TestWindowsLiveNodeProjects(t *testing.T) {
	node, err := exec.LookPath("node.exe")
	if err != nil {
		t.Skip("此项实测需要 Node.js 启动三个监听服务")
	}
	type sample struct {
		pid, port int
		script    string
	}
	root := t.TempDir()
	var cases []sample
	for _, parent := range []string{"甲", "乙", "相对路径"} {
		dir := filepath.Join(root, parent, "same app")
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		script := filepath.Join(dir, "server.js")
		const server = "const s = require('net').createServer();" +
			"s.listen(0, '127.0.0.1', () => console.log(s.address().port));"
		if err := os.WriteFile(script, []byte(server), 0644); err != nil {
			t.Fatal(err)
		}
		entry, expected := script, script
		if parent == "相对路径" {
			entry, expected = "server.js", ""
		}
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		cmd := exec.CommandContext(ctx, node, entry)
		cmd.Dir = dir
		stdout, err := cmd.StdoutPipe()
		if err != nil {
			cancel()
			t.Fatal(err)
		}
		if err := cmd.Start(); err != nil {
			cancel()
			t.Fatal(err)
		}
		t.Cleanup(func() { cancel(); cmd.Wait() })
		line, err := bufio.NewReader(stdout).ReadString('\n')
		if err != nil {
			t.Fatal(err)
		}
		port, err := strconv.Atoi(strings.TrimSpace(line))
		if err != nil {
			t.Fatal(err)
		}
		cases = append(cases, sample{cmd.Process.Pid, port, expected})
	}
	for _, sample := range cases {
		rows, err := query(sample.port)
		if err != nil {
			t.Fatal(err)
		}
		if len(rows) != 1 || rows[0].pid != sample.pid || !strings.EqualFold(rows[0].script, sample.script) {
			t.Fatalf("query(%d) = %+v, want PID %d, script %q", sample.port, rows, sample.pid, sample.script)
		}
	}
}

func TestWindowsNativeProcess(t *testing.T) {
	now := dotNetTicksAtUnixEpoch + time.Now().UnixNano()/100 + 10000000
	owner := readWindowsProcess(os.Getpid(), now, false)
	if owner.Started != currentOwnerTicks(t) || owner.Parent != os.Getppid() || owner.Name == "" || owner.Line != "" {
		t.Fatalf("unexpected owner identity: %+v", owner)
	}
	if got := readWindowsProcess(os.Getpid(), owner.Started, true); got.Name != "" || got.Line != "" {
		t.Fatal("reused PID supplied metadata")
	}
	if got := readWindowsProcess(os.Getpid(), now, true); got.Line == "" {
		t.Fatal("missing command line for current process")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := queryWindows(ctx, 0); err != context.Canceled {
		t.Fatalf("expected cancellation, got %v", err)
	}
}
