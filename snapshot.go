package main

import (
	"encoding/json"
	"fmt"
	"io"
)

type snapshotRow struct {
	ID          string   `json:"id"`
	Address     string   `json:"address"`
	Port        int      `json:"port"`
	PID         int      `json:"pid"`
	Name        string   `json:"name"`
	ProjectHint string   `json:"projectHint"`
	Evidence    []string `json:"evidence"`
}

func writeSnapshot(w io.Writer, rows []listener) error {
	return json.NewEncoder(w).Encode(snapshotRows(rows))
}

func snapshotRows(rows []listener) []snapshotRow {
	result := make([]snapshotRow, 0, len(rows))
	seen := make(map[string]int)
	evidence := make(map[listener][]string)
	for _, row := range rows {
		// Preserve identical endpoint/owner records while keeping selections
		// stable across refreshes that add or remove unrelated listeners.
		key := fmt.Sprintf("%d/%d/%s", row.port, row.pid, row.address)
		seen[key]++
		clue := listener{cwd: row.cwd, script: row.script, denied: row.denied, forwarder: row.forwarder}
		lines, ok := evidence[clue]
		if !ok {
			lines = projectLines(clue)
			evidence[clue] = lines
		}
		result = append(result, snapshotRow{
			ID: fmt.Sprintf("%s#%d", key, seen[key]), Address: display(row.address),
			Port: row.port, PID: row.pid, Name: display(row.name),
			ProjectHint: projectHint(row), Evidence: lines,
		})
	}
	return result
}
