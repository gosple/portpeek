package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"
)

func regularFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

func readPackageManifest(path string, manifest any) bool {
	file, err := os.Open(path)
	if err != nil {
		return false
	}
	defer file.Close()
	const limit = 256 * 1024
	raw, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil || len(raw) > limit {
		return false
	}
	return json.Unmarshal(raw, manifest) == nil
}

func declaresWorkspaces(path string) bool {
	var manifest struct {
		Workspaces json.RawMessage `json:"workspaces"`
	}
	if !readPackageManifest(path, &manifest) || len(manifest.Workspaces) == 0 {
		return false
	}
	switch manifest.Workspaces[0] {
	case '[', '{':
		return true
	}
	return false
}

// Inspect markers in this directory only; the caller controls traversal.
func projectMarker(dir string) (evidence string, workspace bool) {
	for _, name := range []string{"pnpm-workspace.yaml", "lerna.json", "nx.json", "go.work", "rush.json"} {
		if regularFile(filepath.Join(dir, name)) {
			return tr("contains ", "目录中有 ") + name, true
		}
	}
	manifest := filepath.Join(dir, "package.json")
	if regularFile(manifest) {
		if declaresWorkspaces(manifest) {
			return tr("package.json declares workspaces", "package.json 声明了 workspaces"), true
		}
		return tr("contains package.json", "目录中有 package.json"), false
	}
	for _, name := range []string{"pyproject.toml", "Cargo.toml", "go.mod", "pom.xml",
		"build.gradle", "build.gradle.kts", "setup.py", "Gemfile", "composer.json"} {
		if regularFile(filepath.Join(dir, name)) {
			return tr("contains ", "目录中有 ") + name, false
		}
	}
	if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
		return tr("contains .git", "目录中有 .git"), true
	}
	return "", false
}

// A filesystem location usable in Finder or Explorer is kept apart from descriptive
// messages, so an unknown owner can never turn into a clickable location.
type projectInfo struct {
	kind, path, hint string
	evidence         []string
}

func executablePathEvidence() string {
	return tr("Evidence  The system reports this executable path. The project directory is unknown.", "依据  系统报告的可执行文件路径。项目目录未知。")
}

func unverifiedDirectoryEvidence() string {
	return tr("No project directory could be verified.", "未取得可核实的项目目录，项目未知。")
}

func classifyProject(row listener) projectInfo {
	if row.forwarder {
		return projectInfo{kind: "forwarder", hint: tr("Port forwarder, backend unknown", "端口转发，后端未知"),
			evidence: []string{tr("This process may forward the port. The backend project is unknown.", "该进程可能负责端口转发，仅凭它无法确定后端项目。")}}
	}
	dir := row.cwd
	source := tr("Working directory  ", "进程工作目录  ") + display(dir)
	// An app opened from a terminal can inherit any working directory.
	// A verified launch file is stronger evidence of a project it hosts.
	if row.appPath != "" && row.script == "" && row.packageDir == "" {
		lines := []string{tr("Mac app  ", "Mac 应用  ") + display(row.appPath),
			tr("Evidence  The system reports an executable inside this app bundle.", "依据  系统报告的进程程序位于这个应用包内。")}
		if dir != "" && filepath.Dir(dir) != dir {
			lines = append(lines, source)
		}
		return projectInfo{"application", row.appPath, display(row.appPath), lines}
	}
	if row.script != "" {
		dir = filepath.Dir(row.script)
		source = tr("Verified launch file  ", "已核实的启动文件  ") + display(row.script)
	}
	if row.packageDir != "" {
		dir = row.packageDir
		source = tr("Local Vite entry  ", "本地 Vite 启动文件  ") + display(row.script) +
			tr(" (Vite is declared in this package's package.json).", "（该项目的 package.json 声明了 Vite 依赖）。")
	}
	home, _ := os.UserHomeDir()
	root := dir != "" && filepath.Dir(dir) == dir
	if dir != "" && !root && dir != home && !row.cwdOnly {
		// Respect home and volume roots. The nearest marker wins, including a
		// shared workspace marker which cannot identify a specific child app.
		for candidate, n := dir, 0; n < 8 && candidate != home && filepath.Dir(candidate) != candidate; n++ {
			marker, workspace := projectMarker(candidate)
			if marker != "" {
				kind, heading := "project", tr("Likely project directory  ", "可能的项目目录  ")
				if workspace {
					kind, heading = "workspace", tr("Likely repository directory (subproject unknown)  ", "可能的仓库目录（具体子项目未知）  ")
				}
				path := display(candidate)
				lines := []string{heading + path, source, fmt.Sprintf(tr("Evidence  %s: %s.", "依据  %s：%s。"), path, marker)}
				if !workspace {
					lines = append(lines, tr("If several apps share this directory, the specific subproject is unknown.", "如果多个应用共用这个目录，具体子项目未知。"))
				}
				return projectInfo{kind, candidate, path, lines}
			}
			if row.packageDir != "" {
				break // The local installation supports only its declaring package.
			}
			candidate = filepath.Dir(candidate)
		}
	}
	switch {
	case row.packageDir != "":
		return projectInfo{kind: "unknown", hint: tr("Directory unavailable", "未取得目录"), evidence: []string{source}}
	case row.script != "":
		path := display(dir)
		return projectInfo{"script", dir, path, []string{source, tr("Launch file directory  ", "启动文件所在目录  ") + path,
			tr("The project root and subproject are unknown.", "项目根目录和具体子项目未知。")}}
	case row.exePath != "" && (dir == "" || root || dir == home):
		path := display(row.exePath)
		lines := []string{tr("Executable file  ", "程序文件  ") + path,
			executablePathEvidence()}
		if dir != "" {
			lines = append(lines, source)
		}
		if row.denied {
			lines = append(lines, tr("The system denied access to some process details.", "系统拒绝访问部分进程信息。"))
		}
		return projectInfo{"executable", row.exePath, path, lines}
	case row.denied && (dir == "" || root || dir == home):
		return projectInfo{kind: "denied", hint: tr("Directory access denied", "目录访问被拒"),
			evidence: []string{tr("The system denied access to the process. Its project directory could not be verified.", "系统拒绝访问，无法核实该进程的项目目录。")}}
	case root, dir != "" && dir == home:
		hint := tr("Home directory only", "仅有用户主目录")
		reason := tr("Only the home directory is known. The project is unknown.", "只取得了用户主目录，项目未知。")
		if root {
			hint = tr("Volume root only", "仅有磁盘根目录")
			reason = tr("Only the volume root is known. The project is unknown.", "只取得了磁盘根目录，项目未知。")
		}
		return projectInfo{kind: "unknown", hint: hint, evidence: []string{source, reason}}
	}
	if dir != "" {
		return projectInfo{"directory", dir, display(dir), []string{source,
			tr("The working directory alone does not identify a project or subproject.", "仅凭工作目录无法确定项目或具体子项目。")}}
	}
	return projectInfo{kind: "unknown", hint: tr("Directory unavailable", "未取得目录"),
		evidence: []string{unverifiedDirectoryEvidence()}}
}

// .NET reports process times as 100 ns ticks since 0001-01-01. Windows keeps
// this value only to prove a process is the socket owner; here it is also
// turned back into a readable start time.
const dotNetTicksAtUnixEpoch = 621355968000000000

func listenerStartTime(ticks int64) (time.Time, bool) {
	if ticks <= dotNetTicksAtUnixEpoch {
		return time.Time{}, false
	}
	since := ticks - dotNetTicksAtUnixEpoch
	return time.Unix(since/10_000_000, (since%10_000_000)*100).Local(), true
}

func shortenLine(value string, limit int) string {
	runes := []rune(value)
	if limit <= 0 || len(runes) <= limit {
		return value
	}
	return string(runes[:limit]) + "…"
}

// launchEvidence answers "who started this process" for a listener. The parent
// is only set once its start time proves it predates the listener, so a reused
// PID is never presented as the launcher.
func launchEvidence(row listener) []string {
	var lines []string
	if started, ok := listenerStartTime(row.started); ok {
		lines = append(lines, tr("Started  ", "启动时间  ")+started.Format("2006-01-02 15:04:05"))
	}
	if row.parentPID > 0 || row.parentName != "" || row.parentLine != "" {
		name := display(row.parentName)
		if name == "" {
			name = tr("unknown process", "进程名未知")
		}
		line := tr("Launched by  ", "启动来源  ") + name
		if row.parentPID > 0 {
			line += fmt.Sprintf(tr(" (PID %d)", "（PID %d）"), row.parentPID)
		}
		if row.parentLine != "" {
			line += "  ·  " + shortenLine(display(row.parentLine), 400)
		}
		lines = append(lines, line)
	}
	return lines
}
