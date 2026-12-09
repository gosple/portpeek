package main

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
)

func regularFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

func declaresWorkspaces(path string) bool {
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
	var manifest struct {
		Workspaces json.RawMessage `json:"workspaces"`
	}
	if json.Unmarshal(raw, &manifest) != nil || len(manifest.Workspaces) == 0 {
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
			return "目录中有 " + name, true
		}
	}
	manifest := filepath.Join(dir, "package.json")
	if regularFile(manifest) {
		if declaresWorkspaces(manifest) {
			return "package.json 声明了 workspaces", true
		}
		return "目录中有 package.json", false
	}
	for _, name := range []string{"pyproject.toml", "Cargo.toml", "go.mod", "pom.xml",
		"build.gradle", "build.gradle.kts", "setup.py", "Gemfile", "composer.json"} {
		if regularFile(filepath.Join(dir, name)) {
			return "目录中有 " + name, false
		}
	}
	if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
		return "目录中有 .git", true
	}
	return "", false
}

// A filesystem location usable in Finder or Explorer is kept apart from descriptive
// messages, so an unknown owner can never turn into a clickable location.
type projectInfo struct {
	kind, path, hint string
	evidence         []string
}

func classifyProject(row listener) projectInfo {
	if row.forwarder {
		return projectInfo{kind: "forwarder", hint: "端口转发，后端未知", evidence: []string{"该进程可能负责端口转发，仅凭它无法确定后端项目。"}}
	}
	dir := row.cwd
	source := "进程工作目录  " + display(dir)
	if row.script != "" {
		dir = filepath.Dir(row.script)
		source = "已核实的启动文件  " + display(row.script)
	}
	home, _ := os.UserHomeDir()
	root := dir != "" && filepath.Dir(dir) == dir
	if dir != "" && !root && dir != home && !row.cwdOnly {
		// Respect home and volume roots. The nearest marker wins, including a
		// shared workspace marker which cannot identify a specific child app.
		for candidate, n := dir, 0; n < 8 && candidate != home && filepath.Dir(candidate) != candidate; n++ {
			marker, workspace := projectMarker(candidate)
			if marker != "" {
				kind, heading := "project", "可能的项目目录  "
				if workspace {
					kind, heading = "workspace", "可能的仓库目录（具体子项目未知）  "
				}
				path := display(candidate)
				lines := []string{heading + path, source, "依据  " + path + "：" + marker + "。"}
				if !workspace {
					lines = append(lines, "如果多个应用共用这个目录，具体子项目未知。")
				}
				return projectInfo{kind, candidate, path, lines}
			}
			candidate = filepath.Dir(candidate)
		}
	}
	switch {
	case row.script != "":
		path := display(dir)
		return projectInfo{"script", dir, path, []string{source, "启动文件所在目录  " + path, "项目根目录和具体子项目未知。"}}
	case row.appPath != "" && (dir == "" || root):
		path := display(row.appPath)
		return projectInfo{"application", row.appPath, path, []string{"Mac 应用  " + path, "依据  系统报告的进程程序位于这个应用包内。源码项目未知。"}}
	case row.exePath != "" && (dir == "" || root || dir == home):
		path := display(row.exePath)
		lines := []string{"程序文件  " + path, "依据  系统报告的可执行文件路径。项目目录未知。"}
		if dir != "" {
			lines = append(lines, source)
		}
		if row.denied {
			lines = append(lines, "系统拒绝访问部分进程信息。")
		}
		return projectInfo{"executable", row.exePath, path, lines}
	case row.denied && (dir == "" || root || dir == home):
		return projectInfo{kind: "denied", hint: "目录访问被拒", evidence: []string{"系统拒绝访问，无法核实该进程的项目目录。"}}
	case root, dir != "" && dir == home:
		where := "用户主目录"
		if root {
			where = "磁盘根目录"
		}
		return projectInfo{kind: "unknown", hint: "仅有" + where, evidence: []string{source, "只取得了" + where + "，项目未知。"}}
	}
	if dir != "" {
		return projectInfo{"directory", dir, display(dir), []string{source, "仅凭工作目录无法确定项目或具体子项目。"}}
	}
	return projectInfo{kind: "unknown", hint: "未取得目录", evidence: []string{"未取得可核实的项目目录，项目未知。"}}
}
