//go:build windows && portpeek_gui

package main

import (
	"path/filepath"
	"strings"

	"github.com/lxn/win"
)

type listenerIconSource struct {
	runtime, executable string
}

func listenerIconForRow(row snapshotRow) listenerIconSource {
	// A verified bundled helper represents its parent application in the list.
	path := row.ApplicationPath
	if path == "" {
		if row.RuntimeIcon != "" {
			return listenerIconSource{runtime: row.RuntimeIcon}
		}
		path = row.ExecutablePath
		if path == "" && (row.ProjectKind == "executable" || row.ProjectKind == "application") {
			path = row.ProjectPath
		}
	}
	if filepath.IsAbs(path) && strings.EqualFold(filepath.Ext(path), ".exe") {
		return listenerIconSource{executable: filepath.Clean(path)}
	}
	return listenerIconSource{}
}

// Multiple listeners can share one project, watch or port. Only show a
// specific icon if all the represented listeners agree on its identity.
func (icon *listenerIconSource) include(row snapshotRow, first bool) {
	next := listenerIconForRow(row)
	if first {
		*icon = next
	} else if *icon != next {
		*icon = listenerIconSource{}
	}
}

func (cache *desktopAppIconCache) drawBadge(dc win.HDC, bounds win.RECT, source listenerIconSource, fallback string, colors desktopPalette, dp func(int32) int32) {
	size := min(bounds.Right-bounds.Left, bounds.Bottom-bounds.Top)
	var icon win.HICON
	switch {
	case source.runtime != "":
		icon = cache.runtimeIcon(source.runtime, size)
	case source.executable != "":
		icon = cache.icon(source.executable, size)
	}
	if icon != 0 && win.DrawIconEx(dc, bounds.Left, bounds.Top, icon, size, size, 0, 0, win.DI_NORMAL) {
		return
	}
	tint, fill := colors.Accent, colors.AccentSoft
	if fallback == "folder" {
		tint, fill = colors.Amber, colors.AmberSoft
	}
	drawSurface(dc, bounds, dp(7), fill, fill)
	inset := dp(6)
	bounds.Left += inset
	bounds.Top += inset
	bounds.Right -= inset
	bounds.Bottom -= inset
	iconGlyph(dc, bounds, fallback, tint)
}
