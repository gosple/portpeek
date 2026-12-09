package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestParseLsofMultipleDescriptors(t *testing.T) {
	raw := "p42\x00cnode\x00\nf3\x00tIPv4\x00n*:3000\x00\nf4\x00tIPv6\x00n*:3000\x00\n" +
		"f5\x00tIPv6\x00n[::1]:3000\x00\np80\x00cOrbStack Helper\x00\nf7\x00tIPv4\x00n127.0.0.1:3000\x00\n"
	rows, err := parseLsofListeners(raw, 3000)
	if err != nil || len(rows) != 4 {
		t.Fatalf("rows=%v err=%v", rows, err)
	}
	for i, address := range []string{"0.0.0.0", "::", "::1", "127.0.0.1"} {
		if rows[i].address != address || rows[i].port != 3000 || rows[i].forwarder != (i == 3) {
			t.Errorf("row %d: %+v", i, rows[i])
		}
	}
	if rows[0].pid != 42 || rows[3].pid != 80 || rows[3].name != "OrbStack Helper" {
		t.Fatalf("unexpected owners: %v", rows)
	}
	if _, err := parseLsofListeners(raw, 3001); err == nil {
		t.Fatal("accepted the wrong port")
	}
	all := strings.Replace(raw, "n127.0.0.1:3000", "n127.0.0.1:54123", 1)
	rows, err = parseLsofListeners(all, 0)
	if err != nil || len(rows) != 4 || rows[0].port != 3000 || rows[3].port != 54123 {
		t.Fatalf("all-port query lost an endpoint: rows=%+v err=%v", rows, err)
	}
}

func TestLsofNoMatchOrFailure(t *testing.T) {
	noMatch := "lsof: Internet address not located: TCP:3000\n"
	if err := lsofExitError(1, 3000, noMatch, ""); err != nil {
		t.Fatal(err)
	}
	if err := lsofExitError(1, 3000, noMatch, "permission denied"); err == nil || !strings.Contains(err.Error(), "拒绝") {
		t.Fatalf("denial lost: %v", err)
	}
	if err := lsofExitError(1, 3000, "", ""); err == nil {
		t.Fatal("silent failure treated as no match")
	}
	missing := "lsof: Internet address not located: TCP\nlsof: TCP state not located: LISTEN\n"
	if err := lsofExitError(1, 0, missing, ""); err != nil {
		t.Fatalf("empty all-port snapshot: %v", err)
	}
	if err := lsofExitError(1, 0, missing+"unexpected diagnostic\n", ""); err == nil {
		t.Fatal("ignored additional diagnostic")
	}
}

func TestNativeDarwinCwd(t *testing.T) {
	expected, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	row := listener{pid: os.Getpid()}
	readDarwinEvidence(&row, time.Now().Add(time.Second))
	if row.cwd != expected || row.denied || row.exePath == "" || !regularFile(row.exePath) {
		t.Fatalf("cwd=%q denied=%v want=%q", row.cwd, row.denied, expected)
	}
	readDarwinEvidence(&row, time.Unix(0, 0))
	if row.cwd != "" || row.script != "" || row.appPath != "" || row.exePath != "" {
		t.Fatal("attributed a listener to a process born after the snapshot")
	}
}

func TestDarwinApplicationChecksContainingBundle(t *testing.T) {
	temp, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	app := filepath.Join(temp, "Service.app")
	helper := filepath.Join(app, "Contents/Frameworks/Service Helper.app")
	exe := filepath.Join(helper, "Contents/MacOS/Service Helper")
	if err := os.MkdirAll(filepath.Dir(exe), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(exe, nil, 0755); err != nil {
		t.Fatal(err)
	}
	if path := darwinApplication(exe); path != "" {
		t.Fatalf("unchecked bundle: %q", path)
	}
	for _, bundle := range []string{app, helper} {
		if err := os.WriteFile(filepath.Join(bundle, "Contents/Info.plist"), nil, 0644); err != nil {
			t.Fatal(err)
		}
	}
	if path := darwinApplication(exe); path != app {
		t.Fatalf("bundle=%q want=%q", path, app)
	}
	if path := darwinApplication(exe + "-gone"); path != "" {
		t.Fatalf("missing executable: %q", path)
	}
}
