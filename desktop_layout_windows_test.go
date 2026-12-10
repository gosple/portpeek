//go:build windows && portpeek_gui

package main

import (
	"runtime"
	"testing"

	"github.com/lxn/win"
	"golang.org/x/sys/windows"
)

func TestMainSplitUsesFreeSpaceForEvidence(t *testing.T) {
	const available = 610
	shortList, shortDetail := mainSplit(available, 2, 84)
	list, longDetail := mainSplit(available, 2, 1200)
	if list != shortList || shortDetail != 84 || longDetail < 400 || list+longDetail+8 != available {
		t.Fatalf("two watched folders did not release free space for details: short=%d/%d long=%d/%d", shortList, shortDetail, list, longDetail)
	}
	rows, details := mainSplit(available, 80, 110)
	if details != 110 || rows+details+8 != available {
		t.Fatalf("long list / small details: %d/%d", rows, details)
	}
	rows, details = mainSplit(206, 80, 1200)
	if rows < mainListRowHeight+8 || details < 84 || rows+details+8 != 206 {
		t.Fatalf("minimum-size window lost an active section: %d/%d", rows, details)
	}
}

func TestMainPageSwitchDropsStalePaintRows(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	parent := win.CreateWindowEx(0, viewUTF16("STATIC"), nil, win.WS_OVERLAPPEDWINDOW, 0, 0, 800, 600, 0, 0, win.GetModuleHandle(nil), nil)
	if parent == 0 {
		t.Fatal("create test window")
	}
	defer win.DestroyWindow(parent)
	v, err := newDesktopView(parent, `Software\PortPeek.Test.Repaint`)
	if err != nil {
		t.Fatal(err)
	}
	defer v.destroy()
	v.watched = []string{`C:\sample\one`, `D:\sample\two`}
	v.setSnapshot([]snapshotRow{{ID: "service", Name: "service.exe", PID: 44, Port: 8080}}, nil, false)
	if len(v.visible) != 2 || len(v.groups) != 0 {
		t.Fatal("expected to start on two monitored folders, before the first all-listeners visit")
	}
	// Comctl32 can synchronously repaint while changing a report column.
	// Check the bound indices at the same point without showing a window.
	columnUpdates, invalidRow := 0, false
	callback := windows.NewCallback(func(h win.HWND, msg uint32, w, l, id, ref uintptr) uintptr {
		if msg == win.LVM_SETCOLUMN {
			columnUpdates++
			count := len(v.items)
			if v.all {
				count = len(v.groups)
			}
			for _, i := range v.visible {
				if i < 0 || i >= count {
					invalidRow = true
				}
			}
		}
		res, _, _ := defaultControlProc.Call(uintptr(h), uintptr(msg), w, l)
		return res
	})
	if attached, _, _ := setControlSubclass.Call(uintptr(v.list), callback, 11, 0); attached == 0 {
		t.Fatal("could not observe synchronous list column changes")
	}
	defer removeControlSubclass.Call(uintptr(v.list), callback, 11)
	for _, page := range []bool{true, false, true} {
		v.switchPage(page, "")
	}
	if columnUpdates == 0 || invalidRow {
		t.Fatalf("invalid row addressable during page switch: %v (column changes: %d)", invalidRow, columnUpdates)
	}
}
