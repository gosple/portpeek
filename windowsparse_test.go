package main

import (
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
		if got := windowsScriptArgument("node.exe", args); got != "" {
			t.Errorf("%q: unexpected project evidence %q", args, got)
		}
	}
	if got := windowsScriptArgument("node.exe", []string{program, "--enable-source-maps", "--", file}); got != file {
		t.Errorf("entry point: got %q, want %q", got, file)
	}
	script := `D:\乙\same app\server.py`
	if got := windowsScriptArgument("python3.12.exe", []string{"python", "-u", script}); got != script {
		t.Errorf("Python entry point: got %q, want %q", got, script)
	}
	if got := windowsScriptArgument("python.exe", []string{"python", "-m", script}); got != "" {
		t.Errorf("module invocation: unexpectedly used %q", got)
	}
}

func TestWindowsSnapshotPreservesSocketsAndOwnership(t *testing.T) {
	header := `[{"address":"::","port":3000,"pid":12},{"address":"127.0.0.1","port":3000,"pid":12},{"address":"::1","port":42,"pid":41},{"address":"0.0.0.0","port":65535,"pid":42},{"address":"::","port":80,"pid":43,"created":10},{"address":"127.0.0.1","port":1,"pid":44}]`
	lines := []string{header, `{"pid":12,"name":"node.exe","line":"sample"}`, `{"pid":41,"denied":true}`,
		`{"pid":42,"name":"com.docker.backend.exe"}`, `{"pid":43,"name":"new.exe","started":11}`, `{"pid":44,"name"`}
	verified := 0
	rows, err := parseWindowsQuery([]byte(strings.Join(lines, "\r\n")), 0,
		func(name, line string) (string, bool) {
			verified++
			if name != "node.exe" || line != "sample" {
				t.Fatalf("unexpected metadata %q %q", name, line)
			}
			return `D:\p\server.js`, false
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
	rows, err := parseWindowsQuery(input, 0, func(string, string) (string, bool) { return "", false },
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
