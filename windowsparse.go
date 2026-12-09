package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"regexp"
	"strings"
)

var windowsPythonName = regexp.MustCompile(`^pythonw?(3(\.[0-9]+)?)?\.exe$`)
var windowsErrorCode = regexp.MustCompile(`^[A-Za-z0-9_]{1,64}$`)

// Only an interpreter's entry point can identify a script. Later arguments
// may refer to data files or other projects.
func windowsScriptArgument(name string, args []string) string {
	if len(args) < 2 {
		return ""
	}
	name = strings.ToLower(name)
	node := name == "node.exe"
	if !node && !windowsPythonName.MatchString(name) {
		return ""
	}
	args = args[1:]
	for len(args) > 0 {
		flag := args[0]
		switch {
		case flag == "--":
			args = args[1:]
		case node && (flag == "--no-warnings" || flag == "--enable-source-maps"):
			args = args[1:]
			continue
		case !node && (flag == "-B" || flag == "-E" || flag == "-I" || flag == "-O" ||
			flag == "-OO" || flag == "-s" || flag == "-S" || flag == "-u"):
			args = args[1:]
			continue
		}
		break
	}
	if len(args) == 0 {
		return ""
	}
	file := strings.ReplaceAll(args[0], `\`, "/")
	if len(file) < 4 || file[1:3] != ":/" || !isDriveLetter(file[0]) {
		return ""
	}
	for _, part := range strings.Split(strings.ToLower(file[3:]), "/") {
		switch part {
		case "..", "node_modules", "site-packages":
			return ""
		}
	}
	ext := strings.ToLower(path.Ext(file))
	switch ext {
	case ".js", ".mjs", ".cjs", ".ts", ".mts", ".cts":
		if !node {
			return ""
		}
	case ".py", ".pyw":
		if node {
			return ""
		}
	default:
		return ""
	}
	return strings.ReplaceAll(file, "/", `\`)
}

func isDriveLetter(c byte) bool {
	return c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z'
}

func parseWindowsQuery(output []byte, wantedPort int, verify func(string, string) (string, bool), verifyExe func(string) (string, bool)) ([]listener, error) {
	header, details, _ := bytes.Cut(output, []byte{'\n'})
	header = bytes.TrimSpace(header)
	var sockets []struct {
		Address string
		Port    int
		PID     *int
		Created int64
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
		PID     *int
		Name    string
		Exe     string
		exePath string
		Line    string
		Started int64
		Denied  bool
		script  string
	}
	owners := make(map[int]*owner)
	for _, line := range bytes.Split(details, []byte{'\n'}) {
		var detail owner
		if json.Unmarshal(line, &detail) == nil && detail.PID != nil {
			owners[*detail.PID] = &detail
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
		// The listener was created by a different process if this PID was reused.
		if found && (socket.Created == 0 || p.Started <= socket.Created) {
			row.name = p.Name
			switch strings.ToLower(p.Name) {
			case "com.docker.backend.exe", "docker-proxy.exe", "wslrelay.exe", "wslhost.exe":
				row.forwarder = true
			}
			if p.Line != "" && p.Name != "" && !p.Denied {
				p.script, p.Denied = verify(p.Name, p.Line)
				p.Line = "" // Several sockets can belong to the same process.
			}
			if p.Exe != "" && p.script == "" && !row.forwarder {
				var denied bool
				p.exePath, denied = verifyExe(p.Exe)
				p.Denied = p.Denied || denied
				p.Exe = ""
			}
			row.script, row.denied, row.exePath = p.script, p.Denied, p.exePath
		}
		rows = append(rows, row)
	}
	return rows, nil
}
