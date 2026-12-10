//go:build darwin || linux

package main

import (
	"os"
	"path/filepath"
	"strings"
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

func TestUnixRelativeJavaJarWithProcessCwd(t *testing.T) {
	cwd, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	project := filepath.Join(cwd, "子项目 A")
	jar := filepath.Join(project, "target", "server.jar")
	if err := os.MkdirAll(filepath.Dir(jar), 0755); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{filepath.Join(cwd, ".git"), filepath.Join(project, "pom.xml"), jar} {
		if err := os.WriteFile(file, nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	argv := []string{"java", "-Xmx2g", "-jar", "./子项目 A/target/server.jar", "-jar", "/else/app.jar"}
	script, denied := verifiedUnixEntry(unixEntryArgumentAt("java", argv, cwd))
	if script != jar || denied {
		t.Fatalf("launch file %q denied=%v, want %q", script, denied, jar)
	}
	// The JVM may live inside an application bundle. The verified JAR
	// identifies the nested project even when its cwd is the workspace.
	row := snapshotRows([]listener{{cwd: cwd, script: script, appPath: "/Applications/IDE.app"}})[0]
	if row.ProjectKind != "project" || row.ProjectPath != project || !strings.Contains(strings.Join(row.Evidence, "\n"), jar) {
		t.Fatalf("expected nested JAR project, got %+v", row)
	}
	for _, tc := range []struct {
		runtime, cwd string
		argv         []string
	}{
		{"java", "", argv},
		{"java", "relative", argv},
		{"java", cwd, []string{"java", "Main", "-jar", "target/app.jar"}},
		{"java", cwd, []string{"java", "-jar", "../other/app.jar"}},
		{"node", cwd, []string{"node", "server.js"}},
		{"python", cwd, []string{"python", "app.py"}},
	} {
		if file := unixEntryArgumentAt(tc.runtime, tc.argv, tc.cwd); file != "" {
			t.Errorf("unexpected launch file %q for %+v", file, tc)
		}
	}
	if err := os.Remove(jar); err != nil {
		t.Fatal(err)
	}
	if file, _ := verifiedUnixEntry(unixEntryArgumentAt("java", argv, cwd)); file != "" {
		t.Errorf("missing JAR still attributed to %q", file)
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
