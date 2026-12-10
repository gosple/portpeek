package main

import (
	"bufio"
	"context"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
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

func TestWindowsReadsLaunchDetailsOnlyForCurrentRuntimeOwners(t *testing.T) {
	// Use the actual query script with a local CIM stub. Simulate a recycled
	// runtime PID and a denied launch lookup after the base identities exist.
	const stub = `
$started = [DateTime]::UtcNow.AddMinutes(-2)
$names = @{101 = 'desktop.exe'; 102 = 'node.exe'; 103 = 'python3.12.exe'; 104 = 'pythonw.exe'; 105 = 'java.exe'; 106 = 'javaw.exe'}
function Get-CimInstance($ClassName, $Namespace, $Filter, $Property) {
    if ($ClassName -eq 'MSFT_NetTCPConnection') {
        foreach ($id in $names.Keys) {
            [pscustomobject]@{LocalAddress = '127.0.0.1'; LocalPort = $id; OwningProcess = $id; CreationTime = $started.AddSeconds(2)}
        }
        return
    }
    $ids = @([regex]::Matches($Filter, 'ProcessId = (\d+)') | ForEach-Object { [int]$_.Groups[1].Value })
    if ($Property -contains 'CommandLine') {
        foreach ($id in $ids) {
            if ($id -eq 101 -or !$Filter.Contains("(ProcessId = $id AND Name = '$($names[$id])')")) {
                [Console]::Error.WriteLine('unexpected command-line query')
            }
        }
        if ($ids -contains 104) { throw [UnauthorizedAccessException]::new() }
    }
    foreach ($id in $ids) {
        $when = $started
        if ($id -eq 103 -and $Property -contains 'CommandLine') { $when = $started.AddMinutes(1) }
        [pscustomobject]@{ProcessId = $id; Name = $names[$id]; CreationDate = $when; ExecutablePath = $names[$id]; CommandLine = "launch-$id"}
    }
}
`
	system, err := windows.GetSystemDirectory()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, filepath.Join(system, "WindowsPowerShell", "v1.0", "powershell.exe"),
		"-NoLogo", "-NoProfile", "-NonInteractive", "-Command", "& ([scriptblock]::Create([Console]::In.ReadToEnd()))")
	cmd.Stdin = strings.NewReader(stub + windowsQuery)
	var warnings strings.Builder
	cmd.Stderr = &warnings
	output, err := cmd.Output()
	if err != nil || warnings.Len() != 0 {
		t.Fatalf("mocked provider query: %v, %s", err, warnings.String())
	}
	var launches []string
	rows, err := parseWindowsQuery(output, 0, func(_, line string, _ int, _ int64) (windowsLaunch, bool) {
		launches = append(launches, line)
		return windowsLaunch{script: line}, false
	}, func(file string) (string, bool) { return file, false })
	slices.Sort(launches)
	if err != nil || len(rows) != 6 || !slices.Equal(launches, []string{"launch-102", "launch-105", "launch-106"}) {
		t.Fatalf("got %d sockets, runtime details %v, error %v", len(rows), launches, err)
	}
	for _, row := range rows {
		if row.name == "" || ((row.pid == 101 || row.pid == 103 || row.pid == 104) && (row.exePath != row.name || row.script != "")) {
			t.Fatalf("lost base identity or accepted stale launch: %+v", row)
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
