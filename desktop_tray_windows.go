//go:build windows && portpeek_gui

package main

import (
	"errors"
	"fmt"
	"unsafe"

	"github.com/lxn/win"
	"golang.org/x/sys/windows"
)

const (
	panelListID = 1801 + iota
	panelStatusID
	panelOpenID
	panelHeadingID
	panelSettingsID
	panelExitID
	panelBrandID
	panelEmptyID
	panelAllID
	panelPortsID
	panelDirsID
	panelRefreshID
)

type trayPanel struct {
	shell                                   *desktopShell
	hwnd, heading, list, status, open       win.HWND
	settingsButton, exitButton              win.HWND
	refresh                                 win.HWND
	tabs                                    [3]win.HWND
	scope                                   int
	composed                                bool
	all                                     []monitorItem
	brand, empty                            win.HWND
	items                                   []monitorItem
	className                               string
	iconCell                                win.RECT
	font, headingFont, smallFont, brandFont win.HFONT
	regionSize                              win.SIZE
	regionDPI                               int32
	dpi                                     int32
}

// Explorer can report one release both as a mouse message and as a semantic
// select/context notification. Each mouse-down starts a fresh pair. Sources
// that only deliver select (including accessibility) still activate every time.
type trayRelease struct {
	event uint16
	stamp uint32
}

func (r *trayRelease) accept(event uint16, stamp uint32) bool {
	if r.event != 0 && r.event != event && stamp-r.stamp <= 200 {
		*r = trayRelease{}
		return false
	}
	r.event, r.stamp = event, stamp
	return true
}

func newTrayPanel(s *desktopShell, className string) (*trayPanel, error) {
	p := &trayPanel{shell: s, className: className}
	instance := win.GetModuleHandle(nil)
	class := win.WNDCLASSEX{
		Style:       0x00020000, // CS_DROPSHADOW, including on pre-Windows 11 desktops.
		LpfnWndProc: windows.NewCallback(p.windowProc), HInstance: instance,
		HCursor:       win.LoadCursor(0, win.MAKEINTRESOURCE(win.IDC_ARROW)),
		HbrBackground: win.COLOR_WINDOW + 1, LpszClassName: desktopText(className),
	}
	class.CbSize = uint32(unsafe.Sizeof(class))
	if win.RegisterClassEx(&class) == 0 {
		return nil, errors.New(tr("Could not register the tray panel.", "无法注册托盘面板。"))
	}
	p.hwnd = win.CreateWindowEx(win.WS_EX_TOOLWINDOW|win.WS_EX_TOPMOST, class.LpszClassName, desktopText("PortPeek"),
		win.WS_POPUP|win.WS_THICKFRAME|win.WS_CLIPCHILDREN, 0, 0, 400, 260, 0, 0, instance, nil)
	create := func(class, label string, style uint32, id int) win.HWND {
		return win.CreateWindowEx(0, desktopText(class), viewUTF16(label), win.WS_CHILD|win.WS_VISIBLE|style,
			0, 0, 1, 1, p.hwnd, win.HMENU(id), instance, nil)
	}
	if p.hwnd != 0 {
		p.setCompositorFrame()
		p.refresh = create("BUTTON", tr("Refresh", "刷新"), win.WS_TABSTOP|win.BS_PUSHBUTTON, panelRefreshID)
		for i, label := range []string{tr("All watches", "全部关注"), tr("Watched ports", "关注端口"), tr("Watched folders", "关注目录")} {
			style := uint32(win.WS_TABSTOP | win.BS_RADIOBUTTON | win.BS_PUSHLIKE)
			if i == 0 {
				style |= win.WS_GROUP
			}
			p.tabs[i] = create("BUTTON", label, style, panelAllID+i)
		}
		win.SendMessage(p.tabs[0], win.BM_SETCHECK, win.BST_CHECKED, 0)
		p.brand = create("STATIC", "PortPeek", win.SS_OWNERDRAW, panelBrandID)
		p.empty = create("STATIC", tr("No watches yet. Add a TCP port or project folder in the main window.", "还没有关注项。在主窗口添加 TCP 端口或项目目录。"), win.SS_OWNERDRAW, panelEmptyID)
		p.heading = create("STATIC", tr("Watchlist", "我的关注"), win.SS_OWNERDRAW, panelHeadingID)
		p.status = create("STATIC", "", win.SS_OWNERDRAW, panelStatusID)
		p.list = create("SysListView32", tr("Watchlist", "我的关注"), win.WS_TABSTOP|win.LVS_REPORT|win.LVS_NOCOLUMNHEADER|win.LVS_SINGLESEL|win.LVS_SHOWSELALWAYS, panelListID)
		p.open = create("BUTTON", tr("Open main window", "打开主窗口"), win.WS_TABSTOP|win.BS_PUSHBUTTON, panelOpenID)
		p.settingsButton = create("BUTTON", tr("Settings", "设置"), win.WS_TABSTOP|win.BS_PUSHBUTTON, panelSettingsID)
		p.exitButton = create("BUTTON", tr("Quit", "退出"), win.WS_TABSTOP|win.BS_PUSHBUTTON, panelExitID)
	}
	if p.open == 0 || p.list == 0 || p.status == 0 || p.heading == 0 || p.settingsButton == 0 || p.exitButton == 0 || p.brand == 0 || p.empty == 0 || p.refresh == 0 || p.tabs[0] == 0 || p.tabs[1] == 0 || p.tabs[2] == 0 {
		p.destroy()
		return nil, errors.New(tr("Could not create the tray panel.", "无法创建托盘面板。"))
	}
	win.SendMessage(p.list, win.LVM_SETEXTENDEDLISTVIEWSTYLE, 0, win.LVS_EX_FULLROWSELECT|win.LVS_EX_DOUBLEBUFFER|win.LVS_EX_LABELTIP)
	for i, label := range []string{tr("Watch", "关注项"), tr("Status", "状态"), tr("Details", "详情")} {
		column := win.LVCOLUMN{Mask: win.LVCF_TEXT | win.LVCF_WIDTH | win.LVCF_SUBITEM, PszText: viewUTF16(label), Cx: 100, ISubItem: int32(i)}
		if int32(viewSendData(p.list, win.LVM_INSERTCOLUMN, uintptr(i), unsafe.Pointer(&column))) == -1 {
			p.destroy()
			return nil, errors.New(tr("Could not create the watchlist columns.", "无法创建关注列表。"))
		}
	}
	return p, nil
}

func (p *trayPanel) destroy() {
	if p.hwnd != 0 {
		win.DestroyWindow(p.hwnd)
		p.hwnd = 0
	}
	for _, font := range []win.HFONT{p.font, p.headingFont, p.smallFont, p.brandFont} {
		if font != 0 {
			win.DeleteObject(win.HGDIOBJ(font))
		}
	}
	desktopUser32.NewProc("UnregisterClassW").Call(uintptr(unsafe.Pointer(desktopText(p.className))), uintptr(win.GetModuleHandle(nil)))
}

func (p *trayPanel) visible() bool {
	return p.hwnd != 0 && win.IsWindowVisible(p.hwnd)
}

func (p *trayPanel) hide() {
	if p.visible() {
		win.KillTimer(p.hwnd, 1)
		win.ShowWindow(p.hwnd, win.SW_HIDE)
	}
}

func (p *trayPanel) toggle(point win.POINT) {
	if p.visible() {
		p.hide()
		return
	}
	anchor, align, params := p.shell.menuAnchor(point)
	p.iconCell = params.RcExclude
	monitor, _, _ := desktopMonitor.Call(uintptr(unsafe.Pointer(&p.iconCell)), win.MONITOR_DEFAULTTONEAREST)
	info := win.MONITORINFO{}
	info.CbSize = uint32(unsafe.Sizeof(info))
	win.GetMonitorInfo(win.HMONITOR(monitor), &info)
	work := info.RcWork
	// Moving the hidden window to the icon's monitor first establishes its DPI.
	win.SetWindowPos(p.hwnd, 0, anchor.X, anchor.Y, 0, 0, win.SWP_NOSIZE|win.SWP_NOACTIVATE|win.SWP_NOZORDER)
	dpi := max(96, int32(win.GetDpiForWindow(p.hwnd)))
	// Short watchlists need no empty table. Longer lists scroll in place.
	visibleRows := min(6, len(p.shell.view.ports)+len(p.shell.view.watched))
	bodyHeight := 48 * visibleRows
	if visibleRows == 0 {
		bodyHeight = 104
	}
	width, height := min(work.Right-work.Left, 396*dpi/96), min(work.Bottom-work.Top, int32(136+bodyHeight)*dpi/96)
	gap := 6 * dpi / 96
	x, y := anchor.X, anchor.Y
	if align&win.TPM_RIGHTALIGN != 0 {
		x -= width
	}
	if align&win.TPM_BOTTOMALIGN != 0 {
		y -= height + gap
	} else {
		y += gap
	}
	x, y = max(work.Left, min(x, work.Right-width)), max(work.Top, min(y, work.Bottom-height))
	p.frameColor()
	win.SetWindowPos(p.hwnd, win.HWND_TOPMOST, x, y, width, height, win.SWP_NOACTIVATE)
	p.layout()
	canvas := desktopColors(p.shell.dark).Canvas
	win.SendMessage(p.list, win.LVM_SETBKCOLOR, 0, uintptr(canvas))
	win.SendMessage(p.list, win.LVM_SETTEXTBKCOLOR, 0, uintptr(canvas))
	p.update()
	win.ShowWindow(p.hwnd, win.SW_SHOW)
	win.SetForegroundWindow(p.hwnd)
	p.shell.refreshIfDue()
	if len(p.items) == 0 {
		win.SetFocus(p.open)
	} else {
		win.SetFocus(p.list)
	}
}

func (p *trayPanel) layout() {
	if p.open == 0 {
		return
	}
	var rect win.RECT
	win.GetClientRect(p.hwnd, &rect)
	dpi := max(96, int32(win.GetDpiForWindow(p.hwnd)))
	dp := func(n int32) int32 { return (n*dpi + 48) / 96 }
	margin := dp(12)
	width := max(1, rect.Right-2*margin)
	headHeight, footerHeight := dp(48), dp(48)
	actionHeight := dp(30)
	actionY := rect.Bottom - footerHeight + (footerHeight-actionHeight)/2
	primaryWidth := min(dp(144), width*42/100)
	minorWidth := min(dp(81), (width-primaryWidth-2*dp(6))/2)
	win.MoveWindow(p.open, margin, actionY, primaryWidth, actionHeight, true)
	win.MoveWindow(p.exitButton, rect.Right-margin-minorWidth, actionY, minorWidth, actionHeight, true)
	win.MoveWindow(p.settingsButton, rect.Right-margin-2*minorWidth-dp(4), actionY, minorWidth, actionHeight, true)
	toolbar := dp(29)
	win.MoveWindow(p.refresh, rect.Right-margin-toolbar, (headHeight-toolbar)/2, toolbar, toolbar, true)
	brandWidth := min(dp(128), width/3)
	win.MoveWindow(p.brand, margin, dp(4), brandWidth, headHeight-dp(8), true)
	metaX, metaWidth := margin+brandWidth, width-brandWidth-toolbar-dp(8)
	win.MoveWindow(p.heading, metaX, dp(3), metaWidth, dp(24), true)
	win.MoveWindow(p.status, metaX, dp(27), metaWidth, dp(17), true)
	for i, tab := range p.tabs {
		left, right := int32(i)*width/3, int32(i+1)*width/3
		win.MoveWindow(tab, margin+left, headHeight+dp(3), right-left, dp(27), true)
	}
	bodyY := headHeight + dp(36)
	bodyHeight := max(1, rect.Bottom-footerHeight-dp(3)-bodyY)
	win.MoveWindow(p.list, margin, bodyY, width, bodyHeight, true)
	win.MoveWindow(p.empty, margin, bodyY, width, bodyHeight, true)
	content := max(1, width-dp(20))
	for i, w := range []int32{content * 36 / 100, content * 24 / 100, content - content*36/100 - content*24/100} {
		win.SendMessage(p.list, win.LVM_SETCOLUMNWIDTH, uintptr(i), uintptr(w))
	}
	if p.dpi != dpi {
		old := []win.HFONT{p.font, p.headingFont, p.smallFont, p.brandFont}
		p.font, p.headingFont = uiFont(dpi, 12, win.FW_NORMAL), uiFont(dpi, 13, win.FW_SEMIBOLD)
		p.smallFont, p.brandFont = uiFont(dpi, 11, win.FW_NORMAL), uiFont(dpi, 15, win.FW_SEMIBOLD)
		p.dpi = dpi
		for _, child := range []win.HWND{p.list, p.open, p.settingsButton, p.exitButton, p.refresh, p.tabs[0], p.tabs[1], p.tabs[2]} {
			win.SendMessage(child, win.WM_SETFONT, uintptr(p.font), 1)
		}
		for _, font := range old {
			if font != 0 {
				win.DeleteObject(win.HGDIOBJ(font))
			}
		}
		// Keep real ListView rows for keyboard navigation and accessibility.
		// Its small image list sets a two-line row height at the monitor's DPI.
		if spacing := win.ImageList_Create(1, dp(46), win.ILC_COLOR32, 1, 1); spacing != 0 {
			old := win.HIMAGELIST(win.SendMessage(p.list, win.LVM_SETIMAGELIST, win.LVSIL_SMALL, uintptr(spacing)))
			if old != 0 {
				win.ImageList_Destroy(old)
			}
		}
	}
	p.shape(rect, dpi)

}

func panelCells(item monitorItem) [3]string {
	var marker string
	switch item.StatusKind {
	case "listening":
		marker = "●"
	case "changed":
		marker = "↻"
	case "idle", "unmatched":
		marker = "○"
	default:
		marker = "?"
	}
	return [3]string{item.Label, marker + "  " + item.State, item.Summary}
}

func watchSummary(items []monitorItem, current bool) string {
	if len(items) == 0 {
		return tr("No watched ports or directories", "尚未添加关注项")
	}
	if !current {
		return fmt.Sprintf(tr("%d watched · status unknown", "%d 项关注 · 状态未知"), len(items))
	}
	active := 0
	for _, item := range items {
		if item.StatusKind == "listening" || item.StatusKind == "changed" {
			active++
		}
	}
	return fmt.Sprintf(tr("%d watched · %d listening", "%d 项关注 · %d 项监听中"), len(items), active)
}

// Update existing cells in place to preserve the row under the mouse, keyboard
// focus and scrolling when the snapshot changes.
func (p *trayPanel) update() {
	s := p.shell
	p.all = s.view.monitorItems()
	items := p.all
	if p.scope != 0 {
		items = make([]monitorItem, 0, len(p.all))
		for _, item := range p.all {
			if p.scope == 1 && item.Port != 0 || p.scope == 2 && item.Port == 0 {
				items = append(items, item)
			}
		}
	}
	heading := watchSummary(p.all, s.lastErr == nil && !s.lastRead.IsZero())
	if len(items) == 0 {
		title, help := p.emptyCopy()
		viewSetText(p.empty, title+" · "+help)
		win.ShowWindow(p.empty, win.SW_SHOWNA)
		win.ShowWindow(p.list, win.SW_HIDE)
	} else {
		win.ShowWindow(p.empty, win.SW_HIDE)
		win.ShowWindow(p.list, win.SW_SHOWNA)
	}
	status := ""
	if s.busy && s.lastErr != nil {
		status = tr("Refreshing… · current status unknown", "正在刷新… · 当前状态未知")
	} else if s.lastErr != nil {
		status = tr("Read failed · current status unknown", "读取失败 · 当前状态未知")
	} else if s.busy {
		status = tr("Refreshing…", "正在刷新…")
	}
	if !s.lastRead.IsZero() {
		if status != "" {
			status += "  ·  "
		}
		status += tr("Last successful read ", "上次成功读取 ") + s.lastRead.Format("15:04:05")
	}
	if s.busy && win.GetFocus() == p.refresh {
		// Disabling the focused button clears keyboard focus. The selected
		// filter stays visible even when there are no rows to receive Esc.
		win.SetFocus(p.tabs[p.scope])
	}
	win.EnableWindow(p.refresh, !s.busy)
	oldItems := p.items
	p.items = items
	viewSetText(p.heading, heading)
	viewSetText(p.status, status)
	win.InvalidateRect(p.brand, nil, false)
	for i, item := range items {
		var previous [3]string
		sameTarget := i < len(oldItems) && oldItems[i].ID == item.ID
		if sameTarget {
			previous = panelCells(oldItems[i])
		}
		for col, value := range panelCells(item) {
			if sameTarget && previous[col] == value {
				continue
			}
			cell := win.LVITEM{Mask: win.LVIF_TEXT, IItem: int32(i), ISubItem: int32(col), PszText: viewUTF16(value)}
			if i >= len(oldItems) && col == 0 {
				viewSendData(p.list, win.LVM_INSERTITEM, 0, unsafe.Pointer(&cell))
			} else {
				viewSendData(p.list, win.LVM_SETITEMTEXT, uintptr(i), unsafe.Pointer(&cell))
			}
		}
	}
	for i := len(oldItems) - 1; i >= len(items); i-- {
		win.SendMessage(p.list, win.LVM_DELETEITEM, uintptr(i), 0)
	}
	win.InvalidateRect(p.list, nil, false)
}

func (p *trayPanel) handleMessage(msg *win.MSG) bool {
	if !p.visible() || msg.HWnd != p.hwnd && !win.IsChild(p.hwnd, msg.HWnd) {
		return false
	}
	if msg.Message == win.WM_KEYDOWN {
		if msg.WParam == win.VK_ESCAPE {
			p.hide()
			return true
		}
		if msg.WParam == win.VK_RETURN && msg.HWnd == p.list {
			i := int(int32(win.SendMessage(p.list, win.LVM_GETNEXTITEM, ^uintptr(0), win.LVNI_SELECTED)))
			p.openItem(i)
			return true
		}
		if msg.WParam == win.VK_LEFT || msg.WParam == win.VK_RIGHT {
			for i, tab := range p.tabs {
				if msg.HWnd == tab {
					step := 1
					if msg.WParam == win.VK_LEFT {
						step = len(p.tabs) - 1
					}
					next := (i + step) % len(p.tabs)
					p.selectScope(next)
					win.SetFocus(p.tabs[next])
					return true
				}
			}
		}
	}
	return win.IsDialogMessage(p.hwnd, msg)
}

func (p *trayPanel) selectScope(scope int) {
	if scope < 0 || scope >= len(p.tabs) || p.scope == scope {
		return
	}
	selected := int(int32(win.SendMessage(p.list, win.LVM_GETNEXTITEM, ^uintptr(0), win.LVNI_SELECTED)))
	id := ""
	if selected >= 0 && selected < len(p.items) {
		id = p.items[selected].ID
	}
	p.scope = scope
	for i, tab := range p.tabs {
		state := uintptr(win.BST_UNCHECKED)
		if scope == i {
			state = win.BST_CHECKED
		}
		win.SendMessage(tab, win.BM_SETCHECK, state, 0)
		win.InvalidateRect(tab, nil, true)
	}
	p.update()
	// Keep a selected target if it is still in this filter. Row indices
	// alone can refer to a different port or folder after a category change.
	state := win.LVITEM{StateMask: win.LVIS_SELECTED | win.LVIS_FOCUSED}
	viewSendData(p.list, win.LVM_SETITEMSTATE, ^uintptr(0), unsafe.Pointer(&state))
	for i, item := range p.items {
		if item.ID == id {
			state.State = state.StateMask
			viewSendData(p.list, win.LVM_SETITEMSTATE, uintptr(i), unsafe.Pointer(&state))
			break
		}
	}
}

func (p *trayPanel) openItem(i int) {
	if i >= 0 && i < len(p.items) {
		p.shell.show(p.items[i].ID)
	}
}

func (p *trayPanel) windowProc(hwnd win.HWND, message uint32, wParam, lParam uintptr) uintptr {
	if result, ok := p.paintMessage(hwnd, message, wParam, lParam); ok {
		return result
	}
	if result, ok := p.shell.themeMessage(hwnd, message, wParam, lParam); ok {
		return result
	}
	switch message {
	case win.WM_NCCALCSIZE:
		// Keep WS_THICKFRAME for DWM's shadow, without a native resize frame.
		return 0
	case win.WM_NCHITTEST:
		return win.HTCLIENT
	case win.WM_CTLCOLORSTATIC:
		win.SetTextColor(win.HDC(wParam), win.COLORREF(win.GetSysColor(win.COLOR_WINDOWTEXT)))
		win.SetBkColor(win.HDC(wParam), win.COLORREF(win.GetSysColor(win.COLOR_WINDOW)))
		return uintptr(win.GetSysColorBrush(win.COLOR_WINDOW))
	case win.WM_ACTIVATE:
		if uint16(wParam) == 0 && p.visible() {
			// Explorer may take focus on mouse-down and deliver NIN_SELECT
			// on mouse-up. Keep the panel visible for that one toggle.
			var cursor win.POINT
			win.GetCursorPos(&cursor)
			r := p.iconCell
			if cursor.X >= r.Left && cursor.X < r.Right && cursor.Y >= r.Top && cursor.Y < r.Bottom {
				win.SetTimer(hwnd, 1, 160, 0)
			} else {
				p.hide()
			}
		}
	case win.WM_TIMER:
		buttonState, _, _ := desktopUser32.NewProc("GetAsyncKeyState").Call(win.VK_LBUTTON)
		if wParam == 1 && int16(buttonState) >= 0 {
			win.KillTimer(hwnd, 1)
			if win.GetForegroundWindow() != hwnd {
				p.hide()
			}
		}
	case win.WM_CLOSE, win.WM_CANCELMODE:
		p.hide()
		return 0
	case win.WM_SIZE, win.WM_DPICHANGED:
		p.layout()
	case win.WM_COMMAND:
		if uint16(wParam>>16) != win.BN_CLICKED || lParam == 0 {
			break
		}
		switch win.HWND(lParam) {
		case p.tabs[0], p.tabs[1], p.tabs[2]:
			p.selectScope(int(uint16(wParam)) - panelAllID)
		case p.refresh:
			p.shell.refresh()
		case p.open:
			p.shell.show("")
			if len(p.items) == 0 {
				p.shell.view.selectMonitor("")
			}
		case p.settingsButton:
			p.hide()
			p.shell.openSettings()
		case p.exitButton:
			p.hide()
			win.PostMessage(p.shell.hwnd, win.WM_COMMAND, menuExit, 0)
		}
	case win.WM_NOTIFY:
		if lParam == 0 {
			break
		}
		var header win.NMHDR
		desktopCopy.Call(uintptr(unsafe.Pointer(&header)), lParam, unsafe.Sizeof(header))
		if header.HwndFrom == p.list && header.Code == win.NM_CUSTOMDRAW {
			return p.paintList(lParam)
		}
		if header.HwndFrom == p.list && header.Code == win.NM_CLICK {
			var click win.NMITEMACTIVATE
			desktopCopy.Call(uintptr(unsafe.Pointer(&click)), lParam, unsafe.Sizeof(click))
			p.openItem(int(click.IItem))
		}
	}
	return win.DefWindowProc(hwnd, message, wParam, lParam)
}
