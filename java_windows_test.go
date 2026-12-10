package main

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

func javaProjectFixture(t *testing.T) (project, jar string) {
	t.Helper()
	project = filepath.Join(t.TempDir(), "示例 项目", "demo_shop", "shop-admin")
	jar = filepath.Join(project, "target", "app.jar")
	if err := os.MkdirAll(filepath.Dir(jar), 0755); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{filepath.Join(project, "pom.xml"), jar} {
		if err := os.WriteFile(file, nil, 0644); err != nil {
			t.Fatal(err)
		}
	}
	return project, jar
}

// Exercise the production consumer of the CIM rows, including local file
// verification and the fallback to the JVM executable.
func javaListenerSnapshot(t *testing.T, exe string, args ...string) snapshotRow {
	t.Helper()
	name := filepath.Base(exe)
	line := windows.ComposeCommandLine(append([]string{exe}, args...))
	data := fmt.Sprintf(`[{"address":"::","port":8080,"pid":111,"created":200}]
{"pid":111,"name":%q,"started":100,"line":%q,"exe":%q}`, name, line, exe)
	rows, err := parseWindowsQuery([]byte(data), 8080, windowsVerifiedLaunch, windowsVerifiedLocalFile)
	if err != nil || len(rows) != 1 {
		t.Fatalf("got %d listeners, error %v", len(rows), err)
	}
	row := snapshotRows(rows)[0]
	if row.Name != name || row.PID != 111 || row.Port != 8080 {
		t.Fatalf("listener identity changed: %+v", row)
	}
	return row
}

func TestWindowsJavaJarAttribution(t *testing.T) {
	project, jar := javaProjectFixture(t)
	for _, name := range []string{"java.exe", "javaw.exe"} {
		exe := filepath.Join(t.TempDir(), name)
		if err := os.WriteFile(exe, nil, 0644); err != nil {
			t.Fatal(err)
		}
		for _, tc := range []struct {
			name        string
			args        []string
			wantProject bool
		}{
			{"jar with application arguments", []string{"-Xmx512m", "-Dspring.profiles.active=dev", "-jar", jar, "--server.port=8080"}, true},
			{"main class with jar argument", []string{"example.Main", "-jar", jar}, false},
			{"classpath with main class", []string{"-cp", jar, "example.Main", "-jar", jar}, false},
			{"relative jar", []string{"-jar", `target\app.jar`}, false},
			{"UNC jar", []string{"-jar", `\\host\share\app.jar`}, false},
			{"missing jar", []string{"-jar", filepath.Join(project, "target", "missing.jar")}, false},
		} {
			t.Run(name+"/"+tc.name, func(t *testing.T) {
				row := javaListenerSnapshot(t, exe, tc.args...)
				kind, path := "executable", exe
				if tc.wantProject {
					kind, path = "project", project
				}
				if row.ProjectKind != kind || row.ProjectPath != path {
					t.Fatalf("got (%q, %q), want (%q, %q)", row.ProjectKind, row.ProjectPath, kind, path)
				}
			})
		}
	}
}
