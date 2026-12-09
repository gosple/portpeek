//go:build darwin || linux

package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestUnixEntryUsesOnlyInterpreterEntrypoint(t *testing.T) {
	for _, tc := range []struct {
		exe  string
		argv []string
		want string
	}{
		{"/bin/node", []string{"renamed", "--enable-source-maps", "/dev/project/server.js", "/else/data.js"}, "/dev/project/server.js"},
		{"/bin/python3.13", []string{"python", "-Bu", "--", "/dev/project/app.py"}, "/dev/project/app.py"},
		{"/bin/java", []string{"java", "-Xmx2g", "-Dprofile=dev", "-jar", "/dev/project/build/app.jar"}, "/dev/project/build/app.jar"},
		{"/bin/node", []string{"node", "relative.js", "/dev/project/data.js"}, ""},
		{"/bin/node", []string{"node", "--require", "/dev/project/helper.js", "server.js"}, ""},
		{"/bin/python3", []string{"python", "-m", "http.server", "/dev/project/app.py"}, ""},
		{"/bin/python3", []string{"python", "-c", "/dev/project/app.py"}, ""},
		{"/bin/java", []string{"java", "Main", "-jar", "/dev/project/app.jar"}, ""},
		{"/bin/java", []string{"java", "-jar", "app.jar"}, ""},
		{"/bin/bash", []string{"node", "/dev/project/server.js"}, ""},
	} {
		if got := unixEntryArgument(unixRuntime(tc.exe), tc.argv); got != tc.want {
			t.Errorf("exe=%q argv=%q got=%q want=%q", tc.exe, tc.argv, got, tc.want)
		}
	}
}

func TestVerifiedScriptExcludesInstallFilesAndSymlinksToThem(t *testing.T) {
	temp, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	project := filepath.Join(temp, "app.py")
	if err := os.WriteFile(project, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if got, denied := verifiedUnixEntry(project); got != project || denied {
		t.Fatalf("got %q denied=%v", got, denied)
	}
	tools := filepath.Join(temp, "lib", "node_modules", "pkg")
	if err := os.MkdirAll(tools, 0755); err != nil {
		t.Fatal(err)
	}
	tool := filepath.Join(tools, "tool.js")
	if err := os.WriteFile(tool, nil, 0600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(temp, "start.js")
	if err := os.Symlink(tool, link); err != nil {
		t.Fatal(err)
	}
	for _, reject := range []string{tool, link, temp, project + "-gone", "/usr/local/bin/foo.py", "/opt/homebrew/lib/tool.js"} {
		if got, _ := verifiedUnixEntry(reject); got != "" {
			t.Errorf("accepted %q as %q", reject, got)
		}
	}
}
