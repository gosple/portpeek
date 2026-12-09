package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMacSnapshot(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), nil, 0644); err != nil {
		t.Fatal(err)
	}
	one := listener{address: "::1", port: 3000, pid: 12, name: "go", cwd: dir}
	list := []listener{{address: "127.0.0.1", port: 4000, pid: -1, denied: true}, one, one}
	lookup := func(port int) ([]listener, error) {
		if port != 0 {
			t.Fatalf("expected all ports, got %d", port)
		}
		return list, nil
	}
	var out, errOut bytes.Buffer
	if code := run([]string{"--snapshot-json"}, nil, &out, &errOut, lookup); code != 0 || errOut.Len() != 0 {
		t.Fatalf("exit=%d stderr=%s", code, &errOut)
	}
	var rows []snapshotRow
	if err := json.Unmarshal(out.Bytes(), &rows); err != nil || len(rows) != 3 {
		t.Fatalf("invalid snapshot: %s", &out)
	}
	if rows[0].ID == rows[1].ID || rows[0].Port != 3000 || rows[0].ProjectHint != dir ||
		!strings.Contains(strings.Join(rows[0].Evidence, " "), "go.mod") || rows[2].PID != -1 {
		t.Fatalf("lost selection identity or project evidence: %+v", rows)
	}
	list = nil
	out.Reset()
	if run([]string{"--snapshot-json"}, nil, &out, &errOut, lookup) != 0 || strings.TrimSpace(out.String()) != "[]" {
		t.Fatal("empty snapshot must be a JSON array")
	}
	out.Reset()
	if run([]string{"--snapshot-json"}, nil, &out, &errOut, func(int) ([]listener, error) {
		return nil, errors.New("系统拒绝读取")
	}) != 1 || out.Len() != 0 || !strings.Contains(errOut.String(), "系统拒绝读取") {
		t.Fatal("list failure must reach the app as an error")
	}
}

func TestReadableLocationsAndRootFallback(t *testing.T) {
	base := t.TempDir()
	var rows []listener
	for _, copyName := range []string{"甲", "乙"} {
		dir := filepath.Join(base, copyName, "shop")
		script := filepath.Join(dir, "src", "server.js")
		if err := os.MkdirAll(filepath.Dir(script), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "package.json"), []byte("{}"), 0644); err != nil {
			t.Fatal(err)
		}
		rows = append(rows, listener{port: 3000, cwd: string(os.PathSeparator), script: script})
	}
	root := filepath.VolumeName(base) + string(os.PathSeparator)
	exe := filepath.Join(base, "bin", "service")
	rows = append(rows, listener{cwd: root}, listener{cwd: root, exePath: exe},
		listener{cwd: root, exePath: exe, denied: true}, listener{cwd: root, exePath: exe, forwarder: true})
	snapshot := snapshotRows(rows)
	for i, copyName := range []string{"甲", "乙"} {
		row := snapshot[i]
		wantPath := filepath.Join(base, copyName, "shop")
		if row.ProjectKind != "project" || row.ProjectPath != wantPath || row.ProjectLabel != filepath.Join(copyName, "shop") ||
			!strings.Contains(strings.Join(row.Evidence, " "), filepath.Join(wantPath, "src", "server.js")) {
			t.Errorf("copy %s: %+v", copyName, row)
		}
	}
	if snapshot[2].ProjectPath != "" || snapshot[2].ProjectLabel == root || snapshot[2].ProjectKind != "unknown" {
		t.Errorf("unhelpful root: %+v", snapshot[2])
	}
	if snapshot[3].ProjectKind != "executable" || snapshot[3].ProjectPath != exe || !strings.Contains(strings.Join(snapshot[4].Evidence, " "), "拒绝") {
		t.Errorf("missing program source or denied hint: %+v", snapshot[3:5])
	}
	if snapshot[5].ProjectKind != "forwarder" || snapshot[5].ProjectPath != "" {
		t.Fatalf("forwarder exposed as project: %+v", snapshot[5])
	}
}
