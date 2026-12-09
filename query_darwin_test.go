package main

import (
	"os"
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
	cwd, denied := darwinCwd(os.Getpid(), time.Now().Add(time.Second))
	if cwd != expected || denied {
		t.Fatalf("cwd=%q denied=%v want=%q", cwd, denied, expected)
	}
	if cwd, _ := darwinCwd(os.Getpid(), time.Unix(0, 0)); cwd != "" {
		t.Fatal("attributed a listener to a process born after the snapshot")
	}
}
