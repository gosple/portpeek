//go:build windows || darwin

package main

import (
	"bufio"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestLiveJavaRelativeJar(t *testing.T) {
	if testing.Short() {
		t.Skip("requires a live JVM")
	}
	for _, tool := range []string{"javac", "jar", "java"} {
		path, err := exec.LookPath(tool)
		if err != nil {
			t.Skipf("JDK required: %s unavailable", tool)
		}
		// macOS ships a launcher stub even when no JDK is installed.
		if path == "/usr/bin/javac" && exec.CommandContext(t.Context(), "/usr/libexec/java_home", "-F").Run() != nil {
			t.Skip("no macOS JDK registered")
		}
	}
	temp, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(temp, "示例 仓库")
	if err := os.MkdirAll(filepath.Join(root, ".git"), 0755); err != nil {
		t.Fatal(err)
	}
	const source = `import java.net.*;
public class Listener {
    public static void main(String[] args) throws Exception {
        try (ServerSocket server = new ServerSocket(0, 1, InetAddress.getByName("127.0.0.1"))) {
            System.out.println(server.getLocalPort());
            Thread.sleep(60000);
        }
    }
}`
	if err := os.WriteFile(filepath.Join(root, "Listener.java"), []byte(source), 0644); err != nil {
		t.Fatal(err)
	}
	build := func(t *testing.T, tool string, args ...string) {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, tool, args...)
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%s: %v\n%s", tool, err, out)
		}
	}
	build(t, "javac", "Listener.java")
	for _, tc := range []struct{ kind, jar, project string }{
		{"workspace", filepath.FromSlash(".local/run/demo-server.jar"), root},
		{"project", filepath.FromSlash("子项目 A/target/app.jar"), filepath.Join(root, "子项目 A")},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			file := filepath.Join(root, tc.jar)
			if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
				t.Fatal(err)
			}
			if tc.kind == "project" {
				if err := os.WriteFile(filepath.Join(tc.project, "pom.xml"), nil, 0644); err != nil {
					t.Fatal(err)
				}
			}
			build(t, "jar", "cfe", tc.jar, "Listener", "Listener.class")
			ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, "java", "-Djava.net.preferIPv4Stack=true", "-jar", tc.jar)
			cmd.Dir = root
			cmd.Stderr = os.Stderr
			stdout, err := cmd.StdoutPipe()
			if err != nil {
				t.Fatal(err)
			}
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { cmd.Wait() })
			line, err := bufio.NewReader(stdout).ReadString('\n')
			if err != nil {
				t.Fatal(err)
			}
			port, err := strconv.Atoi(strings.TrimSpace(line))
			if err != nil || port < 1 || port > 65535 {
				t.Fatalf("unexpected JVM port %q", line)
			}
			rows, err := query(port)
			if err != nil {
				t.Fatal(err)
			}
			for _, row := range snapshotRows(rows) {
				if row.Port != port || row.PID != cmd.Process.Pid || row.Address != "127.0.0.1" {
					continue
				}
				if row.ProjectKind != tc.kind || !strings.EqualFold(row.ProjectPath, tc.project) ||
					!strings.Contains(strings.Join(row.Evidence, "\n"), file) {
					t.Fatalf("expected %s at %q from %q, got %+v", tc.kind, tc.project, file, row)
				}
				return
			}
			t.Fatalf("Java listener missing for PID %d on 127.0.0.1:%d", cmd.Process.Pid, port)
		})
	}
}
