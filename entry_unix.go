//go:build darwin || linux

package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var pythonRuntime = regexp.MustCompile(`^python([23](\.[0-9]+)?t?)?$`)

// Use the kernel's executable path for the interpreter identity. Process
// titles and argv[0] can both be changed by the application.
func unixRuntime(executable string) string {
	switch name := strings.ToLower(filepath.Base(executable)); {
	case name == "node" || name == "nodejs":
		return "node"
	case pythonRuntime.MatchString(name):
		return "python"
	case name == "java":
		return "java"
	}
	return ""
}

func unixEntryArgument(runtime string, argv []string) string {
	if runtime == "" || len(argv) < 2 {
		return ""
	}
	args := argv[1:]
	for len(args) > 0 {
		arg := args[0]
		if runtime == "java" {
			if arg == "-jar" {
				args = args[1:]
				break
			}
			// Only skip options that consume no following argument. A class
			// name ends JVM options; its own arguments can also include "-jar".
			if !(strings.HasPrefix(arg, "-D") || strings.HasPrefix(arg, "-X") ||
				arg == "-ea" || arg == "-da" || arg == "-server" || arg == "-client") {
				return ""
			}
		} else if arg == "--" {
			args = args[1:]
			break
		} else if runtime == "node" && (arg == "--no-warnings" || arg == "--enable-source-maps" ||
			arg == "--inspect" || strings.HasPrefix(arg, "--inspect=")) {
			// These Node flags have no separate operand.
		} else if runtime == "python" && len(arg) > 1 && arg[0] == '-' && strings.Trim(arg[1:], "BEIOPsSu") == "" {
			// Python permits combinations such as -Bu, as well as -OO.
		} else {
			break
		}
		args = args[1:]
	}
	if len(args) == 0 || !filepath.IsAbs(args[0]) || filepath.Clean(args[0]) != args[0] {
		return ""
	}
	switch strings.ToLower(filepath.Ext(args[0])) {
	case ".js", ".mjs", ".cjs", ".ts", ".mts", ".cts":
		if runtime == "node" {
			return args[0]
		}
	case ".py", ".pyw", ".pyz":
		if runtime == "python" {
			return args[0]
		}
	case ".jar":
		if runtime == "java" {
			return args[0]
		}
	}
	return ""
}

func installedUnixEntry(path string) bool {
	path = strings.ToLower(path)
	for _, root := range []string{"/bin/", "/sbin/", "/usr/bin/", "/usr/sbin/", "/usr/lib/", "/usr/share/",
		"/usr/local/bin/", "/usr/local/lib/", "/usr/local/share/", "/usr/local/cellar/", "/opt/homebrew/",
		"/system/", "/library/", "/applications/", "/nix/store/", "/snap/"} {
		if strings.HasPrefix(path, root) {
			return true
		}
	}
	for _, part := range strings.Split(path, "/") {
		if strings.HasSuffix(part, ".app") {
			return true
		}
		switch part {
		case "node_modules", "site-packages", "dist-packages", ".nvm", ".volta", ".npm", ".pnpm", ".pyenv":
			return true
		}
	}
	return strings.Contains(path, "/.local/bin/") || strings.Contains(path, "/.local/share/") ||
		strings.Contains(path, "/library/application support/") || strings.Contains(path, "/.asdf/installs/") ||
		strings.Contains(path, "/.m2/repository/") || strings.Contains(path, "/.gradle/caches/")
}

func verifiedUnixEntry(path string) (string, bool) {
	if path == "" || installedUnixEntry(path) {
		return "", false
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil || installedUnixEntry(resolved) {
		return "", os.IsPermission(err)
	}
	info, err := os.Stat(resolved)
	if err != nil || !info.Mode().IsRegular() {
		return "", os.IsPermission(err)
	}
	return resolved, false
}

// This is the executable itself, including installed runtimes and system
// programs. It is separate from a project's entry script or JAR.
func verifiedUnixExecutable(path string) string {
	if !filepath.IsAbs(path) {
		return ""
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return ""
	}
	info, err := os.Stat(resolved)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0111 == 0 {
		return ""
	}
	return resolved
}
