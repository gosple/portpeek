//go:build windows && portpeek_gui

package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"
	"unsafe"

	"github.com/lxn/win"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

func TestAllListenersGroupedByProjectEvidence(t *testing.T) {
	rows := []snapshotRow{{Name: "svc.exe", PID: 4, ProjectKind: "denied", ProjectLabel: "目录访问被拒", Evidence: []string{"目录访问被拒"}},
		{ProjectKind: "application", ProjectPath: `C:\Apps\viewer.exe`},
		{ProjectKind: "project", ProjectPath: `D:\work\shop`}}
	groups := groupListeners(rows, nil, nil, "")
	if len(groups) != 3 || groups[0].Title != "shop" || groups[1].Title != "viewer.exe" || groups[2].Title != "svc.exe" {
		t.Fatalf("unexpected project groups: %v", groups)
	}
	_, evidence := groups[2].details(rows)
	if !strings.Contains(groups[2].Summary, "PID 4") || !strings.Contains(evidence, "访问被拒") {
		t.Errorf("the process identity or the evidence for its missing directory was lost")
	}
}

func TestTraySummaryAndStateMarkers(t *testing.T) {
	items := []monitorItem{{StatusKind: "listening"}, {StatusKind: "changed"}, {StatusKind: "idle"}, {StatusKind: "unmatched"}, {StatusKind: "unknown"}}
	for i, glyph := range []string{"●", "↻", "○", "○", "?"} {
		items[i].State = "status"
		if got := panelCells(items[i])[1]; got != glyph+"  status" {
			t.Fatalf("marker for %s = %q", items[i].StatusKind, got)
		}
	}
	if got := watchSummary(items, true); got != tr("5 watched · 2 listening", "5 项关注 · 2 项监听中") {
		t.Fatal(got)
	}
	if got := watchSummary(items, false); got != tr("5 watched · status unknown", "5 项关注 · 状态未知") {
		t.Fatal(got)
	}
}

func TestDesktopRefreshCadence(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	hwnd := win.CreateWindowEx(0, viewUTF16("STATIC"), nil, win.WS_OVERLAPPEDWINDOW, 0, 0, 640, 480, 0, 0, win.GetModuleHandle(nil), nil)
	if hwnd == 0 {
		t.Fatal("create refresh test window")
	}
	defer win.DestroyWindow(hwnd)
	view, err := newDesktopView(hwnd, `Software\PortPeek.Test.RefreshCadence`)
	if err != nil {
		t.Fatal(err)
	}
	defer view.destroy()
	view.ports = []int{3000} // A followed port also needs periodic reads while hidden.
	var scans int
	fail := true
	s := desktopShell{hwnd: hwnd, view: view, settings: desktopPreferences{RefreshSeconds: manualRefresh},
		ctx: context.Background(), results: make(chan desktopResult, 1),
		load: func(context.Context) ([]snapshotRow, error) {
			scans++
			if fail {
				return nil, errors.New("read failed")
			}
			return nil, nil
		},
	}
	check := func(want int) {
		t.Helper()
		s.worker.Wait()
		s.snapshotReady()
		if scans != want || s.busy {
			t.Fatalf("got %d scans (busy=%v), want %d completed", scans, s.busy, want)
		}
	}
	tick := func() { s.windowProc(hwnd, win.WM_TIMER, refreshTimer, 0) }

	tick() // A queued timer cannot start even the initial read in manual mode.
	check(0)
	s.refreshIfDue()
	s.refreshIfDue() // Opening another surface during the baseline scan.
	check(1)
	s.refreshIfDue() // Manual mode retains even a failed initial attempt.
	tick()
	check(1)
	fail = false
	s.refresh()
	check(2)
	goodRead := s.lastRead
	if goodRead.IsZero() {
		t.Fatal("manual refresh did not record a successful read")
	}
	s.lastChecked = time.Now().Add(-2 * time.Minute)
	s.refreshIfDue()
	tick()
	check(2)

	s.settings.RefreshSeconds = 300
	s.configureRefreshTimer() // The two-minute-old sample is fresh for this setting.
	check(2)
	s.settings.RefreshSeconds = 60
	fail = true
	s.configureRefreshTimer() // A shorter interval makes the existing sample due.
	check(3)
	if s.lastErr == nil || !s.lastRead.Equal(goodRead) {
		t.Fatal("failed scheduled refresh lost the previous successful timestamp")
	}
	s.refreshIfDue()
	tick()
	check(3)
	s.lastChecked = time.Now().Add(-time.Minute)
	tick() // Retry the failure only after the full interval.
	check(4)
	fail = false
	s.refresh()
	check(5)
	tick() // A delayed timer immediately after a manual refresh.
	s.refreshIfDue()
	check(5)

	view.ports = nil
	s.lastChecked = time.Now().Add(-time.Minute)
	tick()
	check(5)
	s.refreshIfDue() // Reopening after the hidden window became stale.
	check(6)
}

func TestTrayHighContrastSelectionUsesSystemHighlightColors(t *testing.T) {
	selection := win.COLORREF(win.GetSysColor(win.COLOR_HIGHLIGHT))
	text := win.COLORREF(win.GetSysColor(win.COLOR_HIGHLIGHTTEXT))
	c := selectedTrayColors(desktopPalette{Selected: selection}, true)
	for _, fg := range []win.COLORREF{c.Text, c.Muted, c.Accent, c.Green, c.Amber} {
		if fg != text {
			t.Fatalf("high-contrast foreground = %#x, want %#x", fg, text)
		}
	}
	for _, bg := range []win.COLORREF{c.Surface, c.Subtle, c.AccentSoft, c.GreenSoft, c.AmberSoft} {
		if bg != selection {
			t.Fatalf("high-contrast background = %#x, want %#x", bg, selection)
		}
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
	rows := []snapshotRow{{}, {ProjectKind: "script", ProjectPath: watched[0]}}
	if got := groupListeners(rows, watched, nil, "")[0]; !got.Followed || len(got.Members) != 1 || got.Members[0] != 1 {
		t.Fatalf("watched listener was missing from the first group: %v", got)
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
	if err := runDesktopInstance(className, `Software\`+className, desktopFixtureRows); err != nil {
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
			t.Setenv("PORTPEEK_LANG", lang)
			testDesktopWindowAndTray(t)
		})
	}
}

func testDesktopWindowAndTray(t *testing.T) {
	className := fmt.Sprintf("PortPeek.Test.%d.%d", os.Getpid(), time.Now().UnixNano())
	key := `Software\` + className
	t.Cleanup(func() { registry.DeleteKey(registry.CURRENT_USER, key) })
	if err := saveWatchStrings(key, watchedPortsValue, []string{"3000", "65534"}); err != nil {
		t.Fatal(err)
	}
	folder := `D:\work\乙\shop`
	if err := saveWatchedDirectories(key, []string{folder}); err != nil {
		t.Fatal(err)
	}
	if err := saveDesktopPreferences(key, desktopPreferences{RefreshSeconds: 60}); err != nil {
		t.Fatal(err)
	}
	finished := make(chan struct{})
	nextRead := make(chan chan struct{}, 1)
	failRead := make(chan struct{}, 1)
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
		select {
		case <-failRead:
			return nil, errors.New("fixture read failed")
		default:
			return desktopFixtureRows(ctx)
		}
	}
	var loopErr error
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		loopErr = runDesktopInstance(className, key, load)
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
	wait("shown window contains the three watch targets", func() bool {
		hwnd = win.FindWindow(desktopText(className), nil)
		if hwnd == 0 {
			return false
		}
		threadID = win.GetWindowThreadProcessId(hwnd, nil)
		list := win.GetDlgItem(hwnd, viewListID)
		const lvmGetItemCount = win.LVM_FIRST + 4
		return win.IsWindowVisible(hwnd) && list != 0 && win.SendMessage(list, lvmGetItemCount, 0, 0) == 3
	})
	// A single list paint can still expose a half-updated page if the main
	// window presents its background and child controls independently.
	if win.GetWindowLong(hwnd, win.GWL_EXSTYLE)&win.WS_EX_COMPOSITED == 0 {
		t.Fatal("main window does not buffer its child controls together")
	}
	for _, id := range []int32{viewAllID, viewMonitorID} {
		tab := win.GetDlgItem(hwnd, id)
		win.SendMessage(tab, win.BM_CLICK, 0, 0)
		if win.SendMessage(tab, win.BM_GETCHECK, 0, 0) != win.BST_CHECKED ||
			win.IsWindowVisible(win.GetDlgItem(hwnd, viewSearchID)) != (id == viewAllID) ||
			win.IsWindowVisible(win.GetDlgItem(hwnd, viewPortInputID)) != (id == viewMonitorID) {
			t.Fatalf("tab %d did not reveal its page", id)
		}
	}
	win.PostMessage(hwnd, win.WM_CLOSE, 0, 0)
	wait("close hides window in tray", func() bool { return win.GetWindowThreadProcessId(hwnd, nil) == threadID && !win.IsWindowVisible(hwnd) })
	if err := runDesktopInstance(className, `Software\`+className, desktopFixtureRows); err != nil {
		t.Fatal(err)
	}
	wait("second launch restores existing window", func() bool { return win.IsWindowVisible(hwnd) })
	win.PostMessage(hwnd, win.WM_CLOSE, 0, 0)
	wait("hidden before tray activation", func() bool { return win.GetWindowThreadProcessId(hwnd, nil) == threadID && !win.IsWindowVisible(hwnd) })

	// Use the usual bottom-right edge. A menu that Windows clamps over this
	// icon can interpret the next real click as the last item (Exit).
	anchor := win.POINT{X: win.GetSystemMetrics(win.SM_CXSCREEN) - 16, Y: win.GetSystemMetrics(win.SM_CYSCREEN) - 16}
	point := uintptr(uint16(anchor.X)) | uintptr(uint16(anchor.Y))<<16
	event := func(id uintptr) { win.PostMessage(hwnd, wmPortTray, point, 1<<16|id) }
	toggle := func() {
		event(win.WM_LBUTTONDOWN)
		event(win.WM_LBUTTONUP)
		event(win.NIN_SELECT)
	}
	event(win.WM_LBUTTONDOWN)
	event(win.WM_LBUTTONUP) // a normal mouse release can arrive without NIN_SELECT
	panel := win.FindWindow(desktopText(className+".Monitor"), nil)
	list := win.GetDlgItem(panel, panelListID)
	wait("panel contains the followed active and idle targets", func() bool {
		return panel != 0 && win.IsWindowVisible(panel) && win.SendMessage(list, win.LVM_FIRST+4, 0, 0) == 3 &&
			desktopPanelCell(list, 0, 0) == "TCP 3000" && desktopPanelCell(list, 1, 0) == "TCP 65534" &&
			desktopPanelCell(list, 1, 1) == "○  "+tr("No listener", "未监听") &&
			strings.Contains(viewGetText(win.GetDlgItem(panel, panelHeadingID)), tr("3 watched · 2 listening", "3 项关注 · 2 项监听中"))
	})
	// Switching the panel filter affects only its rows. An empty category
	// remains selected while a new read runs, and does not hide the actions.
	clickFilter := func(id int32) { win.SendMessage(win.GetDlgItem(panel, id), win.BM_CLICK, 0, 0) }
	clickFilter(panelPortsID)
	wait("port filter excludes directory targets", func() bool {
		return win.SendMessage(list, win.LVM_FIRST+4, 0, 0) == 2 && desktopPanelCell(list, 1, 0) == "TCP 65534"
	})
	clickFilter(panelDirsID)
	wait("folder filter excludes port targets", func() bool {
		return win.SendMessage(list, win.LVM_FIRST+4, 0, 0) == 1 && strings.Contains(desktopPanelCell(list, 0, 2), "3001")
	})
	folderState := win.LVITEM{StateMask: win.LVIS_SELECTED | win.LVIS_FOCUSED, State: win.LVIS_SELECTED | win.LVIS_FOCUSED}
	viewSendData(list, win.LVM_SETITEMSTATE, 0, unsafe.Pointer(&folderState))
	win.PostMessage(list, win.WM_KEYDOWN, win.VK_RETURN, 1)
	wait("the filtered folder opens its own main-window details", func() bool {
		return win.IsWindowVisible(hwnd) && viewGetText(win.GetDlgItem(hwnd, viewPathID)) == folder
	})
	win.SendMessage(win.GetDlgItem(hwnd, viewRemoveWatchID), win.BM_CLICK, 0, 0)
	win.PostMessage(hwnd, win.WM_CLOSE, 0, 0)
	wait("window hidden after removing fixture folder", func() bool { return !win.IsWindowVisible(hwnd) })
	toggle()
	wait("folder filter displays its empty state", func() bool {
		return !win.IsWindowVisible(list) && win.IsWindowVisible(win.GetDlgItem(panel, panelEmptyID)) && strings.Contains(viewGetText(win.GetDlgItem(panel, panelEmptyID)), tr("No watched folders", "还没有关注目录")) &&
			win.SendMessage(win.GetDlgItem(panel, panelDirsID), win.BM_GETCHECK, 0, 0) == win.BST_CHECKED
	})
	win.SendMessage(win.GetDlgItem(panel, panelRefreshID), win.BM_CLICK, 0, 0)
	wait("refresh preserves the selected folder filter", func() bool {
		return win.IsWindowEnabled(win.GetDlgItem(panel, panelRefreshID)) && !win.IsWindowVisible(list)
	})
	clickFilter(panelPortsID)
	wait("port filter restores both persistent port targets", func() bool {
		return win.IsWindowVisible(list) && win.SendMessage(list, win.LVM_FIRST+4, 0, 0) == 2
	})
	clickFilter(panelAllID)
	_, _, params := (&desktopShell{hwnd: hwnd}).menuAnchor(anchor)
	cell := params.RcExclude
	center := win.POINT{X: (cell.Left + cell.Right) / 2, Y: (cell.Top + cell.Bottom) / 2}
	var bounds win.RECT
	if !win.GetWindowRect(panel, &bounds) || center.X >= bounds.Left && center.X < bounds.Right && center.Y >= bounds.Top && center.Y < bounds.Bottom {
		t.Fatalf("panel %+v covered the activation point %+v", bounds, center)
	}
	state := win.LVITEM{StateMask: win.LVIS_SELECTED | win.LVIS_FOCUSED, State: win.LVIS_SELECTED | win.LVIS_FOCUSED}
	viewSendData(list, win.LVM_SETITEMSTATE, 1, unsafe.Pointer(&state))
	release := make(chan struct{})
	nextRead <- release
	win.SendMessage(win.GetDlgItem(panel, panelRefreshID), win.BM_CLICK, 0, 0)
	wait("panel shows refresh without replacing list", func() bool {
		return strings.Contains(viewGetText(win.GetDlgItem(panel, panelStatusID)), tr("Refreshing", "正在刷新"))
	})
	close(release)
	wait("original list retains the idle target through refresh", func() bool {
		return win.IsWindowEnabled(win.GetDlgItem(hwnd, viewRefreshID)) && win.IsWindowVisible(panel) && win.GetDlgItem(panel, panelListID) == list &&
			win.SendMessage(list, win.LVM_GETNEXTITEM, ^uintptr(0), win.LVNI_SELECTED) == 1
	})
	failRead <- struct{}{}
	win.SendMessage(win.GetDlgItem(panel, panelRefreshID), win.BM_CLICK, 0, 0)
	wait("read failure marks items unknown and identifies the last successful read", func() bool {
		return strings.HasPrefix(desktopPanelCell(list, 1, 1), "?") &&
			strings.Contains(viewGetText(win.GetDlgItem(panel, panelStatusID)), tr("Last successful read", "上次成功读取")) &&
			viewGetText(win.GetDlgItem(panel, panelHeadingID)) == tr("2 watched · status unknown", "2 项关注 · 状态未知")
	})
	win.PostMessage(list, win.WM_KEYDOWN, win.VK_RETURN, 1)
	wait("selecting an idle target opens it in the main monitor", func() bool {
		return !win.IsWindowVisible(panel) && win.IsWindowVisible(hwnd) &&
			win.SendMessage(win.GetDlgItem(hwnd, viewListID), win.LVM_GETNEXTITEM, ^uintptr(0), win.LVNI_SELECTED) == 1
	})
	for _, action := range []string{"second tray activation", "Escape", "window cancellation", "focus loss"} {
		release := make(chan struct{})
		nextRead <- release
		toggle()
		wait("panel opens with its previous result", func() bool { return win.IsWindowVisible(panel) })
		refresh := win.GetDlgItem(panel, panelRefreshID)
		if action == "Escape" {
			// A mouse click focuses Refresh before its command disables the button.
			const inside = 5<<16 | 5
			win.SendMessage(refresh, win.WM_LBUTTONDOWN, win.MK_LBUTTON, inside)
			win.SendMessage(refresh, win.WM_LBUTTONUP, 0, inside)
		} else {
			win.SendMessage(refresh, win.BM_CLICK, 0, 0)
		}
		wait("panel visible during delayed read", func() bool {
			return win.IsWindowVisible(panel) && strings.Contains(viewGetText(win.GetDlgItem(panel, panelStatusID)), tr("Refreshing", "正在刷新"))
		})
		switch action {
		case "second tray activation":
			toggle()
		case "Escape":
			var info windows.GUIThreadInfo
			info.Size = uint32(unsafe.Sizeof(info))
			if err := windows.GetGUIThreadInfo(threadID, &info); err != nil {
				t.Fatal(err)
			}
			focus := win.HWND(info.Focus)
			if focus != panel && !win.IsChild(panel, focus) {
				t.Fatalf("Escape has no focused target in the refreshing preview (focus=%#x)", focus)
			}
			win.PostMessage(focus, win.WM_KEYDOWN, win.VK_ESCAPE, 1)
		case "window cancellation":
			win.PostMessage(hwnd, win.WM_CANCELMODE, 0, 0)
		case "focus loss":
			win.SetForegroundWindow(hwnd)
			win.PostMessage(panel, win.WM_ACTIVATE, 0, uintptr(hwnd))
		}
		wait(action+" dismisses panel", func() bool { return !win.IsWindowVisible(panel) })
		close(release)
		wait("read completed after dismissal", func() bool { return win.IsWindowEnabled(win.GetDlgItem(hwnd, viewRefreshID)) })
		win.SendMessage(hwnd, win.WM_NULL, 0, 0) // Let the UI thread finish handling the result.
		if win.IsWindowVisible(panel) {
			t.Fatal("refresh reopened the panel")
		}
	}
	win.PostMessage(hwnd, win.WM_CLOSE, 0, 0)
	wait("window hidden before double click", func() bool { return !win.IsWindowVisible(hwnd) })
	toggle()
	wait("first click shows the panel", func() bool { return win.IsWindowVisible(panel) })
	win.PostMessage(hwnd, wmPortTray, point, 1<<16|win.WM_LBUTTONDBLCLK)
	event(win.WM_LBUTTONUP)
	event(win.NIN_SELECT) // neither representation of the second release reopens the panel
	wait("double-click opens main window and leaves the panel closed", func() bool {
		return win.IsWindowVisible(hwnd) && !win.IsWindowVisible(panel)
	})
	event(win.NIN_KEYSELECT)
	wait("keyboard activation remains independent of the mouse gesture", func() bool { return win.IsWindowVisible(panel) })
	event(win.WM_RBUTTONDOWN)
	event(win.WM_RBUTTONUP)
	event(win.WM_CONTEXTMENU)
	wait("right-click menu offers settings and exit", func() bool {
		_, menu := desktopTestPopup(threadID)
		return menu != 0 && win.GetMenuItemID(menu, 1) == menuSettings && win.GetMenuItemID(menu, 2) == menuExit &&
			desktopTestMenuText(menu, 0) == tr("Open main window", "打开主窗口") &&
			desktopTestMenuText(menu, 2) == tr("Quit PortPeek", "退出 PortPeek")
	})
	win.PostMessage(hwnd, win.WM_CANCELMODE, 0, 0)
	wait("native operations menu dismissed", func() bool { popup, _ := desktopTestPopup(threadID); return popup == 0 })
	win.PostMessage(hwnd, win.WM_CLOSE, 0, 0)
	wait("main window hidden before opening from the panel", func() bool { return !win.IsWindowVisible(hwnd) })
	toggle()
	wait("panel actions available with followed items", func() bool { return win.IsWindowVisible(win.GetDlgItem(panel, panelOpenID)) })
	win.SendMessage(win.GetDlgItem(panel, panelOpenID), win.BM_CLICK, 0, 0)
	wait("Open main window button restores the main window", func() bool { return win.IsWindowVisible(hwnd) && !win.IsWindowVisible(panel) })
	for _, count := range []uintptr{1, 0} {
		win.SendMessage(win.GetDlgItem(hwnd, viewRemoveWatchID), win.BM_CLICK, 0, 0)
		wait("removed the selected fixture watch", func() bool { return win.SendMessage(win.GetDlgItem(hwnd, viewListID), win.LVM_FIRST+4, 0, 0) == count })
	}
	win.PostMessage(hwnd, win.WM_CLOSE, 0, 0)
	wait("main window hidden for empty panel", func() bool { return !win.IsWindowVisible(hwnd) })
	toggle()
	wait("empty panel offers Open main window, Settings and Quit", func() bool {
		for _, id := range []int{panelOpenID, panelSettingsID, panelExitID} {
			if !win.IsWindowVisible(win.GetDlgItem(panel, int32(id))) {
				return false
			}
		}
		return !win.IsWindowVisible(list)
	})
	win.SendMessage(win.GetDlgItem(panel, panelSettingsID), win.BM_CLICK, 0, 0)
	var settings win.HWND
	wait("panel Settings button opens the preferences window with interval, theme and language", func() bool {
		settings = win.FindWindow(desktopText(fmt.Sprintf("PortPeek.Settings.%x", hwnd)), nil)
		if !win.IsWindowVisible(settings) || win.IsWindowVisible(panel) {
			return false
		}
		for i, n := range []int{len(refreshChoices), len(themeChoices), len(languageChoices)} {
			combo := win.GetDlgItem(settings, int32(2200+i))
			if !win.IsWindowVisible(combo) || int(win.SendMessage(combo, win.CB_GETCOUNT, 0, 0)) != n {
				return false
			}
		}
		return true
	})
	win.SendMessage(win.GetDlgItem(settings, win.IDCANCEL), win.BM_CLICK, 0, 0)
	wait("settings window dismisses", func() bool { return !win.IsWindowVisible(settings) })
	toggle()
	wait("empty panel can be reopened to quit", func() bool { return win.IsWindowVisible(panel) })
	win.SendMessage(win.GetDlgItem(panel, panelExitID), win.BM_CLICK, 0, 0)
	select {
	case <-finished:
		t.Log("panel Quit button terminated the message loop")
	case <-time.After(5 * time.Second):
		t.Fatal("exit menu item did not close the application")
	}
}

func desktopPanelCell(list win.HWND, row, col int) string {
	var buf [512]uint16
	cell := win.LVITEM{ISubItem: int32(col), PszText: &buf[0], CchTextMax: int32(len(buf))}
	viewSendData(list, win.LVM_GETITEMTEXT, uintptr(row), unsafe.Pointer(&cell))
	return windows.UTF16ToString(buf[:])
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
