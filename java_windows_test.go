package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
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
	return javaListenerForOwner(t, exe, 111, 100, args...)
}

func javaListenerForOwner(t *testing.T, exe string, pid int, started int64, args ...string) snapshotRow {
	t.Helper()
	name := filepath.Base(exe)
	line := windows.ComposeCommandLine(append([]string{exe}, args...))
	data := fmt.Sprintf(`[{"address":"::","port":8080,"pid":%d,"created":%d}]
{"pid":%d,"name":%q,"started":%d,"line":%q,"exe":%q}`, pid, started+100, pid, name, started, line, exe)
	rows, err := parseWindowsQuery([]byte(data), 8080, windowsVerifiedLaunch, windowsVerifiedLocalFile)
	if err != nil || len(rows) != 1 {
		t.Fatalf("got %d listeners, error %v", len(rows), err)
	}
	row := snapshotRows(rows)[0]
	if row.Name != name || row.PID != pid || row.Port != 8080 {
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
			{"relative jar without a verified owner", []string{"-jar", `target\app.jar`}, false},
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

// Use a real, accessible process handle even on a machine without a JDK.
// The CIM fixture supplies the Java command line, PID and creation timestamp.
func currentOwnerTicks(t *testing.T) int64 {
	t.Helper()
	var created, exit, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(windows.CurrentProcess(), &created, &exit, &kernel, &user); err != nil {
		t.Fatal(err)
	}
	ticks := int64(created.HighDateTime)<<32 + int64(created.LowDateTime) + 504911232000000000
	return ticks - ticks%10
}

func TestWindowsRelativeJarRequiresMatchingOwnerAndLocalFile(t *testing.T) {
	project, jar := javaProjectFixture(t)
	t.Chdir(project)
	exe := filepath.Join(t.TempDir(), "javaw.exe")
	if err := os.WriteFile(exe, nil, 0644); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{`.m2\repository\app.jar`, `.gradle\caches\app.jar`, `node_modules\app.jar`} {
		if err := os.MkdirAll(filepath.Dir(name), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, nil, 0644); err != nil {
			t.Fatal(err)
		}
	}
	started := currentOwnerTicks(t)
	for _, tc := range []struct {
		name  string
		start int64
		args  []string
		want  bool
	}{
		{"relative", started, []string{"-Xmx64m", "-jar", `.\target\app.jar`, "--server.port=8080"}, true},
		{"slash", started, []string{"-jar", "target/app.jar"}, true},
		{"wrong process generation", started - 10, []string{"-jar", "target/app.jar"}, false},
		{"unknown generation", 0, []string{"-jar", "target/app.jar"}, false},
		{"application argument", started, []string{"Main", "-jar", "target/app.jar"}, false},
		{"missing file", started, []string{"-jar", "target/missing.jar"}, false},
		{"directory traversal", started, []string{"-jar", "target/../target/app.jar"}, false},
		{"drive relative", started, []string{"-jar", filepath.VolumeName(project) + `target\app.jar`}, false},
		{"maven cache", started, []string{"-jar", ".m2/repository/app.jar"}, false},
		{"gradle cache", started, []string{"-jar", ".gradle/caches/app.jar"}, false},
		{"dependency", started, []string{"-jar", "node_modules/app.jar"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			row := javaListenerForOwner(t, exe, os.Getpid(), tc.start, tc.args...)
			if tc.want {
				if row.ProjectKind != "project" || row.ProjectPath != project || !strings.Contains(strings.Join(row.Evidence, "\n"), jar) {
					t.Fatalf("missing verified JAR: %+v", row)
				}
			} else if row.ProjectKind != "executable" || row.ProjectPath != exe {
				t.Fatalf("expected only the executable: %+v", row)
			}
		})
	}
}

func TestWindowsRelativeJarDoesNotFollowJunction(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "other")
	if err := os.Mkdir(target, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(target, "app.jar"), nil, 0644); err != nil {
		t.Fatal(err)
	}
	system, err := windows.GetSystemDirectory()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), filepath.Join(system, "cmd.exe"), "/d", "/c", "mklink", "/J", "run", "other")
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("create test junction: %v %s", err, out)
	}
	file := filepath.Join(root, "run", "app.jar")
	if !regularFile(file) {
		t.Fatal("test junction did not resolve to the JAR")
	}
	if got, _ := windowsVerifiedRelativeJar(file); got != "" {
		t.Fatalf("followed junction to %q", got)
	}
}
