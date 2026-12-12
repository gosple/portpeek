//go:build windows && portpeek_gui

package main

import (
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"
	"unsafe"

	"github.com/lxn/win"
	"golang.org/x/sys/windows"
)

const (
	viewRefreshID = 1001 + iota
	viewSearchID
	viewListID
	viewDetailID
	viewStatusID
	viewPathID
	viewCopyID
	viewWatchID
	viewMonitorID
	viewAllID
	viewSettingsID
	viewPortInputID
	viewAddPortID
	viewRemoveWatchID
	viewEvidenceID
	viewCategoryID // First of the four category filter buttons.
)

// Use a native call whose pointer argument remains live until SendMessageW
// returns. The control copies the supplied strings synchronously.
var viewSendMessage = windows.NewLazySystemDLL("user32.dll").NewProc("SendMessageW")

func viewSendData(hwnd win.HWND, message uint32, w uintptr, data unsafe.Pointer) uintptr {
	result, _, _ := viewSendMessage.Call(uintptr(hwnd), uintptr(message), w, uintptr(data))
	return result
}

func viewUTF16(s string) *uint16 {
	text, _ := windows.UTF16PtrFromString(strings.ReplaceAll(s, "\x00", "�"))
	return text
}

func viewSetText(hwnd win.HWND, text string) {
	viewSendData(hwnd, win.WM_SETTEXT, 0, unsafe.Pointer(viewUTF16(text)))
}

func viewGetText(hwnd win.HWND) string {
	n := win.SendMessage(hwnd, win.WM_GETTEXTLENGTH, 0, 0)
	buf := make([]uint16, n+1)
	viewSendData(hwnd, win.WM_GETTEXT, uintptr(len(buf)), unsafe.Pointer(&buf[0]))
	return windows.UTF16ToString(buf)
}

type desktopView struct {
	category                                      listenerCategory
	categoryTabs                                  [listenerCategoryCount]win.HWND
	parent, status, search, refresh, list, detail win.HWND
	pathLabel, path, copyPath, watchButton        win.HWND
	monitorTab, allTab, settings, portInput       win.HWND
	addPort, removeWatch, empty                   win.HWND
	detailTitle, emptyTitle, evidenceToggle       win.HWND
	evidenceOpen                                  bool
	endpointText, evidenceText                    string
	canvas                                        mainViewLayout
	dark, highContrast                            bool
	headingFont, labelFont                        win.HFONT
	rowSize                                       win.HIMAGELIST
	appIcons                                      desktopAppIconCache
	watchKey                                      string
	watched                                       []string
	ports                                         []int
	all                                           bool
	items                                         []monitorItem
	lastRead                                      time.Time
	ownerChanges                                  map[int]monitorOwnerChange
	watchErr                                      error
	onWatchChange                                 func()
	watchedCount                                  int
	font                                          win.HFONT
	dpi                                           int32
	rows                                          []snapshotRow
	groups                                        []desktopListenerGroup
	visible                                       []int // displayed index -> group or watchlist item
	selected                                      string
	loading, updating                             bool
	err                                           error
}

func newDesktopView(hwnd win.HWND, watchKey string) (*desktopView, error) {
	common := win.INITCOMMONCONTROLSEX{DwICC: win.ICC_LISTVIEW_CLASSES}
	common.DwSize = uint32(unsafe.Sizeof(common))
	if !win.InitCommonControlsEx(&common) {
		return nil, errors.New(tr("Could not initialize the Windows list controls.", "无法初始化 Windows 列表控件"))
	}

	v := &desktopView{parent: hwnd, watchKey: watchKey}
	v.readWatchSettings()
	instance := win.GetModuleHandle(nil)
	create := func(class, text string, style, extended uint32, id int) win.HWND {
		return win.CreateWindowEx(extended, viewUTF16(class), viewUTF16(text), win.WS_CHILD|win.WS_VISIBLE|style,
			0, 0, 0, 0, hwnd, win.HMENU(id), instance, nil)
	}
	v.search = create("EDIT", "", win.WS_TABSTOP|win.ES_AUTOHSCROLL, 0, viewSearchID)
	v.refresh = create("BUTTON", tr("Refresh", "刷新"), win.WS_TABSTOP|win.BS_PUSHBUTTON, 0, viewRefreshID)
	v.watchButton = create("BUTTON", "", win.WS_TABSTOP|win.BS_PUSHBUTTON, 0, viewWatchID)
	tabStyle := uint32(win.WS_TABSTOP | win.BS_RADIOBUTTON | win.BS_PUSHLIKE)
	v.monitorTab = create("BUTTON", tr("Watchlist", "关注监控"), tabStyle, 0, viewMonitorID)
	v.allTab = create("BUTTON", tr("All listeners", "全部监听"), tabStyle, 0, viewAllID)
	for i := range v.categoryTabs {
		tab := create("BUTTON", listenerCategory(i).label(), tabStyle, 0, viewCategoryID+i)
		if tab == 0 {
			return nil, errors.New(tr("Could not create the listener filters.", "无法创建监听分类控件"))
		}
		v.categoryTabs[i] = tab
	}
	v.setCategory(listenerAll)
	v.settings = create("BUTTON", tr("Settings", "设置"), win.WS_TABSTOP, 0, viewSettingsID)
	v.portInput = create("EDIT", "", win.WS_TABSTOP|win.ES_NUMBER|win.ES_AUTOHSCROLL, 0, viewPortInputID)
	v.addPort = create("BUTTON", tr("Follow port", "关注端口"), win.WS_TABSTOP, 0, viewAddPortID)
	v.removeWatch = create("BUTTON", tr("Unfollow", "取消关注"), win.WS_TABSTOP, 0, viewRemoveWatchID)
	v.detailTitle = create("STATIC", "", win.SS_NOPREFIX|win.SS_CENTERIMAGE|win.SS_ENDELLIPSIS, 0, 0)
	v.evidenceToggle = create("BUTTON", tr("Show evidence", "查看依据"), win.WS_TABSTOP, 0, viewEvidenceID)
	v.emptyTitle = create("STATIC", "", win.SS_NOPREFIX|win.SS_CENTER|win.SS_CENTERIMAGE, 0, 0)
	v.status = create("STATIC", "", win.SS_NOPREFIX|win.SS_CENTERIMAGE, 0, viewStatusID)
	v.list = create("SysListView32", tr("Projects and ports", "项目与端口"), win.WS_TABSTOP|win.LVS_REPORT|win.LVS_SINGLESEL|win.LVS_SHOWSELALWAYS|win.LVS_NOCOLUMNHEADER|win.LVS_SHAREIMAGELISTS,
		0, viewListID)
	v.empty = create("STATIC", "", win.SS_CENTER|win.SS_NOPREFIX, 0, 0)
	v.pathLabel = create("STATIC", tr("Full path", "完整路径"), win.SS_CENTERIMAGE, 0, 0)
	v.path = create("EDIT", "", win.WS_TABSTOP|win.ES_READONLY|win.ES_AUTOHSCROLL, 0, viewPathID)
	v.copyPath = create("BUTTON", tr("Copy path", "复制路径"), win.WS_TABSTOP|win.BS_PUSHBUTTON, 0, viewCopyID)
	v.detail = create("EDIT", "", win.WS_TABSTOP|win.ES_MULTILINE|win.ES_READONLY|win.ES_AUTOVSCROLL|win.WS_VSCROLL,
		0, viewDetailID)
	if v.search == 0 || v.refresh == 0 || v.status == 0 || v.list == 0 || v.detail == 0 ||
		v.pathLabel == 0 || v.path == 0 || v.copyPath == 0 || v.watchButton == 0 || v.empty == 0 ||
		v.monitorTab == 0 || v.allTab == 0 || v.settings == 0 || v.portInput == 0 || v.addPort == 0 || v.removeWatch == 0 || v.evidenceToggle == 0 || v.detailTitle == 0 || v.emptyTitle == 0 {
		return nil, errors.New(tr("Could not create the port list controls.", "无法创建端口列表窗口控件"))
	}
	win.EnableWindow(v.copyPath, false)
	win.SendMessage(v.portInput, win.EM_SETLIMITTEXT, 5, 0)
	viewSendData(v.portInput, win.EM_SETCUEBANNER, 1, unsafe.Pointer(viewUTF16(tr("Port, e.g. 3000", "端口号，如 3000"))))
	win.SendMessage(v.search, win.EM_SETLIMITTEXT, 1024, 0)
	viewSendData(v.search, win.EM_SETCUEBANNER, 1, unsafe.Pointer(viewUTF16(tr("Port, address, name or path", "搜索端口、地址、名称或路径"))))
	win.SetWindowTheme(v.list, viewUTF16("Explorer"), nil)
	win.SendMessage(v.list, win.LVM_SETEXTENDEDLISTVIEWSTYLE, 0, win.LVS_EX_FULLROWSELECT|win.LVS_EX_DOUBLEBUFFER|win.LVS_EX_LABELTIP)
	for i, title := range []string{
		tr("Project or source", "项目或来源"), tr("Port", "端口"),
		tr("Listening address", "监听地址"), tr("Process / PID", "进程 / PID"),
	} {
		column := win.LVCOLUMN{Mask: win.LVCF_TEXT | win.LVCF_WIDTH | win.LVCF_SUBITEM, Cx: 120, ISubItem: int32(i), PszText: viewUTF16(title)}
		if int32(viewSendData(v.list, win.LVM_INSERTCOLUMN, uintptr(i), unsafe.Pointer(&column))) == -1 {
			return nil, errors.New(tr("Could not create the port list columns.", "无法创建端口列表的列"))
		}
	}
	v.switchPage(false, "")
	return v, nil
}

func desktopProjectPath(row snapshotRow) string {
	if row.ProjectPath != "" {
		return row.ProjectPath
	}
	if row.ProjectKind == "" && filepath.IsAbs(row.ProjectHint) {
		return row.ProjectHint
	}
	return ""
}

func viewOwner(row snapshotRow) string {
	name := row.Name
	if name == "" {
		name = tr("Unknown process", "进程名未知")
	}
	pid := tr("unknown", "未知")
	if row.PID >= 0 {
		pid = strconv.Itoa(row.PID)
	}
	return name + " / " + pid
}

func (v *desktopView) setSnapshot(rows []snapshotRow, err error, loading bool) {
	previousErr := v.err
	v.loading = loading
	win.EnableWindow(v.refresh, !loading)
	if loading {
		v.updateStatus()
		return
	}
	v.err = err
	if err != nil && previousErr != nil && err.Error() == previousErr.Error() {
		v.updateStatus()
		return
	}
	if err == nil {
		v.recordOwnerChanges(rows)
		// The same rows may resolve an unknown watch or retire an owner-change
		// marker. Preserve the reading position when the displayed items agree.
		if previousErr == nil && reflect.DeepEqual(v.rows, rows) && (v.all || slices.Equal(v.items, v.monitorItems())) {
			v.updateStatus()
			return
		}
		v.rows = rows
	}
	v.rebuild(v.selected)
}

func (v *desktopView) updateStatus() {
	var status string
	switch {
	case v.loading && v.lastRead.IsZero():
		status = tr("Reading local TCP listeners…", "正在读取本机 TCP 监听…")
	case v.err != nil:
		status = tr("Refresh failed.", "读取失败。")
		if len(v.rows) > 0 {
			status += tr(" Showing previous results.", "列表保留上次查询结果。")
		}
	case !v.all:
		var counts []string
		if n := len(v.ports); n > 0 {
			counts = append(counts, fmt.Sprintf(tr("Watched ports %d", "关注端口 %d 个"), n))
		}
		if n := len(v.watched); n > 0 {
			counts = append(counts, fmt.Sprintf(tr("Watched folders %d", "关注目录 %d 个"), n))
		}
		status = strings.Join(counts, "   ·   ")
	case len(v.rows) == 0:
		status = tr("No TCP listeners visible to this user.", "当前用户没有可见的 TCP 监听。")
	case strings.TrimSpace(viewGetText(v.search)) != "":
		matches := 0
		for _, g := range v.groups {
			matches += len(g.matches)
		}
		status = fmt.Sprintf(tr("%d matching listeners in %d groups", "匹配 %d 条监听，分为 %d 组"), matches, len(v.groups))
	case v.category != listenerAll:
		count := 0
		for _, g := range v.groups {
			count += len(g.Members)
		}
		status = fmt.Sprintf(tr("%d listeners in %d groups", "%d 条监听，分为 %d 组"), count, len(v.groups))
	case len(v.groups) < len(v.rows):
		status = fmt.Sprintf(tr("%d listeners in %d groups", "%d 条监听，分为 %d 组"), len(v.rows), len(v.groups))
	default:
		status = fmt.Sprintf(tr("TCP listeners %d", "共 %d 条监听"), len(v.rows))
	}
	if v.watchErr != nil {
		status += tr("   Could not read followed items.", "   关注项读取失败。")
	} else if v.all && v.category == listenerAll && v.err == nil && v.watchedCount > 0 && strings.TrimSpace(viewGetText(v.search)) == "" {
		status += fmt.Sprintf(tr("   ·   In watched folders %d", "   ·   关注目录内 %d 条"), v.watchedCount)
	}
	if !v.lastRead.IsZero() {
		if status != "" {
			status += "   ·   "
		}
		if v.loading {
			status += tr("Refreshing…", "刷新中…")
		} else {
			label := tr("Updated ", "更新于 ")
			if v.err != nil {
				label = tr("Last successful read ", "上次成功读取 ")
			}
			status += label + v.lastRead.Format("15:04:05")
		}
	}
	if viewGetText(v.status) != status {
		viewSetText(v.status, status)
	}
}

func showViewControl(hwnd win.HWND, visible bool) {
	if (uint32(win.GetWindowLong(hwnd, win.GWL_STYLE))&win.WS_VISIBLE != 0) == visible {
		return
	}
	if visible {
		win.ShowWindow(hwnd, win.SW_SHOWNA)
	} else {
		win.ShowWindow(hwnd, win.SW_HIDE)
	}
}

func (v *desktopView) switchPage(all bool, preferred string) {
	if all != v.all {
		// Showing controls and resizing report columns can paint synchronously.
		// Hold the whole page until the new rows and details have their final
		// bounds. WM_SETREDRAW(TRUE) would also show a previously hidden window.
		if win.IsWindowVisible(v.parent) {
			win.SendMessage(v.parent, win.WM_SETREDRAW, 0, 0)
			defer func() {
				win.SendMessage(v.parent, win.WM_SETREDRAW, 1, 0)
				win.RedrawWindow(v.parent, nil, 0, win.RDW_INVALIDATE|win.RDW_ERASE|win.RDW_FRAME|win.RDW_ALLCHILDREN)
			}()
		}
		// Synchronous notifications and paints must not use the previous page's
		// displayed indices against the new page's data.
		v.visible = v.visible[:0]
	}
	v.all = all
	active, inactive := v.monitorTab, v.allTab
	titles := []string{tr("Followed item", "关注项"), tr("Status", "状态"), tr("Listener / process", "监听与占用者"), ""}
	if all {
		active, inactive = v.allTab, v.monitorTab
		titles = []string{tr("Project or source", "项目或来源"), tr("Port", "端口"), tr("Listening address", "监听地址"), tr("Process / PID", "进程 / PID")}
	}
	win.SendMessage(inactive, win.BM_SETCHECK, uintptr(win.BST_UNCHECKED), 0)
	win.SendMessage(active, win.BM_SETCHECK, uintptr(win.BST_CHECKED), 0)
	for i, title := range titles {
		column := win.LVCOLUMN{Mask: win.LVCF_TEXT, PszText: viewUTF16(title)}
		viewSendData(v.list, win.LVM_SETCOLUMN, uintptr(i), unsafe.Pointer(&column))
	}
	showViewControl(v.search, all)
	for _, tab := range v.categoryTabs {
		showViewControl(tab, all)
	}
	for _, control := range []win.HWND{v.portInput, v.addPort} {
		showViewControl(control, !all)
	}
	v.updateWatchButton()
	v.rebuild(preferred)
}

func (v *desktopView) setCategory(category listenerCategory) {
	v.category = category
	for i, tab := range v.categoryTabs {
		state := uintptr(win.BST_UNCHECKED)
		if listenerCategory(i) == category {
			state = win.BST_CHECKED
		}
		win.SendMessage(tab, win.BM_SETCHECK, state, 0)
	}
}

func (v *desktopView) groupSummary(g desktopListenerGroup) string {
	if v.category != listenerAll {
		return g.Summary
	}
	return g.Category.label() + "   ·   " + g.Summary
}

func (v *desktopView) insertRow(index int, columns []string) bool {
	at := len(v.visible)
	item := win.LVITEM{Mask: win.LVIF_TEXT, IItem: int32(at), PszText: viewUTF16(columns[0])}
	if int32(viewSendData(v.list, win.LVM_INSERTITEM, 0, unsafe.Pointer(&item))) == -1 {
		return false
	}
	for col := 1; col < len(columns); col++ {
		item.ISubItem = int32(col)
		item.PszText = viewUTF16(columns[col])
		viewSendData(v.list, win.LVM_SETITEMTEXT, uintptr(at), unsafe.Pointer(&item))
	}
	v.visible = append(v.visible, index)
	return true
}

func (v *desktopView) rebuild(preferred string) {
	term := strings.ToLower(strings.TrimSpace(viewGetText(v.search)))
	// Preserve the viewport independently of the selected row across updates.
	top := int(win.SendMessage(v.list, win.LVM_GETTOPINDEX, 0, 0))
	topID := ""
	if top >= 0 && top < len(v.visible) && preferred != "" && preferred == v.selected {
		old := v.visible[top]
		if v.all && old < len(v.groups) {
			topID = v.groups[old].ID
		} else if !v.all && old < len(v.items) {
			topID = v.items[old].ID
		}
	}
	v.updating = true
	win.SendMessage(v.list, win.WM_SETREDRAW, 0, 0)
	win.SendMessage(v.list, win.LVM_DELETEALLITEMS, 0, 0)
	v.visible = v.visible[:0]
	selected := 0
	restoreTop := -1
	if !v.all {
		v.items = v.monitorItems()
		for i, item := range v.items {
			if !v.insertRow(i, []string{item.Label, item.State, item.Summary}) {
				continue
			}
			if item.ID == preferred {
				selected = len(v.visible) - 1
			}
			if item.ID == topID {
				restoreTop = len(v.visible) - 1
			}
		}
	} else {
		v.groups = groupListeners(v.rows, v.watched, v.ports, term)
		if v.category != listenerAll {
			v.groups = slices.DeleteFunc(v.groups, func(g desktopListenerGroup) bool { return g.Category != v.category })
		}
		v.watchedCount = 0
		for _, row := range v.rows {
			if watchedDirectory(row, v.watched) {
				v.watchedCount++
			}
		}
		for i, g := range v.groups {
			title := g.Title
			if g.Followed {
				title = "★ " + title
			}
			if !v.insertRow(i, []string{title, strings.TrimPrefix(g.PortLabel, "TCP "), v.groupSummary(g)}) {
				continue
			}
			if preferred != "" && g.contains(v.rows, preferred) {
				selected = len(v.visible) - 1
			}
			if g.ID == topID {
				restoreTop = len(v.visible) - 1
			}
		}
	}
	if len(v.visible) > 0 {
		v.selectIndex(selected)
	}
	v.updating = false
	win.SendMessage(v.list, win.WM_SETREDRAW, 1, 0)
	win.InvalidateRect(v.list, nil, true)
	v.updateStatus()
	v.updateDetail(true) // Lays out the list and details together.
	if restoreTop >= 0 {
		win.SendMessage(v.list, win.LVM_ENSUREVISIBLE, uintptr(restoreTop), 0)
		var bounds win.RECT
		if viewSendData(v.list, win.LVM_GETITEMRECT, uintptr(restoreTop), unsafe.Pointer(&bounds)) != 0 {
			win.SendMessage(v.list, win.LVM_SCROLL, 0, uintptr(bounds.Top))
		}
	}
}

func (v *desktopView) selectIndex(i int) {
	state := win.LVITEM{StateMask: win.LVIS_SELECTED | win.LVIS_FOCUSED, State: win.LVIS_SELECTED | win.LVIS_FOCUSED}
	viewSendData(v.list, win.LVM_SETITEMSTATE, uintptr(i), unsafe.Pointer(&state))
	win.SendMessage(v.list, win.LVM_ENSUREVISIBLE, uintptr(i), 0)
}

func (v *desktopView) selectID(id string) {
	if !v.all {
		v.switchPage(true, id)
	}
	for i, index := range v.visible {
		if v.groups[index].contains(v.rows, id) {
			v.selectIndex(i)
			return
		}
	}
	// A tray selection may refer to a row hidden by the current search.
	for _, row := range v.rows {
		if row.ID == id {
			v.updating = true
			if v.category != listenerAll && v.category != groupCategory(row) {
				v.setCategory(listenerAll)
			}
			viewSetText(v.search, "")
			v.updating = false
			v.rebuild(id)
			return
		}
	}
}

func (v *desktopView) selectMonitor(id string) {
	v.switchPage(false, id)
	win.SetFocus(v.list)
}

func (v *desktopView) handleKey(msg *win.MSG) bool {
	if msg.Message != win.WM_KEYDOWN || (msg.HWnd != v.parent && !win.IsChild(v.parent, msg.HWnd)) {
		return false
	}
	switch {
	case msg.WParam == win.VK_RETURN && msg.HWnd == v.portInput:
		v.addTypedPort()
	case v.all && (msg.WParam == win.VK_LEFT || msg.WParam == win.VK_RIGHT):
		for i, tab := range v.categoryTabs {
			if msg.HWnd != tab {
				continue
			}
			step := 1
			if msg.WParam == win.VK_LEFT {
				step = len(v.categoryTabs) - 1
			}
			next := (i + step) % len(v.categoryTabs)
			v.setCategory(listenerCategory(next))
			v.rebuild(v.selected)
			win.SetFocus(v.categoryTabs[next])
			return true
		}
		return false
	case msg.WParam == 'F' && win.GetKeyState(win.VK_CONTROL) < 0:
		v.setCategory(listenerAll)
		v.switchPage(true, "")
		win.SetFocus(v.search)
		win.SendMessage(v.search, win.EM_SETSEL, 0, ^uintptr(0))
	default:
		return false
	}
	return true
}

func (v *desktopView) addTypedPort() {
	port, ok := parseMonitorPort(viewGetText(v.portInput))
	if !ok {
		win.MessageBox(v.parent, viewUTF16(tr("Enter a TCP port from 1 to 65535.", "请输入 1 到 65535 之间的 TCP 端口号。")), viewUTF16("PortPeek"), win.MB_OK|win.MB_ICONINFORMATION)
		win.SetFocus(v.portInput)
		return
	}
	if v.setPortWatched(port, true) {
		viewSetText(v.portInput, "")
		v.selectMonitor(portMonitorID(port))
		win.SetFocus(v.portInput)
	}
}

func (v *desktopView) command(wParam, lParam uintptr) {
	if win.HWND(lParam) == v.search || win.HWND(lParam) == v.portInput {
		code := uint16(wParam >> 16)
		if code == win.EN_SETFOCUS || code == win.EN_KILLFOCUS {
			win.InvalidateRect(v.parent, &v.canvas.field, true)
		}
	}
	if uint16(wParam>>16) == win.BN_CLICKED {
		if id := int(uint16(wParam)) - viewCategoryID; id >= 0 && id < len(v.categoryTabs) && win.HWND(lParam) == v.categoryTabs[id] {
			v.setCategory(listenerCategory(id))
			v.rebuild(v.selected)
			return
		}
		switch uint16(wParam) {
		case viewMonitorID:
			if v.all {
				v.switchPage(false, "")
			}
			if len(v.items) == 0 {
				win.SetFocus(v.portInput)
			} else {
				win.SetFocus(v.list)
			}
			return
		case viewAllID:
			if !v.all {
				v.switchPage(true, "")
			}
			win.SetFocus(v.search)
			return
		case viewAddPortID:
			v.addTypedPort()
			return
		case viewRemoveWatchID:
			v.removeSelectedMonitor()
			return
		case viewEvidenceID:
			v.setEvidenceOpen(!v.evidenceOpen)
			return
		}
	}
	if uint16(wParam) == viewWatchID && uint16(wParam>>16) == win.BN_CLICKED && win.HWND(lParam) == v.watchButton {
		v.manageWatchedDirectories()
		return
	}
	if uint16(wParam) == viewCopyID && uint16(wParam>>16) == win.BN_CLICKED && win.HWND(lParam) == v.copyPath {
		win.SendMessage(v.path, win.EM_SETSEL, 0, ^uintptr(0))
		win.SendMessage(v.path, win.WM_COPY, 0, 0)
		return
	}
	if !v.updating && uint16(wParam) == viewSearchID && uint16(wParam>>16) == win.EN_CHANGE && win.HWND(lParam) == v.search {
		if strings.TrimSpace(viewGetText(v.search)) != "" {
			v.rebuild("")
		} else {
			v.rebuild(v.selected)
		}
	}
}

func (v *desktopView) notify(lParam uintptr) uintptr {
	if v.updating || lParam == 0 {
		return 0
	}
	var header win.NMHDR
	desktopCopy.Call(uintptr(unsafe.Pointer(&header)), lParam, unsafe.Sizeof(header))
	if header.HwndFrom != v.list {
		return 0
	}
	if header.Code == win.NM_CUSTOMDRAW {
		return v.drawList(lParam)
	}
	if header.Code == win.NM_RCLICK {
		var click win.NMITEMACTIVATE
		desktopCopy.Call(uintptr(unsafe.Pointer(&click)), lParam, unsafe.Sizeof(click))
		point := click.PtAction
		if win.ClientToScreen(v.list, &point) {
			v.showRowWatchMenu(point)
		}
		return 1 // Suppress the second, default WM_CONTEXTMENU for this click.
	}
	if header.Code == win.LVN_ITEMCHANGED {
		v.updateDetail(false)
		// An item notification can invalidate only the native subitems. Our
		// selection background and status marker span the full viewport.
		win.InvalidateRect(v.list, nil, false)
	}
	if header.Code == win.NM_SETFOCUS || header.Code == win.NM_KILLFOCUS {
		win.InvalidateRect(v.list, nil, false)
	}
	return 0
}

func (v *desktopView) updateDetail(force bool) {
	i := int32(win.SendMessage(v.list, win.LVM_GETNEXTITEM, ^uintptr(0), win.LVNI_SELECTED))
	summary, evidence, id, path := "", "", "", ""
	title := tr("Listener details", "监听详情")
	if i >= 0 && int(i) < len(v.visible) {
		if !v.all {
			item := v.items[v.visible[i]]
			id, path, summary, evidence = item.ID, item.Path, item.Endpoints, item.Evidence
			title = item.Label + tr(" details", " 详情")
			if summary == "" {
				summary = item.State + "    " + item.Summary
			}
		} else {
			g := v.groups[v.visible[i]]
			id, title, path = g.ID, g.Title, g.Path
			summary, evidence = g.details(v.rows)
		}
	}
	v.presentDetail(id, title, path, summary, evidence, force)
}
