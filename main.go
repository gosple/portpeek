package main

import (
	"cmp"
	_ "embed"
	"fmt"
	"io"
	"net"
	"os"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/charmbracelet/x/term"
)

//go:embed VERSION
var version string

type listener struct {
	address    string
	port       int
	pid        int // -1 when the kernel exposes the socket but not its owner
	name       string
	cwd        string
	script     string
	packageDir string // Package that declares the verified local launcher.
	appPath    string
	exePath    string
	parentExe  string // Verified Windows listening parent that ships this helper.
	cwdOnly    bool   // The directory itself was verified, but its surrounding mount view differs.
	denied     bool
	forwarder  bool

	// Launcher context. started uses the platform's raw process start time so a
	// recycled PID is never mistaken for the process that owns the socket.
	started    int64  // Windows: .NET ticks; 0 when unknown.
	parentPID  int    // Immediate parent that launched this listener, when verified.
	parentName string // Parent process name, e.g. powershell.exe.
	parentLine string // Parent command line, e.g. powershell -File start-backend.ps1.
}

// Keep process names and filesystem paths on one terminal line.
func display(value string) string {
	var result strings.Builder
	for _, r := range value {
		if unicode.IsPrint(r) {
			result.WriteRune(r)
		} else {
			escaped := strconv.QuoteRuneToASCII(r)
			result.WriteString(escaped[1 : len(escaped)-1])
		}
	}
	return result.String()
}

func usage() string {
	return tr("Usage  portpeek          Browse all visible TCP listeners\n       portpeek <port>   Look up a port, e.g. portpeek 3000",
		"用法  portpeek          浏览所有可见的 TCP 监听\n      portpeek <端口>   查询指定端口，例如 portpeek 3000")
}

func readErrorPrefix() string {
	return tr("Could not read TCP listeners. ", "读取 TCP 监听列表失败。")
}

func isTerminal(stream any) bool {
	file, ok := stream.(*os.File)
	return ok && term.IsTerminal(file.Fd())
}

func run(args []string, in io.Reader, out, errOut io.Writer, lookup func(int) ([]listener, error)) int {
	// The Mac app reads one snapshot from its bundled copy of this executable.
	snapshot := len(args) == 1 && args[0] == "--snapshot-json"
	if snapshot {
		args = nil
	}
	if len(args) == 1 {
		switch args[0] {
		case "-h", "--help":
			fmt.Fprintln(out, tr("Find local TCP listeners and their project directories.", "查看本机可见的 TCP 监听进程和项目目录。"))
			fmt.Fprintln(out, usage())
			fmt.Fprintln(out, tr("Set PORTPEEK_LANG to en or zh-CN to choose the output language.", "可设置 PORTPEEK_LANG 为 en 或 zh-CN 来选择界面语言。"))
			return 0
		case "--version":
			fmt.Fprintln(out, "portpeek", strings.TrimSpace(version))
			return 0
		}
	}
	var port uint64
	if len(args) == 1 {
		n, err := strconv.ParseUint(args[0], 10, 16)
		if err == nil {
			port = n
		}
	}
	if len(args) != 0 && port == 0 {
		fmt.Fprintln(errOut, tr("Enter a port number from 1 to 65535.", "请输入一个 1 到 65535 的端口号。"))
		fmt.Fprintln(errOut, usage())
		return 2
	}
	load := func() ([]listener, error) {
		rows, err := lookup(int(port))
		if err == nil && port == 0 {
			sortListeners(rows)
		}
		return rows, err
	}
	if port == 0 && !snapshot && isTerminal(in) && isTerminal(out) && os.Getenv("TERM") != "dumb" {
		if err := runTUI(in, out, load); err != nil {
			fmt.Fprintf(errOut, tr("Could not open the terminal interface. %s\n", "无法运行终端界面。%s\n"), display(err.Error()))
			return 1
		}
		return 0
	}
	rows, err := load()
	if err != nil {
		fmt.Fprintln(errOut, readErrorPrefix()+display(err.Error()))
		return 1
	}
	if snapshot {
		if err := writeSnapshot(out, rows); err != nil {
			fmt.Fprintf(errOut, tr("Could not write the listener list. %s\n", "无法输出监听列表。%s\n"), display(err.Error()))
			return 1
		}
		return 0
	}
	if len(rows) == 0 {
		if port == 0 {
			fmt.Fprintln(out, tr("No visible TCP listeners found.", "本次查询未发现可见的 TCP 监听记录。"))
		} else {
			fmt.Fprintf(out, tr("No visible TCP listeners found on port %d.\n", "本次查询未发现可见的 TCP %d 监听记录。\n"), port)
		}
		if runtime.GOOS == "darwin" {
			fmt.Fprintln(out, tr("Listeners owned by other users may be hidden.", "当前用户可能看不到其他用户的监听进程。"))
		}
	}
	for i, row := range rows {
		if i > 0 {
			fmt.Fprintln(out)
		}
		name := display(row.name)
		if name == "" {
			name = tr("Unknown process", "进程名未知")
		}
		pid := tr("unknown", "未知")
		if row.pid >= 0 {
			pid = strconv.Itoa(row.pid)
		}
		addr := net.JoinHostPort(display(row.address), strconv.Itoa(row.port))
		fmt.Fprintf(out, tr("%s   TCP listening   %s (PID %s)\n", "%s   TCP 正在监听   %s（PID %s）\n"), addr, name, pid)
		for _, line := range append(classifyProject(row).evidence, launchEvidence(row)...) {
			fmt.Fprintln(out, "  "+line)
		}
	}
	return 0
}

func sortListeners(rows []listener) {
	slices.SortStableFunc(rows, func(a, b listener) int {
		return cmp.Or(cmp.Compare(a.port, b.port), cmp.Compare(a.address, b.address), cmp.Compare(a.pid, b.pid))
	})
}
