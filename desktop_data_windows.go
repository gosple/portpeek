//go:build windows && portpeek_gui

package main

import "context"

func loadDesktopSnapshot(ctx context.Context) ([]snapshotRow, error) {
	rows, err := queryWindows(ctx, 0)
	if err != nil {
		return nil, err
	}
	sortListeners(rows)
	return snapshotRows(rows), nil
}
