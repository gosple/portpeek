//go:build windows && portpeek_gui

package main

import (
	"runtime"
	"strings"
	"testing"

	"github.com/lxn/win"
)

func TestDesktopDirectoryGroupsFrontendAndBackend(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	parent := win.CreateWindowEx(0, viewUTF16("STATIC"), nil, win.WS_OVERLAPPEDWINDOW,
		0, 0, 800, 600, 0, 0, win.GetModuleHandle(nil), nil)
	if parent == 0 {
		t.Fatal("could not create native test window")
	}
	defer win.DestroyWindow(parent)
	v, err := newDesktopView(parent, `Software\PortPeek.Test.DirectoryServices`)
	if err != nil {
		t.Fatal(err)
	}
	defer v.destroy()

	const folder = `D:\work\demo`
	front := snapshotRow{ID: "node/21", Port: 8899, Address: "127.0.0.1", PID: 21, Name: "node.exe", ProjectPath: folder, ProjectKind: "workspace"}
	back := snapshotRow{ID: "java/32", Port: 19989, Address: "127.0.0.1", PID: 32, Name: "java.exe", ProjectPath: folder, ProjectKind: "workspace"}
	unattributed := snapshotRow{ID: "java/43", Port: 29989, Address: "127.0.0.1", PID: 43, Name: "java.exe", ProjectKind: "executable", ProjectPath: `C:\JDK\bin\java.exe`}
	v.setSnapshot([]snapshotRow{unattributed, front, back}, nil, false)
	v.command(viewAllID, uintptr(v.allTab))
	v.command(uintptr(viewCategoryID+int(listenerDirectories)), uintptr(v.categoryTabs[listenerDirectories]))

	assertDirectory := func(wantRows int, javaPID string) {
		t.Helper()
		const lvmGetItemCount = win.LVM_FIRST + 4
		if got := int(win.SendMessage(v.list, lvmGetItemCount, 0, 0)); got != wantRows {
			t.Fatalf("directory list has %d rows, want %d", got, wantRows)
		}
		selected := int32(win.SendMessage(v.list, win.LVM_GETNEXTITEM, ^uintptr(0), win.LVNI_SELECTED))
		if selected < 0 || viewGetText(v.path) != folder {
			t.Fatalf("selected row %d has path %q, want %q", selected, viewGetText(v.path), folder)
		}
		for _, port := range []string{"8899", "19989"} {
			if !strings.Contains(desktopPanelCell(v.list, int(selected), 1), port) {
				t.Fatalf("directory row does not list port %s", port)
			}
		}
		// Check each endpoint and its own owner together, exactly once.
		lines := strings.Split(viewGetText(v.detail), "\r\n")
		want := map[string]bool{
			"127.0.0.1:8899 · node.exe · PID 21":          true,
			"127.0.0.1:19989 · java.exe · PID " + javaPID: true,
		}
		for _, line := range lines {
			key := strings.Join(strings.Fields(line), " ")
			if !want[key] {
				t.Fatalf("unexpected or duplicate endpoint %q in %q", line, lines)
			}
			delete(want, key)
		}
		if len(want) != 0 {
			t.Fatalf("missing endpoints %v in %q", want, lines)
		}
	}
	setSearch := func(term string) {
		viewSetText(v.search, term)
		// The STATIC test parent does not forward the edit control's notification.
		v.command(viewSearchID|uintptr(win.EN_CHANGE)<<16, uintptr(v.search))
	}
	assertDirectory(1, "32")
	id := v.selected
	setSearch("19989")
	assertDirectory(1, "32")
	if v.selected != id || !strings.HasPrefix(viewGetText(v.detail), "127.0.0.1:19989") {
		t.Fatal("search did not retain the directory and prioritize the matching listener")
	}
	setSearch("")

	// A newly listed directory precedes the selected one. Restarting Java
	// replaces its PID and reorders the records, but preserves the selection.
	other := snapshotRow{ID: "node/55", Port: 3000, PID: 55, Name: "node.exe", ProjectKind: "workspace", ProjectPath: `D:\work\other`}
	back.PID, back.ID = 64, "java/64"
	v.setSnapshot([]snapshotRow{other, back, front, unattributed}, nil, false)
	assertDirectory(2, "64")
	if v.selected != id {
		t.Fatalf("refresh changed the selected directory from %q to %q", id, v.selected)
	}

	// The child appeared first in the snapshot. Keep the family together in
	// the native list without counting the child's listener in the parent.
	child := snapshotRow{ID: "ui", Port: 3001, PID: 56, Name: "node.exe", ProjectKind: "project", ProjectPath: folder + `\ui`}
	v.setSnapshot([]snapshotRow{child, other, back, front, unattributed}, nil, false)
	assertDirectory(3, "64")
	for i, title := range []string{"demo", "ui", "other"} {
		if got := desktopPanelCell(v.list, i, 0); got != title {
			t.Fatalf("directory row %d: got %q, want %q", i, got, title)
		}
	}
}
