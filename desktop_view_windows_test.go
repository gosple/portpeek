//go:build windows && portpeek_gui

package main

import (
	"errors"
	"runtime"
	"strings"
	"testing"
	"unsafe"

	"github.com/lxn/win"
	"golang.org/x/sys/windows"
)

func TestDesktopWindowPortsAndProjects(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	parent := win.CreateWindowEx(0, viewUTF16("STATIC"), nil, win.WS_OVERLAPPEDWINDOW,
		0, 0, 900, 600, 0, 0, win.GetModuleHandle(nil), nil)
	if parent == 0 {
		t.Fatal("could not create a native test window")
	}
	defer win.DestroyWindow(parent)
	v, err := newDesktopView(parent)
	if err != nil {
		t.Fatal(err)
	}
	defer v.destroy()

	// Route the controls' synchronous notifications as the main window does.
	var oldProc uintptr
	callback := windows.NewCallback(func(hwnd win.HWND, msg uint32, w, l uintptr) uintptr {
		switch msg {
		case win.WM_COMMAND:
			v.command(w, l)
		case win.WM_NOTIFY:
			v.notify(l)
		}
		return win.CallWindowProc(oldProc, hwnd, msg, w, l)
	})
	oldProc = win.SetWindowLongPtr(parent, win.GWLP_WNDPROC, callback)
	if oldProc == 0 {
		t.Fatal("could not receive native control notifications")
	}
	defer win.SetWindowLongPtr(parent, win.GWLP_WNDPROC, oldProc)
	win.ShowWindow(parent, win.SW_SHOWNA)

	assertCount := func(want uintptr) {
		t.Helper()
		const lvmGetItemCount = win.LVM_FIRST + 4
		if got := win.SendMessage(v.list, lvmGetItemCount, 0, 0); got != want {
			t.Fatalf("expected %d displayed sockets, got %d", want, got)
		}
	}
	assertCell := func(row, column int, want string) {
		t.Helper()
		var buf [512]uint16
		item := win.LVITEM{ISubItem: int32(column), PszText: &buf[0], CchTextMax: int32(len(buf))}
		viewSendData(v.list, win.LVM_GETITEMTEXT, uintptr(row), unsafe.Pointer(&item))
		if got := windows.UTF16ToString(buf[:]); got != want {
			t.Fatalf("cell %d/%d: got %q, want %q", row, column, got, want)
		}
	}
	pathA, pathB := `C:\项目\甲\shop`, `D:\项目\乙\shop`
	rows := []snapshotRow{
		{ID: "a", Port: 3000, Address: "127.0.0.1", Name: "node.exe", PID: 411, ProjectHint: pathA, Evidence: []string{"启动脚本  " + pathA + `\server.js`}},
		{ID: "b", Port: 3001, Address: "::1", Name: "node.exe", PID: 412, ProjectHint: pathB, Evidence: []string{"启动脚本  " + pathB + `\server.js`}},
	}
	v.setSnapshot(rows, nil, false)
	assertCount(2)
	assertCell(0, 0, "3000")
	assertCell(0, 3, pathA)
	assertCell(1, 0, "3001")
	assertCell(1, 3, pathB)
	viewSetText(v.search, "甲")
	assertCount(1)
	assertCell(0, 3, pathA)

	// Choosing an item in the tray must reveal it even if an old filter hides it.
	v.selectID("b")
	assertCount(2)
	if got := viewGetText(v.search); got != "" {
		t.Fatalf("selection left stale search %q", got)
	}
	assertDetail := func() {
		t.Helper()
		text := viewGetText(v.detail)
		for _, want := range []string{"[::1]:3001", "412", pathB + `\server.js`} {
			if !strings.Contains(text, want) {
				t.Fatalf("selected detail missing %q: %q", want, text)
			}
		}
	}
	assertDetail()
	v.setSnapshot(nil, nil, true)
	assertCount(2)
	if win.IsWindowEnabled(v.refresh) {
		t.Fatal("refresh is enabled during a pending snapshot")
	}
	v.setSnapshot(nil, errors.New("模拟读取失败"), false)
	assertCount(2)
	assertDetail()
	if !strings.Contains(viewGetText(v.status), "上次查询结果") || !strings.Contains(viewGetText(v.detail), "模拟读取失败") {
		t.Fatal("failed refresh was not distinguished from a current snapshot")
	}
	v.setSnapshot(nil, nil, false)
	assertCount(0)
	if viewGetText(v.detail) != "" || !strings.Contains(viewGetText(v.status), "没有可见") {
		t.Fatal("successful empty snapshot retained stale project detail")
	}
}
