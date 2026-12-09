//go:build windows && portpeek_gui

package main

import (
	"context"
	"fmt"
	"os"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
	"unsafe"

	"github.com/lxn/win"
	"golang.org/x/sys/windows"
)

func TestTrayPreview(t *testing.T) {
	rows := make([]snapshotRow, 12)
	for i := range rows {
		rows[i] = snapshotRow{ID: strconv.Itoa(i), ProjectHint: "未取得目录"}
	}
	rows[1].ProjectKind = "application"
	rows[2].ProjectKind = "script"
	rows[11].ProjectKind = "workspace"
	got := trayPreview(rows, nil)
	want := []string{"2", "11", "1", "0", "3", "4", "5", "6", "7", "8"}
	if len(got) != len(want) {
		t.Fatalf("preview length = %d", len(got))
	}
	for i := range got {
		if got[i].ID != want[i] {
			t.Errorf("menu row %d maps to %s, want %s", i, got[i].ID, want[i])
		}
	}
	if short := trayPreview(rows[:5], nil); short[0].ID != "2" || short[2].ID != "0" {
		t.Error("a short preview must still show projects first")
	}
	for i, row := range rows {
		if row.ID != strconv.Itoa(i) {
			t.Fatal("tray changed the original snapshot order")
		}
	}
	long := `C:\` + strings.Repeat(`很长的上级目录\`, 15) + `甲\shop`
	if hint := trayHint(long); !strings.HasPrefix(hint, `C:\`) || !strings.HasSuffix(hint, `甲\shop`) || len([]rune(hint)) > 72 {
		t.Errorf("long project hint = %q", hint)
	}
	unknown := snapshotRow{Name: "svc.exe", PID: 4, ProjectKind: "denied", ProjectLabel: "目录访问被拒"}
	if text := desktopSourceLabel(unknown); !strings.Contains(text, "svc.exe / 4") || !strings.Contains(text, "访问被拒") {
		t.Errorf("unknown project should identify its process and reason: %q", text)
	}
}

func TestRowWatchTargetRequiresSpecificDirectory(t *testing.T) {
	path := `C:\work\shop`
	for _, kind := range []string{"project", "workspace", "script", "directory"} {
		for _, badPath := range []string{"", "shop", `C:\`, `\\host\share`} {
			if got := rowWatchTarget(snapshotRow{ProjectKind: kind, ProjectPath: badPath}); got != "" {
				t.Errorf("row menu offered %q for %s %q", got, kind, badPath)
			}
		}
		if got := rowWatchTarget(snapshotRow{ProjectKind: kind, ProjectPath: path}); got != path {
			t.Errorf("row menu missed %s %q", kind, path)
		}
	}
	for _, kind := range []string{"executable", "application", "forwarder", "unknown", "denied", ""} {
		if got := rowWatchTarget(snapshotRow{ProjectKind: kind, ProjectPath: path, ProjectHint: path}); got != "" {
			t.Errorf("row menu offered %q for %s", got, kind)
		}
	}
}

func TestWatchedDirectoriesPreferProjectEvidence(t *testing.T) {
	watched := []string{`C:\Work\shop`}
	for _, tc := range []struct {
		path, kind string
		want       bool
	}{
		{`c:\work\SHOP`, "project", true},
		{`C:\work\SHOP\app`, "script", true},
		{`C:\work\shopper`, "directory", false},
		{`C:\work\shop\..\other`, "workspace", false},
		{`D:\work\shop`, "project", false},
		{`C:\work\shop\proxy.exe`, "forwarder", false},
		{`C:\work\shop\server.exe`, "executable", false},
		{`C:\work\shop`, "unknown", false},
	} {
		row := snapshotRow{ProjectKind: tc.kind, ProjectPath: tc.path}
		if got := watchedDirectory(row, watched); got != tc.want {
			t.Errorf("%s %s matched %v, want %v", tc.path, tc.kind, got, tc.want)
		}
	}
	rows := make([]snapshotRow, maxTrayRows+1)
	rows[maxTrayRows] = snapshotRow{ID: "watched", ProjectKind: "script", ProjectPath: watched[0]}
	if got := trayPreview(rows, watched); got[0].ID != "watched" || len(got) != maxTrayRows {
		t.Fatalf("watched listener was missing from the head of the tray: %+v", got)
	}
}

// Only the test executable can start this isolated real window with known
// records. A UI driver may target the supplied class without touching a user's
// running PortPeek instance. Release builds always use the system collector.
func TestDesktopFixtureProcess(t *testing.T) {
	className := os.Getenv("PORTPEEK_GUI_TEST_CLASS")
	if !strings.HasPrefix(className, "PortPeek.Test.") {
		t.Skip("requires an isolated test window class")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := runDesktopInstance(className, desktopFixtureRows); err != nil {
		t.Fatal(err)
	}
}

func desktopFixtureRows(context.Context) ([]snapshotRow, error) {
	return []snapshotRow{
		{ID: "a", Address: "127.0.0.1", Port: 3000, PID: 500, Name: "node.exe", ProjectPath: `C:\work\甲\shop`, ProjectKind: "script", ProjectLabel: `甲\shop`, Evidence: []string{`启动脚本 C:\work\甲\shop\server.js`}},
		{ID: "b", Address: "::1", Port: 3001, PID: 501, Name: "node.exe", ProjectPath: `D:\work\乙\shop`, ProjectKind: "script", ProjectLabel: `乙\shop`, Evidence: []string{`启动脚本 D:\work\乙\shop\server.js`}},
	}, nil
}

// Run on an interactive desktop, optionally under Wine. All input below
// targets our own isolated window or its menu; never move the machine's mouse.
func TestDesktopWindowAndTray(t *testing.T) {
	if os.Getenv("PORTPEEK_GUI_INTERACTIVE_TEST") != "1" {
		t.Skip("requires a Windows desktop and notification area")
	}
	previousLanguage := uiLanguage
	defer func() { uiLanguage = previousLanguage }()
	for _, lang := range []string{"en", "zh-CN"} {
		t.Run(lang, func(t *testing.T) {
			uiLanguage = lang
			testDesktopWindowAndTray(t)
		})
	}
}

func testDesktopWindowAndTray(t *testing.T) {
	className := fmt.Sprintf("PortPeek.Test.%d.%d", os.Getpid(), time.Now().UnixNano())
	finished := make(chan struct{})
	nextRead := make(chan chan struct{}, 1)
	load := func(ctx context.Context) ([]snapshotRow, error) {
		select {
		case release := <-nextRead:
			select {
			case <-release:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		default:
		}
		return desktopFixtureRows(ctx)
	}
	var loopErr error
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		loopErr = runDesktopInstance(className, load)
		close(finished)
	}()
	var hwnd win.HWND
	var threadID uint32
	t.Cleanup(func() {
		select {
		case <-finished:
		default:
			if threadID != 0 {
				win.PostMessage(hwnd, win.WM_CANCELMODE, 0, 0)
				desktopUser32.NewProc("PostThreadMessageW").Call(uintptr(threadID), win.WM_QUIT, 0, 0)
			}
			select {
			case <-finished:
			case <-time.After(3 * time.Second):
				t.Error("desktop message loop did not exit")
				return
			}
		}
		if loopErr != nil {
			t.Error(loopErr)
		}
	})
	wait := func(step string, f func() bool) {
		t.Helper()
		for deadline := time.Now().Add(8 * time.Second); time.Now().Before(deadline); {
			if f() {
				t.Log(step)
				return
			}
			time.Sleep(30 * time.Millisecond)
		}
		t.Fatal("timed out: " + step)
	}
	wait("shown window contains both records", func() bool {
		hwnd = win.FindWindow(desktopText(className), nil)
		if hwnd == 0 {
			return false
		}
		threadID = win.GetWindowThreadProcessId(hwnd, nil)
		list := win.GetDlgItem(hwnd, viewListID)
		const lvmGetItemCount = win.LVM_FIRST + 4
		return win.IsWindowVisible(hwnd) && list != 0 && win.SendMessage(list, lvmGetItemCount, 0, 0) == 2
	})
	win.PostMessage(hwnd, win.WM_CLOSE, 0, 0)
	wait("close hides window in tray", func() bool { return win.GetWindowThreadProcessId(hwnd, nil) == threadID && !win.IsWindowVisible(hwnd) })
	if err := runDesktopInstance(className, desktopFixtureRows); err != nil {
		t.Fatal(err)
	}
	wait("second launch restores existing window", func() bool { return win.IsWindowVisible(hwnd) })
	win.PostMessage(hwnd, win.WM_CLOSE, 0, 0)
	wait("hidden before tray activation", func() bool { return win.GetWindowThreadProcessId(hwnd, nil) == threadID && !win.IsWindowVisible(hwnd) })

	// Use the usual bottom-right edge. A menu that Windows clamps over this
	// icon can interpret the next real click as the last item (Exit).
	anchor := win.POINT{X: win.GetSystemMetrics(win.SM_CXSCREEN) - 16, Y: win.GetSystemMetrics(win.SM_CYSCREEN) - 16}
	point := uintptr(uint16(anchor.X)) | uintptr(uint16(anchor.Y))<<16
	toggle := func() { win.PostMessage(hwnd, wmPortTray, point, 1<<16|win.NIN_SELECT) }
	toggle()
	var popup win.HWND
	var selectedScript string
	wait("left-click menu shows both same-name project paths", func() bool {
		var menu win.HMENU
		popup, menu = desktopTestPopup(threadID)
		if menu == 0 || strings.Contains(desktopTestMenuText(menu, 0), tr("Refreshing", "正在刷新")) {
			return false
		}
		first, second := desktopTestMenuText(menu, 1), desktopTestMenuText(menu, 2)
		// A saved watch can move either fixture to the top of the real tray.
		matchesA := func(text string) bool {
			return strings.Contains(text, "127.0.0.1:3000") && strings.Contains(text, `甲\shop`)
		}
		matchesB := func(text string) bool {
			return strings.Contains(text, "[::1]:3001") && strings.Contains(text, `乙\shop`)
		}
		switch {
		case matchesA(first) && matchesB(second):
			selectedScript = `D:\work\乙\shop\server.js`
		case matchesB(first) && matchesA(second):
			selectedScript = `C:\work\甲\shop\server.js`
		default:
			return false
		}
		return true
	})
	_, _, params := (&desktopShell{hwnd: hwnd}).menuAnchor(anchor)
	cell := params.RcExclude
	center := win.POINT{X: (cell.Left + cell.Right) / 2, Y: (cell.Top + cell.Bottom) / 2}
	var menuRect win.RECT
	if !win.GetWindowRect(popup, &menuRect) || (center.X >= menuRect.Left && center.X < menuRect.Right &&
		center.Y >= menuRect.Top && center.Y < menuRect.Bottom) {
		t.Fatalf("menu %+v covered the tray activation point %+v", menuRect, center)
	}
	// From the bottom, go past "open full list" to select the second row.
	for _, key := range []uintptr{win.VK_END, win.VK_UP, win.VK_UP, win.VK_RETURN} {
		win.PostMessage(popup, win.WM_KEYDOWN, key, 1)
	}
	wait("selecting row opens the matching full path", func() bool {
		return win.IsWindowVisible(hwnd) && strings.Contains(viewGetText(win.GetDlgItem(hwnd, viewDetailID)), selectedScript)
	})
	for _, action := range []string{"second tray activation", "Escape", "window cancellation"} {
		release := make(chan struct{})
		nextRead <- release
		toggle()
		wait("menu visible during delayed refresh", func() bool {
			var menu win.HMENU
			popup, menu = desktopTestPopup(threadID)
			return menu != 0 && strings.Contains(desktopTestMenuText(menu, 0), tr("Refreshing", "正在刷新"))
		})
		switch action {
		case "second tray activation":
			toggle()
		case "Escape":
			win.PostMessage(popup, win.WM_KEYDOWN, win.VK_ESCAPE, 1)
		case "window cancellation":
			win.PostMessage(hwnd, win.WM_CANCELMODE, 0, 0)
		}
		wait(action+" dismisses menu", func() bool {
			p, _ := desktopTestPopup(threadID)
			return p == 0
		})
		close(release)
		wait("refresh completed after dismissal", func() bool {
			return win.IsWindowEnabled(win.GetDlgItem(hwnd, viewRefreshID))
		})
		if p, _ := desktopTestPopup(threadID); p != 0 {
			t.Fatal("completed query reopened a dismissed menu")
		}
	}
	win.PostMessage(hwnd, wmPortTray, point, 1<<16|win.WM_CONTEXTMENU)
	wait("right-click menu offers refresh and exit", func() bool {
		var menu win.HMENU
		popup, menu = desktopTestPopup(threadID)
		return menu != 0 && win.GetMenuItemID(menu, 1) == menuRefresh && win.GetMenuItemID(menu, 2) == menuExit &&
			desktopTestMenuText(menu, 0) == tr("Open full port list", "打开完整端口列表") &&
			desktopTestMenuText(menu, 2) == tr("Quit PortPeek", "退出 PortPeek")
	})
	win.PostMessage(popup, win.WM_KEYDOWN, win.VK_END, 1)
	win.PostMessage(popup, win.WM_KEYDOWN, win.VK_RETURN, 1)
	select {
	case <-finished:
		t.Log("exit menu item terminated the message loop")
	case <-time.After(5 * time.Second):
		t.Fatal("exit menu item did not close the application")
	}
}

func desktopTestPopup(threadID uint32) (win.HWND, win.HMENU) {
	find := desktopUser32.NewProc("FindWindowExW")
	var previous uintptr
	for {
		h, _, _ := find.Call(0, previous, uintptr(unsafe.Pointer(desktopText("#32768"))), 0)
		if h == 0 {
			return 0, 0
		}
		previous = h
		hwnd := win.HWND(h)
		if win.GetWindowThreadProcessId(hwnd, nil) == threadID && win.IsWindowVisible(hwnd) {
			const mnGetHMenu = 0x01E1
			return hwnd, win.HMENU(win.SendMessage(hwnd, mnGetHMenu, 0, 0))
		}
	}
}

func desktopTestMenuText(menu win.HMENU, position int) string {
	var buf [256]uint16
	desktopUser32.NewProc("GetMenuStringW").Call(uintptr(menu), uintptr(position),
		uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), win.MF_BYPOSITION)
	return windows.UTF16ToString(buf[:])
}
