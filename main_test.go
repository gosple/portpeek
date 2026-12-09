package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCLI(t *testing.T) {
	tests := []struct {
		args     []string
		queryErr error
		code     int
		want     string
	}{
		{args: []string{"--help"}, want: usage()},
		{args: []string{"--version"}, want: strings.TrimSpace(version)},
		{args: []string{"65536"}, code: 2, want: "1 到 65535"},
		{args: []string{"0"}, code: 2, want: "1 到 65535"},
		{args: []string{"3000", "3001"}, code: 2, want: "1 到 65535"},
		{args: []string{"3000"}, want: "未发现可见的 TCP 3000 监听记录"},
		{args: []string{"3000"}, queryErr: errors.New("系统拒绝读取"), code: 1, want: "系统拒绝读取"},
	}
	for _, tc := range tests {
		var out, errOut bytes.Buffer
		lookup := func(port int) ([]listener, error) {
			if port != 3000 || len(tc.args) != 1 || tc.args[0] != "3000" {
				t.Fatalf("unexpected lookup for %v", tc.args)
			}
			return nil, tc.queryErr
		}
		code := run(tc.args, nil, &out, &errOut, lookup)
		result, other := &out, &errOut
		if tc.code != 0 {
			result, other = other, result
		}
		if code != tc.code || !strings.Contains(result.String(), tc.want) || other.Len() != 0 {
			t.Errorf("args=%v code=%d stdout=%q stderr=%q", tc.args, code, &out, &errOut)
		}
	}
}

func TestEvidenceForEveryListener(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "package.json"), []byte(`{"workspaces":["apps/*"]}`), 0644); err != nil {
		t.Fatal(err)
	}
	rows := []listener{
		{address: "::1", port: 3000, pid: 12, name: "node", cwd: dir},
		{address: "127.0.0.1", port: 3000, pid: 42, denied: true},
		{address: "127.0.0.2", port: 3000, pid: -1},
		{address: "::", port: 3000, pid: 21, name: "proxy", forwarder: true, cwd: "/wrong"},
	}
	var out, errOut bytes.Buffer
	run([]string{"3000"}, nil, &out, &errOut, func(int) ([]listener, error) { return rows, nil })
	for _, want := range []string{"[::1]:3000", dir, "workspaces", "具体子项目未知", "PID 42",
		"系统拒绝访问", "PID 未知", "未取得可核实的项目目录", "可能负责端口转发"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q in %s", want, &out)
		}
	}
	if strings.Count(out.String(), "TCP 正在监听") != len(rows) || strings.Contains(out.String(), "/wrong") {
		t.Fatalf("unexpected records: %s", &out)
	}
}

func TestNoArgsInPipePrintsAllListenersOnce(t *testing.T) {
	calls := 0
	lookup := func(port int) ([]listener, error) {
		calls++
		if port != 0 {
			t.Fatalf("expected all ports, got %d", port)
		}
		return []listener{
			{address: "::", port: 8000, pid: 91},
			{address: "127.0.0.1", port: 443, pid: 18},
			{address: "::", port: 443, pid: 18},
		}, nil
	}
	var out, errOut bytes.Buffer
	code := run(nil, strings.NewReader(""), &out, &errOut, lookup)
	text := out.String()
	if code != 0 || calls != 1 || errOut.Len() != 0 || strings.Contains(text, "\x1b") ||
		strings.Count(text, "TCP 正在监听") != 3 || !strings.HasPrefix(text, "127.0.0.1:443") {
		t.Fatalf("code=%d queries=%d out=%q err=%q", code, calls, text, &errOut)
	}
}

func TestEnglishCLI(t *testing.T) {
	previous := uiLanguage
	t.Cleanup(func() { uiLanguage = previous })
	uiLanguage = "en"
	for _, tc := range []struct {
		arg  string
		rows []listener
		err  error
		code int
		want string
	}{
		{arg: "--help", want: "Set PORTPEEK_LANG to en or zh-CN"},
		{arg: "0", code: 2, want: "Enter a port number from 1 to 65535."},
		{arg: "3000", want: "No visible TCP listeners found on port 3000."},
		{arg: "3000", err: errors.New("test error"), code: 1, want: "Could not read TCP listeners. test error"},
		{arg: "3000", rows: []listener{{address: "::1", port: 3000, name: "本地服务", pid: -1}}, want: "[::1]:3000   TCP listening   本地服务 (PID unknown)"},
	} {
		var out, errOut bytes.Buffer
		got := run([]string{tc.arg}, nil, &out, &errOut, func(int) ([]listener, error) { return tc.rows, tc.err })
		output := &out
		if tc.code != 0 {
			output = &errOut
		}
		if got != tc.code || !strings.Contains(output.String(), tc.want) {
			t.Errorf("portpeek %s: code=%d out=%q err=%q; want code=%d, %q", tc.arg, got, &out, &errOut, tc.code, tc.want)
		}
	}
}
