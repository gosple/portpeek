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
