package main

import (
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"slices"
)

type snapshotRow struct {
	ID              string   `json:"id"`
	Address         string   `json:"address"`
	Port            int      `json:"port"`
	PID             int      `json:"pid"`
	Name            string   `json:"name"`
	ProjectHint     string   `json:"projectHint"`
	ProjectKind     string   `json:"projectKind"`
	ProjectPath     string   `json:"projectPath"`
	ApplicationPath string   `json:"applicationPath,omitempty"`
	ExecutablePath  string   `json:"executablePath,omitempty"`
	RuntimeIcon     string   `json:"runtimeIcon,omitempty"`
	ProjectLabel    string   `json:"projectLabel"`
	Evidence        []string `json:"evidence"`
}

func writeSnapshot(w io.Writer, rows []listener) error {
	return json.NewEncoder(w).Encode(snapshotRows(rows))
}

func snapshotRows(rows []listener) []snapshotRow {
	result := make([]snapshotRow, 0, len(rows))
	seen := make(map[string]int)
	projects := make(map[listener]projectInfo)
	paths := make(map[string]struct{})
	for _, row := range rows {
		// Preserve identical endpoint/owner records while keeping selections
		// stable across refreshes that add or remove unrelated listeners.
		key := fmt.Sprintf("%d/%d/%s", row.port, row.pid, row.address)
		seen[key]++
		clue := listener{cwd: row.cwd, script: row.script, packageDir: row.packageDir, appPath: row.appPath, exePath: row.exePath, cwdOnly: row.cwdOnly, denied: row.denied, forwarder: row.forwarder}
		info, ok := projects[clue]
		if !ok {
			info = classifyProject(clue)
			projects[clue] = info
			if info.path != "" {
				paths[info.path] = struct{}{}
			}
		}
		app, evidence := row.appPath, info.evidence
		if row.parentExe != "" && info.kind == "executable" {
			app = row.parentExe
			evidence = append(slices.Clone(evidence), tr("Listening parent executable  ", "监听父进程的程序文件  ")+display(app))
		}
		if extra := launchEvidence(row); len(extra) > 0 {
			evidence = append(slices.Clone(evidence), extra...)
		}
		result = append(result, snapshotRow{
			ID: fmt.Sprintf("%s#%d", key, seen[key]), Address: display(row.address),
			Port: row.port, PID: row.pid, Name: display(row.name),
			ProjectKind: info.kind, ProjectPath: info.path, ProjectHint: info.hint, ProjectLabel: info.hint, Evidence: evidence,
			ApplicationPath: app, ExecutablePath: row.exePath, RuntimeIcon: listenerRuntimeIcon(row),
		})
	}
	labels := distinctPathLabels(paths)
	for i, row := range result {
		if row.ProjectPath != "" {
			result[i].ProjectLabel = display(labels[row.ProjectPath])
		}
	}
	return result
}

// Expand duplicate directory names one parent at a time, keeping the shortest
// suffix that distinguishes each path. Handle paths on different drive roots.
func distinctPathLabels(paths map[string]struct{}) map[string]string {
	labels := make(map[string]string, len(paths))
	parents := make(map[string]string, len(paths))
	for path := range paths {
		labels[path], parents[path] = filepath.Base(path), filepath.Dir(path)
	}
	for {
		counts := make(map[string]int, len(paths))
		for _, label := range labels {
			counts[label]++
		}
		changed := false
		for path, label := range labels {
			if counts[label] == 1 || label == path {
				continue
			}
			parent := parents[path]
			if next := filepath.Dir(parent); next != parent {
				labels[path] = filepath.Join(filepath.Base(parent), label)
				parents[path] = next
			} else {
				labels[path] = path
			}
			changed = true
		}
		if !changed {
			return labels
		}
	}
}
