//go:build windows && portpeek_gui

package main

import (
	"errors"
	"os"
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
		{ID: "a", Port: 3000, Address: "127.0.0.1", Name: "node.exe", PID: 411, ProjectPath: pathA, ProjectKind: "script", ProjectLabel: `甲\shop`, Evidence: []string{"启动脚本  " + pathA + `\server.js`}},
		{ID: "b", Port: 3001, Address: "::1", Name: "node.exe", PID: 412, ProjectPath: pathB, ProjectKind: "script", ProjectLabel: `乙\shop`, Evidence: []string{"启动脚本  " + pathB + `\server.js`}},
	}
	v.setSnapshot(rows, nil, false)
	assertCount(2)
	assertCell(0, 0, "3000")
	assertCell(0, 3, `甲\shop · 启动文件目录`)
	assertCell(1, 0, "3001")
	assertCell(1, 3, `乙\shop · 启动文件目录`)
	viewSetText(v.search, `C:\项目\甲`)
	assertCount(1)
	assertCell(0, 3, `甲\shop · 启动文件目录`)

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
	if viewGetText(v.path) != pathB || !win.IsWindowEnabled(v.copyPath) {
		t.Fatal("selected record must have its own full path and enabled copy button")
	}
	// Exercise the real clipboard only on the explicitly enabled test desktop.
	if os.Getenv("PORTPEEK_GUI_INTERACTIVE_TEST") == "1" {
		win.SendMessage(v.copyPath, win.BM_CLICK, 0, 0)
		viewSetText(v.search, "")
		win.SendMessage(v.search, win.WM_PASTE, 0, 0)
		if got := viewGetText(v.search); got != pathB {
			t.Fatalf("copied path %q, want %q", got, pathB)
		}
		viewSetText(v.search, "")
		v.selectID("b")
	}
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
	v.setSnapshot([]snapshotRow{{ID: "x", Name: "svc.exe", PID: 9, ProjectKind: "unknown", ProjectLabel: "只有盘符根目录", Evidence: []string{"根目录不足以归属到项目"}}}, nil, false)
	assertCell(0, 2, "svc.exe / 9")
	assertCell(0, 3, "只有盘符根目录")
	if viewGetText(v.path) != "" || win.IsWindowEnabled(v.copyPath) || !strings.Contains(viewGetText(v.detail), "根目录") {
		t.Fatal("missing project path must clear the previous path and explain the reason")
	}
	v.setSnapshot(nil, nil, false)
	assertCount(0)
	if viewGetText(v.detail) != "" || !strings.Contains(viewGetText(v.status), "没有可见") {
		t.Fatal("successful empty snapshot retained stale project detail")
	}
}
