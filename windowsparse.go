package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"regexp"
	"strings"
)

var windowsPythonName = regexp.MustCompile(`^pythonw?(3(\.[0-9]+)?)?\.exe$`)
var windowsErrorCode = regexp.MustCompile(`^[A-Za-z0-9_]{1,64}$`)
var windowsViteEntry = regexp.MustCompile(`(?i)^([a-z]:/[^:]+)/node_modules/(?:\.bin/+\.\./+)?vite/bin/vite\.js$`)

type windowsLaunch struct {
	script, packageDir string
}

func windowsRuntime(name string) string {
	name = strings.ToLower(name)
	switch {
	case name == "node.exe":
		return "node"
	case name == "java.exe" || name == "javaw.exe":
		return "java"
	case windowsPythonName.MatchString(name):
		return "python"
	}
	return ""
}

// Only an interpreter's entry point can identify a script. Later arguments
// may refer to data files or other projects.
func windowsLaunchArguments(name string, args []string) windowsLaunch {
	if len(args) < 2 {
		return windowsLaunch{}
	}
	runtimeName := windowsRuntime(name)
	node, java, python := runtimeName == "node", runtimeName == "java", runtimeName == "python"
	if !node && !java && !python {
		return windowsLaunch{}
	}
	args = args[1:]
	if java {
		args = javaJarArgs(args)
	}
	for len(args) > 0 && !java {
		flag := args[0]
		switch {
		case flag == "--":
			args = args[1:]
		case node && (flag == "--no-warnings" || flag == "--enable-source-maps"):
			args = args[1:]
			continue
		case python && (flag == "-B" || flag == "-E" || flag == "-I" || flag == "-O" ||
			flag == "-OO" || flag == "-s" || flag == "-S" || flag == "-u"):
			args = args[1:]
			continue
		}
		break
	}
	if len(args) == 0 {
		return windowsLaunch{}
	}
	file := strings.ReplaceAll(args[0], `\`, "/")
	if len(file) < 4 || file[1:3] != ":/" || !isDriveLetter(file[0]) {
		return windowsLaunch{}
	}
	// npm's Windows shim invokes .bin\..\vite\bin\vite.js. Only this
	// known traversal can identify a package-local launcher.
	if node {
		if match := windowsViteEntry.FindStringSubmatch(file); match != nil && windowsViteDefaultRoot(args[1:]) {
			dir := match[1]
			for _, part := range strings.Split(strings.ToLower(dir[3:]), "/") {
				switch part {
				case "", ".", "..", "node_modules", "site-packages", ".npm", "_npx":
					return windowsLaunch{}
				}
			}
			return windowsLaunch{
				script:     strings.ReplaceAll(path.Clean(file), "/", `\`),
				packageDir: strings.ReplaceAll(dir, "/", `\`),
			}
		}
	}
	for _, part := range strings.Split(strings.ToLower(file[3:]), "/") {
		switch part {
		case "..", "node_modules", "site-packages":
			return windowsLaunch{}
		}
	}
	ext := strings.ToLower(path.Ext(file))
	switch ext {
	case ".js", ".mjs", ".cjs", ".ts", ".mts", ".cts":
		if !node {
			return windowsLaunch{}
		}
	case ".py", ".pyw":
		if !python {
			return windowsLaunch{}
		}
	case ".jar":
		lower := strings.ToLower(file)
		if !java || path.Clean(file) != file || strings.Contains(file[3:], ":") ||
			strings.Contains(lower, "/.m2/repository/") || strings.Contains(lower, "/.gradle/caches/") {
			return windowsLaunch{}
		}
	default:
		return windowsLaunch{}
	}
	return windowsLaunch{script: strings.ReplaceAll(file, "/", `\`)}
}

// Positional roots, alternate configs and unfamiliar options can select a
// different project from the one where Vite was installed.
func windowsViteDefaultRoot(args []string) bool {
	if len(args) > 0 && (args[0] == "serve" || args[0] == "dev") {
		args = args[1:]
	}
	for len(args) > 0 {
		flag, _, inline := strings.Cut(args[0], "=")
		args = args[1:]
		switch flag {
		case "--force", "--strictPort":
			if inline {
				return false
			}
		case "--host", "--port", "--mode":
			if !inline {
				if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
					args = args[1:]
				} else if flag != "--host" {
					return false
				}
			}
		default:
			return false
		}
	}
	return true
}

func isDriveLetter(c byte) bool {
	return c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z'
}

func windowsExecutableName(file string) string {
	return path.Base(strings.ReplaceAll(file, `\`, "/"))
}

func sharedWindowsHost(file string) bool {
	name := strings.ToLower(windowsExecutableName(file))
	switch name {
	case "node.exe", "deno.exe", "bun.exe", "py.exe", "pyw.exe", "java.exe", "javaw.exe",
		"dotnet.exe", "ruby.exe", "rubyw.exe", "perl.exe", "php.exe", "php-cgi.exe", "electron.exe",
		"cmd.exe", "conhost.exe", "powershell.exe", "pwsh.exe", "wscript.exe", "cscript.exe",
		"svchost.exe", "dllhost.exe", "rundll32.exe", "w3wp.exe", "services.exe", "explorer.exe":
		return true
	}
	return windowsPythonName.MatchString(name)
}

// A direct process parent is not necessarily the software that ships the
// child. Require a recognized packaged-resource layout beneath the parent's
// own installation directory, with the original spelling of path components.
func windowsPackagedHelper(parentExe, childExe string) bool {
	clean := func(file string) string {
		s := strings.ReplaceAll(file, `\`, "/")
		if len(s) < 7 || !isDriveLetter(s[0]) || s[1:3] != ":/" || strings.Contains(s[3:], ":") ||
			path.Clean(s) != s || !strings.EqualFold(path.Ext(s), ".exe") {
			return ""
		}
		return strings.ToLower(s[:1]) + s[1:]
	}
	parent, child := clean(parentExe), clean(childExe)
	if parent == "" || child == "" || sharedWindowsHost(parent) || sharedWindowsHost(child) {
		return false
	}
	dir := path.Dir(parent)
	rel, inside := strings.CutPrefix(child, dir+"/")
	if !inside || len(dir) <= 3 {
		return false
	}
	// Windows can be installed under a non-default directory name.
	winDir := strings.ToLower(strings.TrimRight(strings.ReplaceAll(os.Getenv("SystemRoot"), `\`, "/"), "/"))
	dirLower := strings.ToLower(dir)
	if winDir != "" && (dirLower == winDir || strings.HasPrefix(dirLower, winDir+"/")) {
		return false
	}
	first, _, _ := strings.Cut(dirLower[3:], "/")
	if first == "windows" || first == "winnt" {
		return false
	}
	switch path.Base(dirLower) {
	case "system32", "syswow64", "winsxs", "program files", "program files (x86)", "common files",
		"programdata", "users", "appdata", "local", "locallow", "roaming", "programs", "temp":
		return false
	}
	rel = strings.ToLower(rel)
	return strings.HasPrefix(rel, "resources/bin/") || strings.HasPrefix(rel, "resources/app/") ||
		strings.HasPrefix(rel, "resources/app.asar.unpacked/")
}

func windowsOwnerMatches(created, started, readStarted int64) bool {
	if created == 0 {
		return readStarted == 0 || started < readStarted
	}
	if started <= created {
		return true
	}
	// The TCP provider can report creation at whole-second precision. Accept
	// a process started within that second only if it already held this PID
	// before the socket read and still held it at the later owner lookup.
	const ticksPerSecond = 10_000_000
	return created%ticksPerSecond == 0 && started-created < ticksPerSecond && started < readStarted
}

func parseWindowsQuery(output []byte, wantedPort int, verify func(string, string, int, int64) (windowsLaunch, bool), verifyExe func(string) (string, bool)) ([]listener, error) {
	header, details, _ := bytes.Cut(output, []byte{'\n'})
	header = bytes.TrimSpace(header)
	var sockets []struct {
		Address     string
		Port        int
		PID         *int
		Created     int64
		ReadStarted int64
	}
	if len(header) == 0 || header[0] != '[' || json.Unmarshal(header, &sockets) != nil {
		var failure struct{ ListError string }
		json.Unmarshal(header, &failure)
		switch failure.ListError {
		case "InvalidClass", "InvalidNamespace":
			return nil, fmt.Errorf(tr("The Windows TCP connection service is unavailable (%s).", "Windows 缺少 TCP 连接查询服务（%s）。"), failure.ListError)
		case "InvalidQuery", "NotSupported":
			return nil, fmt.Errorf(tr("Windows could not query TCP listeners (%s).", "Windows 无法执行此监听查询（%s）。"), failure.ListError)
		}
		if windowsErrorCode.MatchString(failure.ListError) {
			return nil, fmt.Errorf(tr("Windows returned system error %s while querying TCP listeners.", "Windows 查询监听表时返回系统错误 %s。"), failure.ListError)
		}
		return nil, errors.New(tr("Could not read the full list of TCP listeners from Windows.", "未能从 Windows 系统读取完整的 TCP 监听列表。"))
	}
	type owner struct {
		PID           *int
		Parent        int
		Name          string
		Exe           string
		exePath       string
		Line          string
		Started       int64
		Denied        bool
		ParentRecord  bool `json:"parentRecord"`
		launch        windowsLaunch
		timedListener bool
	}
	owners := make(map[int]*owner)
	// Parent descriptions share the PID namespace with owners, so they are kept
	// apart from socket owners and only consulted for a verified parent link.
	type parentInfo struct {
		Name    string
		Line    string
		Started int64
	}
	parents := make(map[int]parentInfo)
	for _, line := range bytes.Split(details, []byte{'\n'}) {
		var detail owner
		if json.Unmarshal(line, &detail) == nil && detail.PID != nil {
			if detail.ParentRecord {
				parents[*detail.PID] = parentInfo{Name: detail.Name, Line: detail.Line, Started: detail.Started}
			} else {
				owners[*detail.PID] = &detail
			}
		}
	}
	rows := make([]listener, 0, len(sockets))
	for _, socket := range sockets {
		if socket.Address == "" || socket.PID == nil || socket.Port < 1 || socket.Port > 65535 {
			return nil, errors.New(tr("Windows returned an incomplete listener record.", "Windows 返回了不完整的监听记录。"))
		}
		if wantedPort != 0 && socket.Port != wantedPort {
			return nil, errors.New(tr("Windows returned a listening port that does not match the query.", "Windows 返回的监听端口与查询不符。"))
		}
		row := listener{address: socket.Address, port: socket.Port, pid: *socket.PID}
		p, found := owners[row.pid]
		if found && windowsOwnerMatches(socket.Created, p.Started, socket.ReadStarted) {
			p.timedListener = p.timedListener || socket.Created > 0 || socket.ReadStarted > 0
			row.name = p.Name
			switch strings.ToLower(p.Name) {
			case "com.docker.backend.exe", "docker-proxy.exe", "wslrelay.exe", "wslhost.exe":
				row.forwarder = true
			}
			if p.Line != "" && p.Name != "" && !p.Denied {
				p.launch, p.Denied = verify(p.Name, p.Line, row.pid, p.Started)
				p.Line = "" // Several sockets can belong to the same process.
			}
			if p.Exe != "" && p.launch.script == "" && !row.forwarder {
				var denied bool
				p.exePath, denied = verifyExe(p.Exe)
				p.Denied = p.Denied || denied
				p.Exe = ""
			}
			row.script, row.packageDir = p.launch.script, p.launch.packageDir
			row.denied, row.exePath = p.Denied, p.exePath
			row.started = p.Started
			// Only link a parent that existed before this listener started. A
			// recycled PID cannot then be shown as its launcher.
			if p.Parent > 0 && p.Started > 0 {
				if parent, ok := parents[p.Parent]; ok && parent.Started > 0 && parent.Started < p.Started {
					row.parentPID, row.parentName, row.parentLine = p.Parent, parent.Name, parent.Line
				}
			}
		}
		rows = append(rows, row)
	}
	// exePath was verified only for a matched socket owner above. Thus neither
	// a non-listening parent nor an entry with a recycled PID can supply it.
	for i := range rows {
		row := &rows[i]
		if row.exePath == "" || (sockets[i].Created <= 0 && sockets[i].ReadStarted <= 0) {
			continue
		}
		child := owners[row.pid]
		parent := owners[child.Parent]
		if child.Parent > 0 && parent != nil && parent.timedListener && parent.Started > 0 && parent.Started < child.Started &&
			parent.exePath != "" && !child.Denied && !parent.Denied &&
			strings.EqualFold(windowsExecutableName(row.exePath), row.name) && strings.EqualFold(windowsExecutableName(parent.exePath), parent.Name) &&
			windowsPackagedHelper(parent.exePath, row.exePath) {
			row.parentExe = parent.exePath
		}
	}
	return rows, nil
}
