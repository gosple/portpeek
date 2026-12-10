package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

func TestWindowsViteLaunchAttribution(t *testing.T) {
	root := t.TempDir()
	app := filepath.Join(root, "示例 项目", "peer-ui")
	const manifest = `{"devDependencies":{"vite":"^6.0.0"}}`
	const viteEntry = `node_modules\vite\bin\vite.js`

	write := func(name, contents string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(name), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(contents), 0644); err != nil {
			t.Fatal(err)
		}
	}
	launch := func(t *testing.T, args ...string) windowsLaunch {
		t.Helper()
		line := windows.ComposeCommandLine(append([]string{`C:\Program Files\nodejs\node.exe`}, args...))
		got, denied := windowsVerifiedLaunch("node.exe", line, 0, 0)
		if denied {
			t.Fatalf("unexpected access denial for %q", args)
		}
		return got
	}
	entry := filepath.Join(app, viteEntry)
	write(filepath.Join(app, "package.json"), manifest)
	write(entry, "")
	write(filepath.Join(app, "node_modules", ".bin", "vite.cmd"), "")
	// npm's Windows shim appends "\..\vite\bin\vite.js" to %~dp0,
	// which already ends in a separator. Keep the original spelling.
	shim := app + `\node_modules\.bin\\..\vite\bin\vite.js`
	for name, path := range map[string]string{"direct": entry, "npm shim": shim} {
		t.Run(name, func(t *testing.T) {
			got := launch(t, path, "--host", "127.0.0.1", "--strictPort")
			if !strings.EqualFold(got.packageDir, app) {
				t.Fatalf("packageDir = %q, want %q", got.packageDir, app)
			}
			row := snapshotRows([]listener{{port: 8898, script: got.script, packageDir: got.packageDir}})[0]
			if row.ProjectKind != "project" || !strings.EqualFold(row.ProjectPath, app) {
				t.Errorf("snapshot project = (%q, %q), want project %q", row.ProjectKind, row.ProjectPath, app)
			}
		})
	}

	noManifest := filepath.Join(root, "no-manifest")
	noDependency := filepath.Join(root, "no-dependency")
	noEntry := filepath.Join(root, "no-entry")
	write(filepath.Join(noManifest, viteEntry), "")
	write(filepath.Join(noDependency, viteEntry), "")
	write(filepath.Join(noDependency, "package.json"), `{"name":"sample"}`)
	write(filepath.Join(noEntry, "package.json"), manifest)

	cache := filepath.Join(root, "npm-cache", "_npx", "run-id")
	nested := filepath.Join(app, "node_modules", "another-package")
	for _, dir := range []string{cache, nested} {
		write(filepath.Join(dir, "package.json"), manifest)
		write(filepath.Join(dir, viteEntry), "")
	}
	otherCLI := filepath.Join(app, "node_modules", "another-cli", "bin", "vite.js")
	write(otherCLI, "")
	otherRoot := filepath.Join(root, "other-app")
	config := filepath.Join(otherRoot, "vite.config.js")
	write(config, "")

	for _, tc := range []struct {
		name string
		args []string
	}{
		{"no package manifest", []string{filepath.Join(noManifest, viteEntry)}},
		{"no Vite declaration", []string{filepath.Join(noDependency, viteEntry)}},
		{"missing Vite entry", []string{filepath.Join(noEntry, viteEntry)}},
		{"npm exec cache", []string{filepath.Join(cache, viteEntry)}},
		{"nested dependency install", []string{filepath.Join(nested, viteEntry)}},
		{"another CLI", []string{otherCLI}},
		{"other project root", []string{entry, otherRoot}},
		{"external config", []string{entry, "--config", config}},
		{"relative", []string{viteEntry}},
		{"UNC", []string{`\\localhost\share\peer-ui\` + viteEntry}},
		{"traversal outside shim", []string{app + `\node_modules\another-package\..\vite\bin\vite.js`}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := launch(t, tc.args...)
			if got.packageDir != "" || got.script != "" {
				t.Errorf("unexpected project evidence for %q: %+v", tc.args, got)
			}
		})
	}
	t.Run("ordinary Node script", func(t *testing.T) {
		script := filepath.Join(app, "server.js")
		write(script, "")
		got := launch(t, script)
		if got.packageDir != "" || !strings.EqualFold(got.script, script) {
			t.Errorf("ordinary script evidence = %+v, want script %q", got, script)
		}
	})
}
