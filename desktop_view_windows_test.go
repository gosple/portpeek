//go:build windows && portpeek_gui

package main

import (
	"errors"
	"fmt"
	"os"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
	"unsafe"

	"github.com/lxn/win"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

func TestDesktopEnglishControls(t *testing.T) {
	previousLanguage := uiLanguage
	uiLanguage = "en"
	t.Cleanup(func() { uiLanguage = previousLanguage })
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	parent := win.CreateWindowEx(0, viewUTF16("STATIC"), nil, win.WS_OVERLAPPEDWINDOW,
		0, 0, 540, 380, 0, 0, win.GetModuleHandle(nil), nil)
	if parent == 0 {
		t.Fatal("could not create a native test window")
	}
	defer win.DestroyWindow(parent)
	v, err := newDesktopView(parent, fmt.Sprintf(`Software\PortPeek.Test.%d.%d`, os.Getpid(), time.Now().UnixNano()))
	if err != nil {
		t.Fatal(err)
	}
	defer v.destroy()
	v.setSnapshot([]snapshotRow{{ID: "1", ProjectKind: "script", ProjectLabel: `甲\shop`}}, nil, false)
	for control, want := range map[win.HWND]string{
		v.refresh: "Refresh", v.pathLabel: "Full path", v.copyPath: "Copy path",
		v.watchButton: "Follow directory…", v.status: "Listeners   Total: 1",
	} {
		if got := viewGetText(control); got != want {
			t.Errorf("control text = %q, want %q", got, want)
		}
	}
	if got := desktopSourceLabel(v.rows[0]); got != `甲\shop · Launch file directory` {
		t.Errorf("project label = %q", got)
	}
}

func TestDesktopWindowPortsAndProjects(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	parent := win.CreateWindowEx(0, viewUTF16("STATIC"), nil, win.WS_OVERLAPPEDWINDOW,
		0, 0, 900, 600, 0, 0, win.GetModuleHandle(nil), nil)
	if parent == 0 {
		t.Fatal("could not create a native test window")
	}
	defer win.DestroyWindow(parent)
	watchKey := fmt.Sprintf(`Software\PortPeek.Test.%d.%d`, os.Getpid(), time.Now().UnixNano())
	defer registry.DeleteKey(registry.CURRENT_USER, watchKey)
	v, err := newDesktopView(parent, watchKey)
	if err != nil {
		t.Fatal(err)
	}
	defer v.destroy()

	// Route the controls' synchronous notifications as the main window does.
	shell := desktopShell{view: v, hwnd: parent, results: make(chan desktopResult, 1)}
	var oldProc uintptr
	callback := windows.NewCallback(func(hwnd win.HWND, msg uint32, w, l uintptr) uintptr {
		switch msg {
		case win.WM_COMMAND:
			v.command(w, l)
		case win.WM_NOTIFY, win.WM_CONTEXTMENU, wmPortResult:
			return shell.windowProc(hwnd, msg, w, l)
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
	assertCell(0, 1, "3000")
	assertCell(0, 0, `甲\shop · 启动文件目录`)
	assertCell(1, 1, "3001")
	assertCell(1, 0, `乙\shop · 启动文件目录`)
	if os.Getenv("PORTPEEK_GUI_INTERACTIVE_TEST") == "1" {
		testDesktopRowWatchMenus(t, &shell)
	}
	v.watched = []string{`D:\项目`}
	v.rebuild(v.selected)
	assertCell(0, 0, `★ 乙\shop · 启动文件目录`)
	assertCell(1, 1, "3000")
	if !strings.Contains(viewGetText(v.status), "关注目录下共 1 条") {
		t.Fatal("watch summary does not match project rows")
	}
	viewSetText(v.search, `C:\项目\甲`)
	assertCount(1)
	assertCell(0, 0, `甲\shop · 启动文件目录`)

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
	assertCell(0, 3, "svc.exe / 9")
	assertCell(0, 0, "svc.exe / 9 · 只有盘符根目录")
	if viewGetText(v.path) != "" || win.IsWindowEnabled(v.copyPath) || !strings.Contains(viewGetText(v.detail), "根目录") {
		t.Fatal("missing project path must clear the previous path and explain the reason")
	}
	v.setSnapshot(nil, nil, false)
	assertCount(0)
	if viewGetText(v.detail) != "" || !strings.Contains(viewGetText(v.status), "没有可见") || !strings.Contains(viewGetText(v.status), "本次未发现能归到关注目录") {
		t.Fatal("successful empty snapshot retained stale project detail")
	}
}

func testDesktopRowWatchMenus(t *testing.T, shell *desktopShell) {
	t.Helper()
	v := shell.view
	thread := win.GetCurrentThreadId()
	original := v.rows
	target := original[1].ProjectPath
	parentDir := `D:\项目`
	pack := func(p win.POINT) uintptr { return uintptr(uint16(p.X)) | uintptr(uint16(p.Y))<<16 }
	rowPoint := func(index int) win.POINT {
		var bounds win.RECT
		if viewSendData(v.list, win.LVM_GETITEMRECT, uintptr(index), unsafe.Pointer(&bounds)) == 0 {
			t.Fatal("could not locate list row")
		}
		return win.POINT{X: bounds.Right - 30, Y: (bounds.Top + bounds.Bottom) / 2}
	}
	runMenu := func(mouse bool, wantAction string, parentWatch, refresh bool) {
		t.Helper()
		result := make(chan error, 1)
		go func() {
			var popup win.HWND
			var menu win.HMENU
			for deadline := time.Now().Add(4 * time.Second); time.Now().Before(deadline); {
				popup, menu = desktopTestPopup(thread)
				if menu != 0 {
					break
				}
				time.Sleep(10 * time.Millisecond)
			}
			hint := "上级目录已关注，也可单独关注此目录"
			if wantAction == "取消关注此目录" {
				hint = "上级目录已关注，取消后仍会置顶"
			}
			var err error
			switch {
			case menu == 0:
				err = errors.New("row menu did not open")
			case desktopTestMenuText(menu, 0) != target:
				err = fmt.Errorf("row menu targeted %q instead of %q", desktopTestMenuText(menu, 0), target)
			case (desktopTestMenuText(menu, 1) == hint) != parentWatch:
				err = errors.New("menu did not explain parent coverage")
			case desktopTestMenuText(menu, int(win.GetMenuItemCount(menu))-1) != wantAction:
				err = errors.New("unexpected directory action")
			}
			if menu != 0 {
				if err == nil {
					if refresh {
						shell.results <- desktopResult{rows: original[:1]}
						win.SendMessage(v.parent, wmPortResult, 0, 0)
					}
					win.PostMessage(popup, win.WM_KEYDOWN, win.VK_END, 1)
					win.PostMessage(popup, win.WM_KEYDOWN, win.VK_RETURN, 1)
				} else {
					win.PostMessage(popup, win.WM_KEYDOWN, win.VK_ESCAPE, 1)
				}
			}
			result <- err
		}()
		if mouse {
			coords := pack(rowPoint(1))
			win.PostMessage(v.list, win.WM_RBUTTONDOWN, win.MK_RBUTTON, coords)
			win.PostMessage(v.list, win.WM_RBUTTONUP, 0, coords)
		} else {
			win.PostMessage(v.list, win.WM_CONTEXTMENU, uintptr(v.list), ^uintptr(0))
		}
		for {
			select {
			case err := <-result:
				if err != nil {
					t.Fatal(err)
				}
				return
			default:
				var message win.MSG
				if win.PeekMessage(&message, 0, 0, 0, win.PM_REMOVE) {
					win.TranslateMessage(&message)
					win.DispatchMessage(&message)
				} else {
					time.Sleep(time.Millisecond)
				}
			}
		}
	}
	checkValues := func(want ...string) {
		t.Helper()
		got, err := readWatchedDirectories(v.watchKey)
		if err != nil || !slices.Equal(got, want) {
			t.Fatalf("saved directories %q, want %q (error %v)", got, want, err)
		}
	}

	point := rowPoint(1)
	point.Y += 80
	win.ClientToScreen(v.list, &point)
	if index, _ := v.rowAtContextPoint(point); index != -1 {
		t.Fatal("blank space targeted an existing row")
	}
	many := make([]snapshotRow, 80)
	for i := range many {
		many[i] = original[0]
		many[i].ID = fmt.Sprint(i)
	}
	v.setSnapshot(many, nil, false)
	v.selectIndex(70)
	point = rowPoint(70)
	win.ClientToScreen(v.list, &point)
	if index, _ := v.rowAtContextPoint(point); index != 70 {
		t.Fatalf("scrolled hit mapped to visible index %d", index)
	}
	v.setSnapshot(original, nil, false)

	// The first item is selected. Right-click the last column of the second.
	runMenu(true, "关注此目录", false, false)
	checkValues(target)
	v.setDirectoryWatched(parentDir, true)
	viewSetText(v.search, "3001")
	runMenu(false, "取消关注此目录", true, false)
	checkValues(parentDir)
	runMenu(false, "关注此目录", true, false)
	checkValues(parentDir, target)
	runMenu(false, "取消关注此目录", true, true)
	if len(v.rows) != 1 {
		t.Fatal("refresh did not replace the snapshot during the open menu")
	}
	v.setSnapshot(original, nil, false)
	checkValues(parentDir)
	v.setDirectoryWatched(parentDir, false)
	viewSetText(v.search, "")
	v.selectID(original[0].ID)
}
