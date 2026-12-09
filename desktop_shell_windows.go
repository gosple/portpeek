//go:build windows && portpeek_gui

package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
	"unsafe"

	"github.com/lxn/win"
	"golang.org/x/sys/windows"
)

const (
	desktopClass = "PortPeek.Desktop.Window"
	wmPortTray   = win.WM_APP + 11
	wmPortResult = win.WM_APP + 12
	wmPortShow   = win.WM_APP + 13
	menuShow     = 1
	menuRefresh  = 2
	menuExit     = 3
	menuFirstRow = 20
	maxTrayRows  = 10
	trayRetry    = 1
)

var (
	desktopUser32   = windows.NewLazySystemDLL("user32.dll")
	desktopAppend   = desktopUser32.NewProc("AppendMenuW")
	desktopEndMenu  = desktopUser32.NewProc("EndMenu")
	desktopAllowFG  = desktopUser32.NewProc("AllowSetForegroundWindow")
	desktopIconRect = windows.NewLazySystemDLL("shell32.dll").NewProc("Shell_NotifyIconGetRect")
	desktopMonitor  = desktopUser32.NewProc("MonitorFromRect")
	desktopCopy     = windows.NewLazySystemDLL("kernel32.dll").NewProc("RtlMoveMemory")
)

func desktopText(s string) *uint16 {
	ptr, _ := windows.UTF16PtrFromString(s)
	return ptr
}

type desktopResult struct {
	rows []snapshotRow
	err  error
}

// The message thread owns all of this state. The query worker only sends a
// result to the buffered channel and wakes the window owning it.
type desktopShell struct {
	hwnd           win.HWND
	trayIcon       win.HICON
	windowIcons    [2]win.HICON // Owned handles installed with WM_SETICON (small, large).
	view           *desktopView
	taskbarCreated uint32
	trayAdded      bool
	trayV4         bool
	tracking       bool
	previewOpen    bool
	redrawMenu     bool
	closing        bool
	busy           bool
	lastRead       time.Time
	lastErr        error
	rows           []snapshotRow
	results        chan desktopResult
	ctx            context.Context
	cancel         context.CancelFunc
	worker         sync.WaitGroup
	load           func(context.Context) ([]snapshotRow, error)
}

func main() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := runDesktop(loadDesktopSnapshot); err != nil {
		win.MessageBox(0, desktopText(err.Error()), desktopText("PortPeek"), win.MB_ICONERROR|win.MB_OK)
	}
}

func runDesktop(load func(context.Context) ([]snapshotRow, error)) error {
	return runDesktopInstance(desktopClass, load)
}

func runDesktopInstance(className string, load func(context.Context) ([]snapshotRow, error)) error {
	mutex, err := windows.CreateMutex(nil, false, desktopText(`Local\`+className+".Instance"))
	if mutex != 0 {
		defer windows.CloseHandle(mutex)
	}
	if errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		// A second double-click can arrive before the first window was created.
		for i := 0; i < 50; i++ {
			if existing := win.FindWindow(desktopText(className), nil); existing != 0 {
				var pid uint32
				win.GetWindowThreadProcessId(existing, &pid)
				desktopAllowFG.Call(uintptr(pid))
				win.PostMessage(existing, wmPortShow, 0, 0)
				return nil
			}
			time.Sleep(40 * time.Millisecond)
		}
		return errors.New(tr("PortPeek is starting. Open it from the taskbar or system tray in a moment.", "PortPeek 已在启动，请稍后从任务栏或托盘打开。"))
	}
	if err != nil {
		return fmt.Errorf(tr("Could not start PortPeek: %w", "无法初始化 PortPeek（%w）。"), err)
	}
	s := &desktopShell{results: make(chan desktopResult, 1), load: load}
	s.ctx, s.cancel = context.WithCancel(context.Background())
	defer func() {
		s.cancel()
		s.worker.Wait() // Let CommandContext stop and reap PowerShell before exiting.
	}()
	instance := win.GetModuleHandle(nil)
	classIcon := win.LoadIcon(instance, win.MAKEINTRESOURCE(1))
	if classIcon == 0 {
		classIcon = win.LoadIcon(0, win.MAKEINTRESOURCE(win.IDI_APPLICATION))
	}
	s.trayIcon = classIcon
	var smallIcon win.HICON
	if win.LoadIconMetric(instance, win.MAKEINTRESOURCE(1), win.LIM_SMALL, &smallIcon) == win.S_OK && smallIcon != 0 {
		s.trayIcon = smallIcon
		defer win.DestroyIcon(smallIcon)
	}
	class := win.WNDCLASSEX{
		LpfnWndProc: windows.NewCallback(s.windowProc), HInstance: instance,
		HIcon: classIcon, HCursor: win.LoadCursor(0, win.MAKEINTRESOURCE(win.IDC_ARROW)),
		HbrBackground: win.COLOR_BTNFACE + 1, LpszClassName: desktopText(className),
	}
	class.CbSize = uint32(unsafe.Sizeof(class))
	if win.RegisterClassEx(&class) == 0 {
		return errors.New(tr("Could not register the PortPeek window.", "无法注册 PortPeek 窗口。"))
	}
	s.taskbarCreated = win.RegisterWindowMessage(desktopText("TaskbarCreated"))
	s.hwnd = win.CreateWindowEx(win.WS_EX_APPWINDOW, class.LpszClassName, desktopText("PortPeek "+strings.TrimSpace(version)),
		win.WS_OVERLAPPEDWINDOW|win.WS_CLIPCHILDREN, win.CW_USEDEFAULT, win.CW_USEDEFAULT,
		900, 600, 0, 0, instance, nil)
	if s.hwnd == 0 {
		return errors.New(tr("Could not create the PortPeek window.", "无法创建 PortPeek 窗口。"))
	}
	defer func() {
		if !s.closing {
			win.DestroyWindow(s.hwnd)
		}
		for _, icon := range s.windowIcons {
			if icon != 0 {
				win.DestroyIcon(icon)
			}
		}
	}()
	s.view, err = newDesktopView(s.hwnd, watchedKey)
	if err != nil {
		win.DestroyWindow(s.hwnd)
		return err
	}
	dpi := int32(win.GetDpiForWindow(s.hwnd))
	s.setWindowIcons(s.hwnd, uint32(dpi))
	if dpi > 96 {
		win.SetWindowPos(s.hwnd, 0, 0, 0, 900*dpi/96, 600*dpi/96, win.SWP_NOMOVE|win.SWP_NOZORDER)
	}
	s.view.resize()
	s.addTray()
	s.show("")
	var msg win.MSG
	for {
		switch win.GetMessage(&msg, 0, 0, 0) {
		case -1:
			win.DestroyWindow(s.hwnd)
			return errors.New(tr("Could not read the next window message.", "无法继续读取窗口消息。"))
		case 0:
			return nil
		}
		if !win.IsDialogMessage(s.hwnd, &msg) {
			win.TranslateMessage(&msg)
			win.DispatchMessage(&msg)
		}
	}
}

func (s *desktopShell) setWindowIcons(hwnd win.HWND, dpi uint32) {
	instance := win.GetModuleHandle(nil)
	for slot, metric := range [...]int32{win.SM_CXSMICON, win.SM_CXICON} {
		size := win.GetSystemMetricsForDpi(metric, dpi)
		var icon win.HICON
		if size <= 0 || win.LoadIconWithScaleDown(instance, win.MAKEINTRESOURCE(1), size, size, &icon) != win.S_OK || icon == 0 {
			continue
		}
		win.SendMessage(hwnd, win.WM_SETICON, uintptr(slot), uintptr(icon))
		if previous := s.windowIcons[slot]; previous != 0 {
			win.DestroyIcon(previous)
		}
		s.windowIcons[slot] = icon
	}
}

func (s *desktopShell) trayData() win.NOTIFYICONDATA {
	n := win.NOTIFYICONDATA{HWnd: s.hwnd, UID: 1, HIcon: s.trayIcon, UCallbackMessage: wmPortTray,
		UFlags: win.NIF_MESSAGE | win.NIF_ICON | win.NIF_TIP | win.NIF_SHOWTIP}
	n.CbSize = uint32(unsafe.Sizeof(n))
	copy(n.SzTip[:], windows.StringToUTF16("PortPeek"))
	return n
}

func (s *desktopShell) addTray() {
	n := s.trayData()
	s.trayAdded = win.Shell_NotifyIcon(win.NIM_ADD, &n) || win.Shell_NotifyIcon(win.NIM_MODIFY, &n)
	if s.trayAdded {
		n.UVersion = win.NOTIFYICON_VERSION_4
		s.trayV4 = win.Shell_NotifyIcon(win.NIM_SETVERSION, &n)
		win.KillTimer(s.hwnd, trayRetry)
	} else {
		// Explorer may still be starting. Keep a way back into the app.
		win.ShowWindow(s.hwnd, win.SW_SHOW)
		win.SetTimer(s.hwnd, trayRetry, 3000, 0)
	}
}

func (s *desktopShell) show(id string) {
	if win.IsIconic(s.hwnd) {
		win.ShowWindow(s.hwnd, win.SW_RESTORE)
	} else {
		win.ShowWindow(s.hwnd, win.SW_SHOW)
	}
	win.SetForegroundWindow(s.hwnd)
	if s.view != nil {
		if id != "" {
			s.view.selectID(id)
		} else {
			s.refresh()
		}
	}
}

func (s *desktopShell) refresh() {
	if s.busy || s.closing || s.view == nil {
		return
	}
	s.busy = true
	s.view.setSnapshot(s.rows, s.lastErr, true)
	hwnd := s.hwnd
	s.worker.Add(1)
	go func() {
		defer s.worker.Done()
		rows, err := s.load(s.ctx)
		select {
		case <-s.ctx.Done():
		case s.results <- desktopResult{rows: rows, err: err}:
			win.PostMessage(hwnd, wmPortResult, 0, 0)
		}
	}()
}

func (s *desktopShell) snapshotReady() {
	select {
	case result := <-s.results:
		s.busy, s.lastErr = false, result.err
		if result.err == nil {
			s.rows, s.lastRead = result.rows, time.Now()
		}
		s.view.setSnapshot(s.rows, s.lastErr, false)
		if s.previewOpen {
			// TrackPopupMenu runs a nested message loop. Reopen the menu at the
			// same point with fresh rows instead of making the user click twice.
			ended, _, _ := desktopEndMenu.Call()
			s.redrawMenu = ended != 0
		}
	default:
	}
}

func (s *desktopShell) windowProc(hwnd win.HWND, message uint32, wParam, lParam uintptr) uintptr {
	if s.taskbarCreated != 0 && message == s.taskbarCreated && s.view != nil {
		s.addTray()
		return 0
	}
	switch message {
	case win.WM_SIZE:
		if s.view != nil {
			s.view.resize()
		}
	case win.WM_DPICHANGED:
		// LPARAM has both integer and pointer interpretations. Copy the
		// native structure only for the messages that are documented to carry it.
		var rect win.RECT
		desktopCopy.Call(uintptr(unsafe.Pointer(&rect)), lParam, unsafe.Sizeof(rect))
		win.SetWindowPos(hwnd, 0, rect.Left, rect.Top, rect.Right-rect.Left, rect.Bottom-rect.Top,
			win.SWP_NOZORDER|win.SWP_NOACTIVATE)
		if s.view != nil {
			s.setWindowIcons(hwnd, uint32(wParam&0xffff))
			s.view.resize()
		}
	case win.WM_GETMINMAXINFO:
		dpi := max(96, int32(win.GetDpiForWindow(hwnd)))
		minSize := win.POINT{X: 540 * dpi / 96, Y: 380 * dpi / 96}
		desktopCopy.Call(lParam+unsafe.Offsetof(win.MINMAXINFO{}.PtMinTrackSize),
			uintptr(unsafe.Pointer(&minSize)), unsafe.Sizeof(minSize))
	case win.WM_COMMAND:
		if uint16(wParam) == viewRefreshID && uint16(wParam>>16) == win.BN_CLICKED {
			s.refresh()
		} else if s.view != nil {
			s.view.command(wParam, lParam)
		}
	case win.WM_CONTEXTMENU:
		if s.view != nil && win.HWND(wParam) == s.view.list {
			point := win.POINT{X: int32(int16(lParam)), Y: int32(int16(lParam >> 16))}
			s.view.showRowWatchMenu(point)
			return 0
		}
		return win.DefWindowProc(hwnd, message, wParam, lParam)
	case win.WM_NOTIFY:
		if s.view != nil {
			return s.view.notify(lParam)
		}
	case wmPortShow:
		s.show("")
	case wmPortResult:
		if s.view != nil && !s.closing {
			s.snapshotReady()
		}
	case wmPortTray:
		event := uint16(lParam)
		var point win.POINT
		if s.trayV4 {
			point = win.POINT{X: int32(int16(wParam)), Y: int32(int16(wParam >> 16))}
		} else {
			win.GetCursorPos(&point)
		}
		switch {
		case event == win.NIN_SELECT || event == win.NIN_KEYSELECT || !s.trayV4 && event == win.WM_LBUTTONUP:
			if s.tracking {
				s.dismissMenu()
			} else {
				s.trayMenu(point, true)
			}
		case event == win.WM_CONTEXTMENU || !s.trayV4 && event == win.WM_RBUTTONUP:
			s.trayMenu(point, false)
		}
	case win.WM_CANCELMODE:
		if s.tracking {
			s.dismissMenu()
		}
		return win.DefWindowProc(hwnd, message, wParam, lParam)
	case win.WM_TIMER:
		if wParam == trayRetry && !s.trayAdded && !s.closing {
			s.addTray()
		}
	case win.WM_CLOSE:
		if s.trayAdded {
			win.ShowWindow(hwnd, win.SW_HIDE)
		} else {
			win.DestroyWindow(hwnd)
		}
	case win.WM_DESTROY:
		s.closing = true
		s.cancel()
		if s.trayAdded {
			n := s.trayData()
			win.Shell_NotifyIcon(win.NIM_DELETE, &n)
		}
		if s.view != nil {
			s.view.destroy()
		}
		win.PostQuitMessage(0)
	default:
		return win.DefWindowProc(hwnd, message, wParam, lParam)
	}
	return 0
}

func appendDesktopItem(menu win.HMENU, id uintptr, label string, flags uintptr) {
	// Ampersands in project paths are text, not Windows menu accelerators.
	p := desktopText(strings.ReplaceAll(label, "&", "&&"))
	desktopAppend.Call(uintptr(menu), flags, id, uintptr(unsafe.Pointer(p)))
}

func (s *desktopShell) dismissMenu() {
	// A query may finish in TrackPopupMenu's nested message loop after the
	// user dismisses it. The pending result can still update the main window.
	s.previewOpen, s.redrawMenu = false, false
	desktopEndMenu.Call()
}

func trayPriority(row snapshotRow) int {
	switch row.ProjectKind {
	case "project", "workspace", "script":
		return 0
	case "directory", "application":
		return 1
	case "":
		if desktopProjectPath(row) != "" {
			return 1
		}
	}
	return 2
}

// The main list and tray keep the snapshot's port order within each group.
// Unknown sources remain visible and searchable alongside project rows.
func desktopRowGroups(rows []snapshotRow, watched []string) [4][]int {
	var groups [4][]int
	for i, row := range rows {
		rank := 1 + trayPriority(row)
		if watchedDirectory(row, watched) {
			rank = 0
		}
		groups[rank] = append(groups[rank], i)
	}
	return groups
}

func trayPreview(rows []snapshotRow, watched []string) []snapshotRow {
	preview := make([]snapshotRow, 0, min(maxTrayRows, len(rows)))
	for _, group := range desktopRowGroups(rows, watched) {
		for _, i := range group {
			preview = append(preview, rows[i])
			if len(preview) == maxTrayRows {
				return preview
			}
		}
	}
	return preview
}

func desktopSourceLabel(row snapshotRow) string {
	label := desktopProjectLabel(row)
	if trayPriority(row) == 2 && row.ProjectKind != "executable" {
		return viewOwner(row) + " · " + label
	}
	return label
}

func trayHint(hint string) string {
	runes := []rune(hint)
	if len(runes) <= 72 {
		return hint
	}
	// Keep both the drive/share and the final directories for same-name projects.
	return string(runes[:14]) + "…" + string(runes[len(runes)-50:])
}

// A menu anchored at the bottom right can be shifted on top of the icon by
// Windows. Open toward the middle of this monitor and exclude the icon cell.
func (s *desktopShell) menuAnchor(point win.POINT) (win.POINT, uint32, win.TPMPARAMS) {
	pad := max(24, 24*int32(win.GetDpiForWindow(s.hwnd))/96)
	cell := win.RECT{Left: point.X - pad, Top: point.Y - pad, Right: point.X + pad, Bottom: point.Y + pad}
	id := struct {
		size uint32
		hwnd win.HWND
		id   uint32
		guid windows.GUID
	}{hwnd: s.hwnd, id: 1}
	id.size = uint32(unsafe.Sizeof(id))
	if desktopIconRect.Find() == nil {
		var rect win.RECT
		hr, _, _ := desktopIconRect.Call(uintptr(unsafe.Pointer(&id)), uintptr(unsafe.Pointer(&rect)))
		if hr == 0 && rect.Right > rect.Left && rect.Bottom > rect.Top {
			cell = rect
		}
	}
	params := win.TPMPARAMS{RcExclude: cell}
	params.CbSize = uint32(unsafe.Sizeof(params))
	monitor, _, _ := desktopMonitor.Call(uintptr(unsafe.Pointer(&cell)), win.MONITOR_DEFAULTTONEAREST)
	mi := win.MONITORINFO{}
	mi.CbSize = uint32(unsafe.Sizeof(mi))
	win.GetMonitorInfo(win.HMONITOR(monitor), &mi)
	flags := uint32(win.TPM_LEFTALIGN | win.TPM_TOPALIGN)
	point = win.POINT{X: cell.Left, Y: cell.Bottom}
	if cell.Left+cell.Right > mi.RcMonitor.Left+mi.RcMonitor.Right {
		point.X, flags = cell.Right, flags|win.TPM_RIGHTALIGN
	}
	if cell.Top+cell.Bottom > mi.RcMonitor.Top+mi.RcMonitor.Bottom {
		point.Y, flags = cell.Top, flags|win.TPM_BOTTOMALIGN
	}
	return point, flags, params
}

func (s *desktopShell) trayMenu(point win.POINT, preview bool) {
	if s.tracking || s.closing {
		return
	}
	s.tracking, s.previewOpen = true, preview
	defer func() { s.tracking, s.previewOpen = false, false }()
	point, align, params := s.menuAnchor(point)
	if preview {
		s.refresh()
	}
	for {
		s.redrawMenu = false
		menu := win.CreatePopupMenu()
		if menu == 0 {
			s.show("")
			return
		}
		var rows []snapshotRow
		if preview {
			rows = trayPreview(s.rows, s.view.watched)
			status := tr("Projects and ports", "项目与端口")
			if !s.lastRead.IsZero() {
				status += fmt.Sprintf(tr(" · Total: %d · %s", " · %d 条 · %s"), len(s.rows), s.lastRead.Format("15:04:05"))
			}
			switch {
			case s.busy:
				status += tr(" · Refreshing…", " · 正在刷新…")
			case s.lastErr != nil:
				status += tr(" · Refresh failed", " · 读取失败")
				if !s.lastRead.IsZero() {
					status += tr(", showing previous results", "，显示上次结果")
				}
			case len(rows) == 0:
				status += tr(" · No visible listeners", " · 未发现可见记录")
			}
			appendDesktopItem(menu, 0, status, win.MF_GRAYED)
			for i, row := range rows {
				endpoint := net.JoinHostPort(row.Address, strconv.Itoa(row.Port))
				project := trayHint(desktopSourceLabel(row))
				if watchedDirectory(row, s.view.watched) {
					project = "★ " + project
				}
				appendDesktopItem(menu, menuFirstRow+uintptr(i), project+"    "+endpoint, 0)
			}
			appendDesktopItem(menu, 0, "", win.MF_SEPARATOR)
		}
		appendDesktopItem(menu, menuShow, tr("Open full port list", "打开完整端口列表"), 0)
		if !preview {
			appendDesktopItem(menu, menuRefresh, tr("Refresh tray list", "刷新托盘列表"), 0)
		}
		appendDesktopItem(menu, menuExit, tr("Quit PortPeek", "退出 PortPeek"), 0)
		win.SetForegroundWindow(s.hwnd)
		cmd := int(win.TrackPopupMenuEx(menu, align|win.TPM_RETURNCMD|win.TPM_NONOTIFY|win.TPM_RIGHTBUTTON,
			point.X, point.Y, s.hwnd, &params))
		win.DestroyMenu(menu)
		win.PostMessage(s.hwnd, win.WM_NULL, 0, 0)
		if s.closing {
			return
		}
		if cmd == 0 && s.redrawMenu {
			continue
		}
		switch {
		case cmd == menuExit:
			win.DestroyWindow(s.hwnd)
		case cmd == menuShow:
			s.show("")
		case cmd == menuRefresh:
			preview, s.previewOpen = true, true
			s.refresh()
			continue
		case cmd >= menuFirstRow && cmd-menuFirstRow < len(rows):
			s.show(rows[cmd-menuFirstRow].ID)
		case cmd == 0:
			n := s.trayData()
			win.Shell_NotifyIcon(win.NIM_SETFOCUS, &n)
		}
		return
	}
}
