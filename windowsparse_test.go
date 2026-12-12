package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestWindowsScriptArgument(t *testing.T) {
	program := `C:\Program Files\nodejs\node.exe`
	file := `D:\甲\same app\server.js`
	for _, args := range [][]string{
		{program}, {program, "server.js", file}, {program, `.\server.js`},
		{program, `D:server.js`}, {program, `\server.js`},
		{program, `\\host\share\server.js`}, {program, `C:\app\..\server.js`},
		{program, `C:\tools\node_modules\npm\cli.js`}, {program, "-e", file},
		{program, "--require", file}, {program, "--no-warnings", "--"}, {program, file + ".py"},
	} {
		if got := windowsLaunchArguments("node.exe", args).script; got != "" {
			t.Errorf("%q: unexpected project evidence %q", args, got)
		}
	}
	if got := windowsLaunchArguments("node.exe", []string{program, "--enable-source-maps", "--", file}).script; got != file {
		t.Errorf("entry point: got %q, want %q", got, file)
	}
	script := `D:\乙\same app\server.py`
	if got := windowsLaunchArguments("python3.12.exe", []string{"python", "-u", script}).script; got != script {
		t.Errorf("Python entry point: got %q, want %q", got, script)
	}
	if got := windowsLaunchArguments("python.exe", []string{"python", "-m", script}).script; got != "" {
		t.Errorf("module invocation: unexpectedly used %q", got)
	}
}

func TestWindowsSnapshotPreservesSocketsAndOwnership(t *testing.T) {
	header := `[{"address":"::","port":3000,"pid":12},{"address":"127.0.0.1","port":3000,"pid":12},{"address":"::1","port":42,"pid":41},{"address":"0.0.0.0","port":65535,"pid":42},{"address":"::","port":80,"pid":43,"created":10},{"address":"127.0.0.1","port":1,"pid":44}]`
	lines := []string{header, `{"pid":12,"name":"node.exe","line":"sample"}`, `{"pid":41,"denied":true}`,
		`{"pid":42,"name":"com.docker.backend.exe"}`, `{"pid":43,"name":"new.exe","started":11}`, `{"pid":44,"name"`}
	verified := 0
	rows, err := parseWindowsQuery([]byte(strings.Join(lines, "\r\n")), 0,
		func(name, line string, pid int, started int64) (windowsLaunch, bool) {
			verified++
			if name != "node.exe" || line != "sample" || pid != 12 || started != 0 {
				t.Fatalf("unexpected metadata %q %q", name, line)
			}
			return windowsLaunch{script: `D:\p\server.js`}, false
		}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 6 || verified != 1 || rows[0].pid != 12 || rows[0].script != `D:\p\server.js` || rows[1].script != rows[0].script ||
		rows[1].address != "127.0.0.1" || !rows[2].denied || !rows[3].forwarder ||
		rows[4].name != "" || rows[5].pid != 44 || rows[5].denied {
		t.Fatalf("unexpected owner attribution: %+v", rows)
	}
	for i, want := range []int{3000, 3000, 42, 65535, 80, 1} {
		if rows[i].port != want {
			t.Errorf("row %d has port %d, want %d", i, rows[i].port, want)
		}
	}
}

func TestWindowsListenerOwnerTimes(t *testing.T) {
	const second int64 = 10_000_000 // .NET ticks
	const created int64 = 638_000_000_000_000_000
	for _, tc := range []struct {
		name                         string
		socket, process, readStarted int64
		want                         bool
	}{
		{"service listening in its startup second", created, created + 9_393_680, created + second, true},
		{"last tick of truncated socket second", created, created + second - 1, created + second, true},
		{"same second but PID reused during query", created, created + 9_393_680, created + 9_000_000, false},
		{"same second with ambiguous read boundary", created, created + 5, created + 5, false},
		{"same second without read boundary", created, created + 5, 0, false},
		{"process started in the following second", created, created + second, created + 2*second, false},
		{"precise socket predates process", created + 1, created + 2, created + second, false},
		{"precise socket follows process", created + 2, created + 1, created - second, true},
		{"missing socket time with established owner", 0, created, created + second, true},
		{"missing socket time with reused PID", 0, created + second, created, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			output := fmt.Sprintf(`[{"address":"::","port":135,"pid":123,"created":%d,"readStarted":%d}]
{"pid":123,"name":"service.exe","started":%d}`, tc.socket, tc.readStarted, tc.process)
			rows, err := parseWindowsQuery([]byte(output), 135, nil, nil)
			if err != nil || len(rows) != 1 || rows[0].pid != 123 {
				t.Fatalf("listener with PID 123 missing: %+v, %v", rows, err)
			}
			if identified := rows[0].name == "service.exe"; identified != tc.want {
				t.Errorf("owner identified = %v, want %v", identified, tc.want)
			}
		})
	}
}

func TestWindowsEmptyAndFailedQueriesAreDistinct(t *testing.T) {
	if rows, err := parseWindowsQuery([]byte("[]\r\n"), 3000, nil, nil); err != nil || len(rows) != 0 {
		t.Fatalf("empty snapshot = %+v, %v", rows, err)
	}
	for _, output := range []string{"", "null", "[]truncated", `[{"address":"::1"}]`,
		`[{"address":"::1","pid":10}]`, `[{"address":"::1","pid":10,"port":99}]`,
		`{"listError":"InvalidClass"}`, `{"listError":"unexpected private details"}`} {
		_, err := parseWindowsQuery([]byte(output), 3000, nil, nil)
		if err == nil || strings.Contains(err.Error(), "private") {
			t.Errorf("invalid snapshot %q: error = %v", output, err)
		}
	}
	rows, err := parseWindowsQuery([]byte(`[{"address":"::1","port":3000,"pid":10}]`), 3000, nil, nil)
	if err != nil || len(rows) != 1 || rows[0].port != 3000 || rows[0].pid != 10 {
		t.Fatalf("specific-port query = %+v, %v", rows, err)
	}
}

func TestWindowsProgramFileIsSeparateFromProject(t *testing.T) {
	const program = `C:\Program Files\nodejs\node.exe`
	input := []byte("[{\"address\":\"::1\",\"port\":3000,\"pid\":11},{\"address\":\"127.0.0.1\",\"port\":3000,\"pid\":11}]\n" +
		`{"pid":11,"name":"node.exe","line":"node.exe server.js","exe":"C:\\Program Files\\nodejs\\node.exe"}`)
	count := 0
	rows, err := parseWindowsQuery(input, 0, func(string, string, int, int64) (windowsLaunch, bool) { return windowsLaunch{}, false },
		func(path string) (string, bool) {
			count++
			if path != program {
				t.Fatalf("unexpected executable %q", path)
			}
			return path, false
		})
	if err != nil || len(rows) != 2 || count != 1 {
		t.Fatalf("collector: %v %v calls=%d", rows, err, count)
	}
	for _, row := range rows {
		info := classifyProject(row)
		if info.kind != "executable" || info.path != program || row.script != "" {
			t.Fatalf("unexpected source: %+v", info)
		}
	}
}

func TestWindowsPackagedHelperLocation(t *testing.T) {
	const app = `C:\Apps\Studio\Studio.exe`
	for _, test := range []struct {
		parent, child string
		want          bool
	}{
		{app, `C:\Apps\Studio\resources\bin\server.exe`, true},
		{app, `c:\Apps\Studio\resources\app\tools\server.exe`, true},
		{app, `C:\Apps\Studio\resources\app.asar.unpacked\vendor\server.exe`, true},
		{app, `D:\Apps\Studio\resources\bin\server.exe`, false},
		{app, `C:\Apps\Studio2\resources\bin\server.exe`, false},
		{app, `C:\Apps\Studio\resources\binaries\server.exe`, false},
		{app, `C:\Apps\Studio\tools\server.exe`, false},
		{app, `C:\Apps\Studio\resources\app\..\bin\server.exe`, false},
		{app, `C:\Apps\Studio\resources\app\python3.14.exe`, false},
		{`C:\Apps\Studio\svchost.exe`, `C:\Apps\Studio\resources\bin\server.exe`, false},
		{`C:\Studio.exe`, `C:\resources\bin\server.exe`, false},
		{`C:\Program Files\Studio.exe`, `C:\Program Files\resources\bin\server.exe`, false},
		{`C:\Windows\System32\Studio.exe`, `C:\Windows\System32\resources\bin\server.exe`, false},
	} {
		if got := windowsPackagedHelper(test.parent, test.child); got != test.want {
			t.Errorf("packaged helper of %q, %q: got %t", test.parent, test.child, got)
		}
	}
}

func TestWindowsListeningParentApplication(t *testing.T) {
	const app = `C:\Apps\Studio\Studio.exe`
	const helper = `C:\Apps\Studio\resources\bin\language_server.exe`
	for _, test := range []struct {
		name                                                         string
		parentID, parentStart, childStart, parentSocket, childSocket int
		parentReadable, expectApp                                    bool
	}{
		{"verified listening parent", 11, 100, 200, 300, 301, true, true},
		{"unobserved parent", 19, 100, 200, 300, 301, true, false},
		{"parent start missing", 11, 0, 200, 300, 301, true, false},
		{"child start missing", 11, 100, 0, 300, 301, true, false},
		{"same start", 11, 100, 100, 300, 301, true, false},
		{"parent started later", 11, 200, 100, 300, 301, true, false},
		{"parent PID reused", 11, 100, 200, 99, 301, true, false},
		{"child PID reused", 11, 100, 200, 300, 199, true, false},
		{"no socket timing for parent", 11, 100, 200, 0, 301, true, false},
		{"no socket timing for child", 11, 100, 200, 300, 0, true, false},
		{"parent executable not readable", 11, 100, 200, 300, 301, false, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			data := fmt.Sprintf(`[{"address":"127.0.0.1","port":8001,"pid":12,"created":%d},{"address":"127.0.0.1","port":8002,"pid":11,"created":%d}]
{"pid":12,"parent":%d,"started":%d,"name":"language_server.exe","exe":%q}
{"pid":11,"started":%d,"name":"Studio.exe","exe":%q}`,
				test.childSocket, test.parentSocket, test.parentID, test.childStart, helper, test.parentStart, app)
			rows, err := parseWindowsQuery([]byte(data), 0, nil, func(file string) (string, bool) {
				if file == app && !test.parentReadable {
					return "", true
				}
				return file, false
			})
			if err != nil || len(rows) != 2 {
				t.Fatalf("rows=%d, err=%v", len(rows), err)
			}
			child := snapshotRows(rows)[0]
			if !test.expectApp {
				if child.ApplicationPath != "" || child.ProjectKind == "application" {
					t.Fatalf("unverified parent: %+v", child)
				}
				return
			}
			if child.PID != 12 || child.Port != 8001 || child.Name != "language_server.exe" || child.ProjectKind != "executable" ||
				child.ProjectPath != helper || child.ApplicationPath != app || !strings.Contains(strings.Join(child.Evidence, "\n"), app) {
				t.Fatalf("helper identity or parent evidence missing: %+v", child)
			}
		})
	}
}

// Decode the recorded snapshots used by the attribution tests only.
func parseWindowsQuery(output []byte, wantedPort int, verify func(string, string, int, int64) (windowsLaunch, bool), verifyExe func(string) (string, bool)) ([]listener, error) {
	header, details, _ := bytes.Cut(output, []byte{'\n'})
	header = bytes.TrimSpace(header)
	var sockets []struct {
		Address     string
		Port        int
		PID         *int
		Created     int64
		ReadStarted int64
	}
	if len(header) == 0 || header[0] != '[' || json.Unmarshal(header, &sockets) != nil {
		return nil, errors.New("invalid socket fixture")
	}
	owners := make(map[int]*windowsOwner)
	parents := make(map[int]windowsParent)
	for _, line := range bytes.Split(details, []byte{'\n'}) {
		var detail struct {
			windowsOwner
			PID          *int
			ParentRecord bool
		}
		if json.Unmarshal(line, &detail) == nil && detail.PID != nil {
			if detail.ParentRecord {
				parents[*detail.PID] = windowsParent{Name: detail.Name, Line: detail.Line, Started: detail.Started}
			} else {
				owners[*detail.PID] = &detail.windowsOwner
			}
		}
	}
	records := make([]windowsSocket, 0, len(sockets))
	for _, s := range sockets {
		if s.PID == nil || s.Address == "" || s.Port < 1 || s.Port > 65535 || wantedPort != 0 && s.Port != wantedPort {
			return nil, errors.New("invalid socket fixture")
		}
		records = append(records, windowsSocket{Address: s.Address, Port: s.Port, PID: *s.PID, Created: s.Created, ReadStarted: s.ReadStarted})
	}
	return assembleWindowsListeners(records, owners, parents, verify, verifyExe), nil
}
