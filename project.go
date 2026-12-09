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

// Inspect just the reported directory. Walking up could attribute a child
// service to a different project or to the workspace that contains it.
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

func projectHint(row listener) string {
	switch {
	case row.forwarder:
		return "端口转发，后端未知"
	case row.script != "":
		return display(filepath.Dir(row.script))
	case row.cwd != "":
		return display(row.cwd)
	case row.denied:
		return "目录访问被拒"
	default:
		return "未取得目录"
	}
}

func projectLines(row listener) []string {
	var dir, evidence string
	switch {
	case row.forwarder:
		return []string{"该进程可能负责端口转发，仅凭它无法确定后端项目。"}
	case row.script != "":
		dir = filepath.Dir(row.script)
		evidence = "已核实的启动脚本  " + display(row.script)
	case row.cwd != "":
		dir = row.cwd
		evidence = "进程工作目录"
	case row.denied:
		return []string{"系统拒绝访问，无法核实该进程的项目目录。"}
	default:
		return []string{"未取得可核实的项目目录，项目未知。"}
	}
	path := display(dir)
	marker, workspace := projectMarker(dir)
	if marker != "" {
		why := "依据  " + evidence + "，" + marker + "。"
		if workspace {
			return []string{"可能的仓库目录  " + path + "（具体子项目未知）", why}
		}
		return []string{"可能的项目目录  " + path, why, "如果多个应用共用这个目录，具体子项目未知。"}
	}
	if row.script != "" {
		return []string{"启动脚本所在目录  " + path, "依据  " + evidence, "项目根目录和具体子项目未知。"}
	}
	return []string{evidence + "  " + path, "仅凭工作目录无法确定项目或具体子项目。"}
}
