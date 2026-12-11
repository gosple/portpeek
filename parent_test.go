package main

import (
	"fmt"
	"strings"
	"testing"
)

// Parent records share the PID namespace with owners, so the parser must keep
// them apart and only link a parent that provably predates the listener.
func TestWindowsParentLauncherParsing(t *testing.T) {
	const line = `powershell -NoProfile -File D:\Codes\gbkh_new\scripts\start-backend.ps1`
	for _, test := range []struct {
		name        string
		childStart  int64
		parentStart int64
		wantParent  bool
	}{
		{"earlier parent", 2000, 1000, true},
		{"same start", 1000, 1000, false},
		{"later parent", 1000, 2000, false},
		{"unknown child start", 0, 1000, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			input := fmt.Sprintf(`[{"address":"::1","port":19989,"pid":68812}]
{"pid":68812,"parent":6000,"name":"java.exe","started":%d}
{"parentRecord":true,"pid":6000,"name":"powershell.exe","line":%q,"started":%d}`,
				test.childStart, line, test.parentStart)
			rows, err := parseWindowsQuery([]byte(input), 19989, nil, func(string) (string, bool) { return "", false })
			if err != nil || len(rows) != 1 {
				t.Fatalf("rows=%d err=%v", len(rows), err)
			}
			row := rows[0]
			if row.started != test.childStart {
				t.Errorf("started = %d, want %d", row.started, test.childStart)
			}
			if got := row.parentPID == 6000 && row.parentName == "powershell.exe" && row.parentLine == line; got != test.wantParent {
				t.Errorf("parent attached = %v, want %v: %+v", got, test.wantParent, row)
			}
			if !test.wantParent {
				return
			}
			lines := strings.Join(launchEvidence(row), "\n")
			for _, want := range []string{"powershell.exe", "PID 6000", "start-backend.ps1"} {
				if !strings.Contains(lines, want) {
					t.Errorf("launcher evidence missing %q: %q", want, lines)
				}
			}
		})
	}
}

func TestSnapshotAndCLIShareLauncherEvidence(t *testing.T) {
	previous := uiLanguage
	t.Cleanup(func() { uiLanguage = previous })
	uiLanguage = "en"
	row := listener{
		address: "127.0.0.1", port: 19989, pid: 68812, name: "java.exe", cwd: `D:\Codes\gbkh_new`,
		started: 638_000_000_000_000_000, parentPID: 6000, parentName: "powershell.exe",
		parentLine: `powershell -NoProfile -File D:\Codes\gbkh_new\scripts\start-backend.ps1`,
	}
	evidence := strings.Join(snapshotRows([]listener{row})[0].Evidence, "\n")
	for _, want := range []string{"Started  20", "Launched by  powershell.exe (PID 6000)", "start-backend.ps1"} {
		if !strings.Contains(evidence, want) {
			t.Errorf("snapshot evidence missing %q: %q", want, evidence)
		}
	}
}

func TestParentWithoutCommandLineStillNamesLauncher(t *testing.T) {
	previous := uiLanguage
	t.Cleanup(func() { uiLanguage = previous })
	uiLanguage = "en"
	input := `[{"address":"127.0.0.1","port":50866,"pid":10412}]
{"exe":"C:\\Program Files\\Clash Verge\\clash-verge.exe","parent":2904,"pid":10412,"name":"clash-verge.exe","started":639323733695416370}
{"line":null,"parentRecord":true,"name":"svchost.exe","started":639323733666316210,"pid":2904}`
	rows, err := parseWindowsQuery([]byte(input), 50866, nil, func(string) (string, bool) { return "", false })
	if err != nil || len(rows) != 1 {
		t.Fatalf("rows=%d err=%v", len(rows), err)
	}
	row := rows[0]
	if row.parentPID != 2904 || row.parentName != "svchost.exe" || row.parentLine != "" {
		t.Fatalf("launcher identity lost: %+v", row)
	}
	if evidence := strings.Join(snapshotRows(rows)[0].Evidence, "\n"); !strings.Contains(evidence, "Launched by  svchost.exe (PID 2904)") {
		t.Fatalf("launcher evidence missing: %q", evidence)
	}
}

func TestShortenLineKeepsPrefix(t *testing.T) {
	if got := shortenLine("abcdef", 3); got != "abc…" {
		t.Errorf("shortenLine = %q, want abc…", got)
	}
	if got := shortenLine("abc", 3); got != "abc" {
		t.Errorf("shortLine should keep a fitting line: %q", got)
	}
}
