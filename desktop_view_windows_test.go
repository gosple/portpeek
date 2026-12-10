//go:build windows && portpeek_gui

package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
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

func TestWindowsJavaJarMatchesWatchedProjectTree(t *testing.T) {
	project, jar := javaProjectFixture(t)
	exe := filepath.Join(t.TempDir(), "java.exe")
	if err := os.WriteFile(exe, nil, 0644); err != nil {
		t.Fatal(err)
	}
	parent := filepath.Dir(project)
	for _, tc := range []struct {
		name   string
		args   []string
		status string
	}{
		{"project entry jar", []string{"-jar", jar}, "listening"},
		{"jar passed to another application", []string{"example.Main", "-jar", jar}, "unmatched"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			view := desktopView{rows: []snapshotRow{javaListenerSnapshot(t, exe, tc.args...)}, watched: []string{parent}, lastRead: time.Now()}
			items := view.monitorItems()
			if len(items) != 1 || items[0].StatusKind != tc.status {
				t.Fatalf("folder watch for %q: got %+v, want %s", parent, items, tc.status)
			}
			if tc.status == "listening" && (!strings.Contains(items[0].Endpoints, "java.exe") || !strings.Contains(items[0].Endpoints, "8080")) {
				t.Fatalf("missing Java listener in folder watch: %q", items[0].Endpoints)
			}
		})
	}
}

func TestFolderWatchIncludesRelativeJarAndFrontend(t *testing.T) {
	root := t.TempDir()
	for _, dir := range []string{".git", ".local/run"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0755); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(root)
	for _, file := range []string{".local/run/server.jar", "serve-dist.cjs", "java.exe"} {
		if err := os.WriteFile(file, nil, 0644); err != nil {
			t.Fatal(err)
		}
	}
	backend := javaListenerForOwner(t, filepath.Join(root, "java.exe"), os.Getpid(), currentOwnerTicks(t), "-jar", `.local\run\server.jar`)
	front := snapshotRows([]listener{{port: 8899, name: "node.exe", pid: 42, script: filepath.Join(root, "serve-dist.cjs")}})[0]
	v := desktopView{watched: []string{root}, rows: []snapshotRow{front, backend}, lastRead: time.Now()}
	items := v.monitorItems()
	if len(items) != 1 || items[0].StatusKind != "listening" || !strings.Contains(items[0].Summary, "TCP 8080, 8899") ||
		!strings.Contains(items[0].Endpoints, "java.exe") || !strings.Contains(items[0].Endpoints, "node.exe") {
		t.Fatalf("folder watch lost one of the services: %+v", items)
	}
}

func TestMonitorPortsFoldersAndOwnerChanges(t *testing.T) {
	previous := uiLanguage
	uiLanguage = "en"
	t.Cleanup(func() { uiLanguage = previous })
	key := fmt.Sprintf(`Software\PortPeek.Test.%d.%d`, os.Getpid(), time.Now().UnixNano())
	defer registry.DeleteKey(registry.CURRENT_USER, key)
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	parent := win.CreateWindowEx(0, viewUTF16("STATIC"), nil, win.WS_OVERLAPPEDWINDOW, 0, 0, 800, 600, 0, 0, win.GetModuleHandle(nil), nil)
	if parent == 0 {
		t.Fatal("could not create native window")
	}
	defer win.DestroyWindow(parent)
	const folder = `C:\work\pinned`
	if err := saveWatchedDirectories(key, []string{folder}); err != nil {
		t.Fatal(err)
	}
	v, err := newDesktopView(parent, key)
	if err != nil {
		t.Fatal(err)
	}
	defer v.destroy()
	if v.all || len(v.items) != 1 || v.items[0].State != "Unknown" {
		t.Fatalf("expected an existing folder on the default monitor page: %+v", v.items)
	}
	viewSetText(v.portInput, "3000")
	v.command(viewAddPortID, uintptr(v.addPort))
	if v.selected != portMonitorID(3000) || len(v.items) != 2 {
		t.Fatalf("add port did not select the persistent row: %s %+v", v.selected, v.items)
	}
	v.lastRead = time.Now()
	v.setSnapshot(nil, nil, false)
	if v.items[0].State != "No listener" || v.items[1].State != "No match" {
		t.Fatalf("idle rows: %+v", v.items)
	}
	r := snapshotRow{ID: "a", Port: 3000, Address: "127.0.0.1", Name: "node.exe", PID: 42, ProjectKind: "script", ProjectPath: folder}
	v.setSnapshot([]snapshotRow{r}, nil, false)
	if v.items[0].State != "Listening" || v.items[1].State != "Listening" {
		t.Fatalf("listening rows: %+v", v.items)
	}
	second := r
	second.Address = "::1"
	v.setSnapshot([]snapshotRow{second, r}, nil, false)
	if v.items[0].State != "Listening" {
		t.Fatal("an additional binding of the same process changed its owner")
	}
	r.PID = 63
	v.setSnapshot([]snapshotRow{r}, nil, false)
	if v.items[0].State != "Listening" || v.items[0].StatusKind != "changed" || !strings.Contains(v.items[0].Detail, "42 → node.exe / 63") {
		t.Fatalf("owner change missing: %+v", v.items[0])
	}
	r.Name = ""
	v.setSnapshot([]snapshotRow{r}, nil, false)
	r.Name = "node.exe"
	v.setSnapshot([]snapshotRow{r}, nil, false)
	if v.items[0].StatusKind != "listening" || !strings.Contains(v.items[0].Detail, "42 → node.exe / 63") {
		t.Fatal("restoring a process name overwrote the actual PID change")
	}
	second.ProjectPath = `D:\work\other`
	v.setSnapshot([]snapshotRow{r, second}, nil, false)
	if v.items[0].Path != "" || !strings.Contains(v.items[0].Summary, "42") || !strings.Contains(v.items[0].Summary, "63") {
		t.Fatalf("shared port did not identify both owners: %+v", v.items[0])
	}
	v.setSnapshot(nil, errors.New("access denied"), false)
	if v.items[0].State != "Unknown" || !strings.Contains(v.items[0].Summary, "63") || !strings.Contains(viewGetText(v.detail), "access denied") {
		t.Fatalf("failed sample did not retain its evidence: %+v", v.items)
	}
	v.setSnapshot(nil, nil, false)
	v.switchPage(true, "")
	v.selectMonitor(portMonitorID(3000))
	if v.all || v.selected != portMonitorID(3000) {
		t.Fatal("tray selection did not open idle followed port")
	}
	if ports, err := readWatchedPorts(key); err != nil || !slices.Equal(ports, []int{3000}) {
		t.Fatalf("could not reload port: %v %v", ports, err)
	}
	v.removeSelectedMonitor()
	if len(v.items) != 1 || v.items[0].Path != folder {
		t.Fatal("unfollowing a port removed a saved folder")
	}
	v.removeSelectedMonitor()
	if len(v.items) != 0 || v.selected != "" || win.IsWindowEnabled(v.removeWatch) {
		t.Fatal("empty watchlist retained a selection")
	}
	for _, bad := range []string{"0", "-1", "65536", "3.2", "4e3", ""} {
		if _, ok := parseMonitorPort(bad); ok {
			t.Errorf("accepted invalid port %q", bad)
		}
	}
}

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
	v.switchPage(true, "")
	v.setSnapshot([]snapshotRow{{ID: "1", ProjectKind: "script", ProjectPath: `C:\work\甲\shop`, ProjectLabel: `甲\shop`}}, nil, false)
	for control, want := range map[win.HWND]string{
		v.refresh: "Refresh", v.pathLabel: "Full path", v.copyPath: "Copy path",
		v.watchButton: "Follow directory…", v.status: "TCP listeners 1",
	} {
		if got := viewGetText(control); got != want {
			t.Errorf("control text = %q, want %q", got, want)
		}
	}
	if got := v.groups[0].Title; got != `甲\shop` {
		t.Errorf("project label = %q", got)
	}
}

func TestMainViewFitsMinimumWindow(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	hwnd := win.CreateWindowEx(0, viewUTF16("STATIC"), nil, win.WS_OVERLAPPEDWINDOW, 0, 0, 540, 380, 0, 0, win.GetModuleHandle(nil), nil)
	if hwnd == 0 {
		t.Fatal("could not create test window")
	}
	defer win.DestroyWindow(hwnd)
	v, err := newDesktopView(hwnd, fmt.Sprintf(`Software\PortPeek.Test.%d.%d`, os.Getpid(), time.Now().UnixNano()))
	if err != nil {
		t.Fatal(err)
	}
	defer v.destroy()
	win.MoveWindow(hwnd, 0, 0, v.dp(540), v.dp(380), false)
	v.resize()
	assertCards := func() {
		t.Helper()
		var client win.RECT
		win.GetClientRect(hwnd, &client)
		nav, field, list, detail := v.canvas.navigation, v.canvas.field, v.canvas.listCard, v.canvas.details
		if nav.Right > client.Right || nav.Bottom >= field.Top || field.Bottom >= list.Top || list.Bottom > client.Bottom || list.Right > client.Right {
			t.Fatalf("navigation and list overlap or overflow: client=%+v navigation=%+v input=%+v list=%+v", client, nav, field, list)
		}
		if detail.Bottom > 0 && (list.Bottom >= detail.Top || detail.Bottom > client.Bottom) {
			t.Fatalf("details do not fit below the list: list=%+v details=%+v client=%+v", list, detail, client)
		}
	}
	assertCards()
	if viewGetText(v.emptyTitle) == "" || viewGetText(v.empty) == "" || v.canvas.details.Bottom != 0 {
		t.Fatal("missing empty watchlist guidance")
	}
	v.ports = []int{3000, 8080}
	v.lastRead = time.Now()
	v.setSnapshot([]snapshotRow{{ID: "a", Port: 3000, Name: "test", PID: 42}}, nil, false)
	assertCards()
	v.switchPage(true, "a")
	assertCards()
	if v.canvas.details.Bottom == 0 {
		t.Fatal("no details on the full list")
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
	v.switchPage(true, "")

	// Route the controls' synchronous notifications as the main window does.
	shell := desktopShell{view: v, hwnd: parent, results: make(chan desktopResult, 1)}
	var chooseRowAction func(win.HMENU) uintptr
	var oldProc uintptr
	callback := windows.NewCallback(func(hwnd win.HWND, msg uint32, w, l uintptr) uintptr {
		switch msg {
		case win.WM_COMMAND:
			v.command(w, l)
		case win.WM_MENUCHAR:
			if uint16(w) == rowMenuTestKey && chooseRowAction != nil {
				return chooseRowAction(win.HMENU(l))
			}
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
	assertCell(0, 0, `甲\shop`)
	assertCell(1, 1, "3001")
	assertCell(1, 0, `乙\shop`)
	if os.Getenv("PORTPEEK_GUI_INTERACTIVE_TEST") == "1" {
		testDesktopRowWatchMenus(t, &shell, &chooseRowAction)
	}
	v.watched = []string{`D:\项目`}
	v.rebuild(v.selected)
	assertCell(0, 0, `★ 乙\shop`)
	assertCell(1, 1, "3000")
	if !strings.Contains(viewGetText(v.status), "关注目录内 1 条") {
		t.Fatal("watch summary does not match project rows")
	}
	viewSetText(v.search, `C:\项目\甲`)
	assertCount(1)
	assertCell(0, 0, `甲\shop`)

	// Choosing an item in the tray must reveal it even if an old filter hides it.
	v.selectID("b")
	assertCount(2)
	if got := viewGetText(v.search); got != "" {
		t.Fatalf("selection left stale search %q", got)
	}
	assertDetail := func() {
		t.Helper()
		v.setEvidenceOpen(true)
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
	if os.Getenv("PORTPEEK_GUI_INTERACTIVE_TEST") == "1" && copyToEmptyTestClipboard(t, v) {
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
	assertCell(0, 0, "svc.exe")
	v.setEvidenceOpen(true)
	if viewGetText(v.path) != "" || win.IsWindowEnabled(v.copyPath) || !strings.Contains(viewGetText(v.detail), "根目录") {
		t.Fatal("missing project path must clear the previous path and explain the reason")
	}
	v.setSnapshot(nil, nil, false)
	assertCount(0)
	if viewGetText(v.detail) != "" || !strings.Contains(viewGetText(v.status), "没有可见") || v.watchedCount != 0 {
		t.Fatal("successful empty snapshot retained stale project detail")
	}

	const app = `C:\Apps\Editor\editor.exe`
	const helper = `C:\Apps\Editor\resources\bin\helper.exe`
	v.setSnapshot([]snapshotRow{
		{ID: "editor", Port: 7000, Address: "::", PID: 20, Name: "editor.exe", ProjectKind: "executable", ProjectPath: app},
		{ID: "helper", Port: 7001, Address: "::1", PID: 25, Name: "helper.exe", ProjectKind: "executable", ProjectPath: helper, ApplicationPath: app},
	}, nil, false)
	viewSetText(v.search, "helper.exe")
	assertCount(1)
	assertCell(0, 0, "editor.exe")
	v.setEvidenceOpen(true)
	detail := viewGetText(v.detail)
	if viewGetText(v.path) != app || !win.IsWindowEnabled(v.copyPath) || !strings.HasPrefix(detail, "[::1]:7001") ||
		!strings.Contains(detail, "[::]:7000") || !strings.Contains(detail, helper) {
		t.Fatalf("matched helper did not keep its binding, application path and evidence: %q", detail)
	}
}

// Leave the user's clipboard alone. If another program replaces the fixture's
// text during the test, its newer clipboard sequence belongs to that program.
func copyToEmptyTestClipboard(t *testing.T, v *desktopView) bool {
	t.Helper()
	if !win.OpenClipboard(v.parent) {
		t.Log("clipboard in use; skipping copy assertion")
		return false
	}
	count, _, _ := desktopUser32.NewProc("CountClipboardFormats").Call()
	seq := desktopUser32.NewProc("GetClipboardSequenceNumber")
	before, _, _ := seq.Call()
	win.CloseClipboard()
	if count != 0 {
		t.Log("clipboard contains existing data; skipping copy assertion")
		return false
	}
	win.SendMessage(v.copyPath, win.BM_CLICK, 0, 0)
	after, _, _ := seq.Call()
	if after == before {
		t.Fatal("copy did not update the empty clipboard")
	}
	t.Cleanup(func() {
		if win.OpenClipboard(0) {
			defer win.CloseClipboard()
			current, _, _ := seq.Call()
			if current == after {
				win.EmptyClipboard()
			}
		}
	})
	return true
}

const rowMenuTestKey = 'z'

func testDesktopRowWatchMenus(t *testing.T, shell *desktopShell, chooseRowAction *func(win.HMENU) uintptr) {
	t.Helper()
	v := shell.view
	original := v.rows
	target := original[1].ProjectPath
	parentDir := `D:\项目`

	rowPoint := func(index int) win.POINT {
		var bounds win.RECT
		if viewSendData(v.list, win.LVM_GETITEMRECT, uintptr(index), unsafe.Pointer(&bounds)) == 0 {
			t.Fatal("could not locate list row")
		}
		return win.POINT{X: bounds.Right - 30, Y: (bounds.Top + bounds.Bottom) / 2}
	}
	runMenu := func(mouse bool, wantAction string, parentWatch, refresh bool) {
		t.Helper()
		// Queue an unmatched character for TrackPopupMenuEx's nested loop. The
		// menu owner gets WM_MENUCHAR with the actual active menu, and Windows
		// executes the selected position before the initiating message returns.
		var menuErr error
		selected := false
		*chooseRowAction = func(menu win.HMENU) uintptr {
			const mncClose, mncExecute = 1, 2
			last := int(win.GetMenuItemCount(menu)) - 1
			hint := "上级目录已关注，也可单独关注此目录"
			if wantAction == "取消关注此目录" {
				hint = "上级目录已关注，取消后仍会置顶"
			}
			switch {
			case last < 1:
				menuErr = errors.New("missing row menu actions")
			case desktopTestMenuText(menu, 0) != target:
				menuErr = fmt.Errorf("row menu targeted %q instead of %q", desktopTestMenuText(menu, 0), target)
			case (desktopTestMenuText(menu, 1) == hint) != parentWatch:
				menuErr = errors.New("menu did not explain parent coverage")
			case desktopTestMenuText(menu, last) != wantAction:
				menuErr = fmt.Errorf("expected directory action %q, got %q", wantAction, desktopTestMenuText(menu, last))
			}
			if menuErr != nil {
				return mncClose << 16
			}
			if refresh {
				shell.results <- desktopResult{rows: original[:1]}
				win.SendMessage(v.parent, wmPortResult, 0, 0)
			}
			selected = true
			return mncExecute<<16 | uintptr(last)
		}
		defer func() { *chooseRowAction = nil }()
		// Bound the nested loop if Windows does not route the queued character.
		parent := v.parent
		timeout := time.AfterFunc(4*time.Second, func() {
			win.PostMessage(parent, win.WM_CANCELMODE, 0, 0)
		})
		defer timeout.Stop()
		if mouse {
			pt := rowPoint(1)
			coords := uintptr(uint16(pt.X)) | uintptr(uint16(pt.Y))<<16
			win.PostMessage(v.list, win.WM_RBUTTONDOWN, win.MK_RBUTTON, coords)
			win.PostMessage(v.list, win.WM_RBUTTONUP, 0, coords)
		} else {
			win.PostMessage(v.list, win.WM_CONTEXTMENU, uintptr(v.list), ^uintptr(0))
		}
		win.PostMessage(parent, win.WM_CHAR, rowMenuTestKey, 1)
		var msg win.MSG
		for !selected && menuErr == nil && win.PeekMessage(&msg, 0, 0, 0, win.PM_REMOVE) {
			win.TranslateMessage(&msg)
			win.DispatchMessage(&msg)
		}
		if menuErr != nil {
			t.Fatal(menuErr)
		}
		if !selected {
			t.Fatalf("row menu did not execute %q (mouse=%t, refresh=%t)", wantAction, mouse, refresh)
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
		// Each folder contributes one row to the scrolling fixture.
		many[i].ProjectPath = filepath.Join(original[0].ProjectPath, fmt.Sprint(i))
		many[i].PID = 1000 + i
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
