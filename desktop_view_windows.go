//go:build windows && portpeek_gui

package main

import (
	"errors"
	"fmt"
	"net"
	"path/filepath"
	"strconv"
	"strings"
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
	parent, status, search, refresh, list, detail win.HWND
	pathLabel, path, copyPath, watchButton        win.HWND
	watchKey                                      string
	watched                                       []string
	watchErr                                      error
	watchedCount                                  int
	font                                          win.HFONT
	dpi                                           int32
	rows                                          []snapshotRow
	visible                                       []int // displayed index -> snapshot index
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

	dirs, watchErr := readWatchedDirectories(watchKey)
	v := &desktopView{parent: hwnd, watchKey: watchKey, watched: dirs, watchErr: watchErr}
	instance := win.GetModuleHandle(nil)
	create := func(class, text string, style, extended uint32, id int) win.HWND {
		return win.CreateWindowEx(extended, viewUTF16(class), viewUTF16(text), win.WS_CHILD|win.WS_VISIBLE|style,
			0, 0, 0, 0, hwnd, win.HMENU(id), instance, nil)
	}
	v.search = create("EDIT", "", win.WS_TABSTOP|win.ES_AUTOHSCROLL, win.WS_EX_CLIENTEDGE, viewSearchID)
	v.refresh = create("BUTTON", tr("Refresh", "刷新"), win.WS_TABSTOP|win.BS_PUSHBUTTON, 0, viewRefreshID)
	v.watchButton = create("BUTTON", "", win.WS_TABSTOP|win.BS_PUSHBUTTON, 0, viewWatchID)
	v.status = create("STATIC", "", win.SS_NOPREFIX|win.SS_CENTERIMAGE, 0, viewStatusID)
	v.list = create("SysListView32", tr("Projects and ports", "项目与端口"), win.WS_TABSTOP|win.LVS_REPORT|win.LVS_SINGLESEL|win.LVS_SHOWSELALWAYS,
		win.WS_EX_CLIENTEDGE, viewListID)
	v.pathLabel = create("STATIC", tr("Full path", "完整路径"), win.SS_CENTERIMAGE, 0, 0)
	v.path = create("EDIT", "", win.WS_TABSTOP|win.ES_READONLY|win.ES_AUTOHSCROLL, win.WS_EX_CLIENTEDGE, viewPathID)
	v.copyPath = create("BUTTON", tr("Copy path", "复制路径"), win.WS_TABSTOP|win.BS_PUSHBUTTON, 0, viewCopyID)
	v.detail = create("EDIT", "", win.WS_TABSTOP|win.ES_MULTILINE|win.ES_READONLY|win.ES_AUTOVSCROLL|win.WS_VSCROLL,
		win.WS_EX_CLIENTEDGE, viewDetailID)
	if v.search == 0 || v.refresh == 0 || v.status == 0 || v.list == 0 || v.detail == 0 ||
		v.pathLabel == 0 || v.path == 0 || v.copyPath == 0 || v.watchButton == 0 {
		return nil, errors.New(tr("Could not create the port list controls.", "无法创建端口列表窗口控件"))
	}
	v.updateWatchButton()
	win.EnableWindow(v.copyPath, false)
	win.SendMessage(v.search, win.EM_SETLIMITTEXT, 1024, 0)
	viewSendData(v.search, win.EM_SETCUEBANNER, 1, unsafe.Pointer(viewUTF16(tr("Project, port, address or process", "搜索所有项目、端口、地址或进程"))))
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
	v.resize()
	return v, nil
}

func (v *desktopView) updateFont(dpi int32) {
	if dpi == v.dpi {
		return
	}
	v.dpi = dpi
	lf := win.LOGFONT{LfHeight: -(14*dpi + 48) / 96, LfWeight: win.FW_NORMAL, LfCharSet: win.DEFAULT_CHARSET}
	copy(lf.LfFaceName[:], []uint16{'S', 'e', 'g', 'o', 'e', ' ', 'U', 'I'})
	font := win.CreateFontIndirect(&lf)
	if font == 0 {
		return
	}
	for _, child := range []win.HWND{v.status, v.search, v.refresh, v.list, v.detail, v.pathLabel, v.path, v.copyPath, v.watchButton} {
		win.SendMessage(child, win.WM_SETFONT, uintptr(font), 1)
	}
	if v.font != 0 {
		win.DeleteObject(win.HGDIOBJ(v.font))
	}
	v.font = font
}

func (v *desktopView) destroy() {
	if v.font != 0 {
		stock := win.GetStockObject(win.DEFAULT_GUI_FONT)
		for _, child := range []win.HWND{v.status, v.search, v.refresh, v.list, v.detail, v.pathLabel, v.path, v.copyPath, v.watchButton} {
			win.SendMessage(child, win.WM_SETFONT, uintptr(stock), 0)
		}
		win.DeleteObject(win.HGDIOBJ(v.font))
		v.font = 0
	}
}

func (v *desktopView) resize() {
	var rect win.RECT
	if !win.GetClientRect(v.parent, &rect) || rect.Right <= 0 || rect.Bottom <= 0 {
		return
	}
	dpi := int32(win.GetDpiForWindow(v.parent))
	if dpi == 0 {
		dpi = 96
	}
	v.updateFont(dpi)
	dp := func(n int32) int32 { return (n*dpi + 48) / 96 }
	pad, gap, toolbar := dp(14), dp(8), dp(30)
	width := max(1, rect.Right-2*pad)
	button := dp(82)
	watchWidth := dp(176)
	win.MoveWindow(v.search, pad, pad, max(1, width-button-watchWidth-2*gap), toolbar, true)
	win.MoveWindow(v.watchButton, rect.Right-pad-button-gap-watchWidth, pad, watchWidth, toolbar, true)
	win.MoveWindow(v.refresh, rect.Right-pad-button, pad, button, toolbar, true)
	statusTop := pad + toolbar + gap
	win.MoveWindow(v.status, pad, statusTop, width, dp(23), true)
	tableTop := statusTop + dp(23) + dp(4)
	detailHeight := min(dp(125), max(dp(62), (rect.Bottom-tableTop)/4))
	tableHeight := max(1, rect.Bottom-tableTop-2*gap-toolbar-detailHeight-pad)
	win.MoveWindow(v.list, pad, tableTop, width, tableHeight, true)
	pathTop := tableTop + tableHeight + gap
	labelWidth := dp(64)
	win.MoveWindow(v.pathLabel, pad, pathTop, labelWidth, toolbar, true)
	win.MoveWindow(v.path, pad+labelWidth, pathTop, max(1, width-labelWidth-gap-button), toolbar, true)
	win.MoveWindow(v.copyPath, rect.Right-pad-button, pathTop, button, toolbar, true)
	win.MoveWindow(v.detail, pad, pathTop+toolbar+gap, width, detailHeight, true)
	portWidth := dp(70)
	addrWidth := max(dp(128), min(dp(194), width/5))
	pathWidth := max(dp(160), min(dp(320), width*2/5))
	processWidth := max(dp(115), width-pathWidth-portWidth-addrWidth-dp(21))
	for i, w := range []int32{pathWidth, portWidth, addrWidth, processWidth} {
		win.SendMessage(v.list, win.LVM_SETCOLUMNWIDTH, uintptr(i), uintptr(w))
	}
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

func desktopProjectLabel(row snapshotRow) string {
	if row.ProjectLabel != "" {
		switch row.ProjectKind {
		case "workspace":
			return row.ProjectLabel + tr(" · Repository, subproject unknown", " · 仓库，子项目未知")
		case "script":
			return row.ProjectLabel + tr(" · Launch file directory", " · 启动文件目录")
		case "directory":
			return row.ProjectLabel + tr(" · Working directory", " · 工作目录")
		case "application":
			return row.ProjectLabel + tr(" · Application", " · 应用程序")
		case "executable":
			return row.ProjectLabel + tr(" · Executable, project unknown", " · 程序文件，项目未知")
		default:
			return row.ProjectLabel
		}
	}
	if row.ProjectHint != "" {
		return row.ProjectHint
	}
	return tr("Unknown project", "项目未知")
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
	v.err, v.loading = err, loading
	win.EnableWindow(v.refresh, !loading)
	if err == nil && !loading {
		v.rows = rows
		v.rebuild(v.selected)
		return
	}
	v.updateStatus()
	v.updateDetail(true)
}

func (v *desktopView) updateStatus() {
	var status string
	switch {
	case v.loading:
		status = tr("Reading local TCP listeners…", "正在读取本机 TCP 监听…")
	case v.err != nil:
		status = tr("Refresh failed.", "读取失败。")
		if len(v.rows) > 0 {
			status += tr(" Showing previous results.", "列表保留上次查询结果。")
		}
		status += " " + v.err.Error()
	case len(v.rows) == 0:
		status = tr("No TCP listeners visible to this user.", "当前用户没有可见的 TCP 监听。")
	case len(v.visible) != len(v.rows):
		status = fmt.Sprintf(tr("Listeners   Showing %d of %d", "项目与端口   匹配 %d 条，共 %d 条"), len(v.visible), len(v.rows))
	default:
		status = fmt.Sprintf(tr("Listeners   Total: %d", "项目与端口   共 %d 条监听"), len(v.rows))
	}
	if v.watchErr != nil {
		status += tr("   Could not read followed directories.", "   关注目录读取失败。")
	} else if !v.loading && v.err == nil && len(v.watched) > 0 {
		if v.watchedCount == 0 {
			status += tr("   No listeners in followed directories.", "   本次未发现能归到关注目录的监听。")
		} else {
			status += fmt.Sprintf(tr("   In followed directories: %d", "   关注目录下共 %d 条监听"), v.watchedCount)
		}
	}
	viewSetText(v.status, status)
}

func (v *desktopView) rebuild(preferred string) {
	term := strings.ToLower(strings.TrimSpace(viewGetText(v.search)))
	v.updating = true
	win.SendMessage(v.list, win.WM_SETREDRAW, 0, 0)
	win.SendMessage(v.list, win.LVM_DELETEALLITEMS, 0, 0)
	v.visible = v.visible[:0]
	selected := 0
	groups := desktopRowGroups(v.rows, v.watched)
	v.watchedCount = len(groups[0])
	for rank, indexes := range groups {
		for _, i := range indexes {
			row := v.rows[i]
			project := desktopSourceLabel(row)
			if rank == 0 {
				project = "★ " + project
			}
			columns := []string{project, strconv.Itoa(row.Port), row.Address, viewOwner(row)}
			if term != "" && !strings.Contains(strings.ToLower(strings.Join(columns, " ")+" "+desktopProjectPath(row)), term) {
				continue
			}
			idx := len(v.visible)
			item := win.LVITEM{Mask: win.LVIF_TEXT, IItem: int32(idx), PszText: viewUTF16(columns[0])}
			if int32(viewSendData(v.list, win.LVM_INSERTITEM, 0, unsafe.Pointer(&item))) == -1 {
				continue
			}
			for col := 1; col < len(columns); col++ {
				item.ISubItem = int32(col)
				item.PszText = viewUTF16(columns[col])
				viewSendData(v.list, win.LVM_SETITEMTEXT, uintptr(idx), unsafe.Pointer(&item))
			}
			v.visible = append(v.visible, i)
			if row.ID == preferred {
				selected = idx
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
	v.updateDetail(true)
}

func (v *desktopView) selectIndex(i int) {
	state := win.LVITEM{StateMask: win.LVIS_SELECTED | win.LVIS_FOCUSED, State: win.LVIS_SELECTED | win.LVIS_FOCUSED}
	viewSendData(v.list, win.LVM_SETITEMSTATE, uintptr(i), unsafe.Pointer(&state))
	win.SendMessage(v.list, win.LVM_ENSUREVISIBLE, uintptr(i), 0)
}

func (v *desktopView) selectID(id string) {
	for i, index := range v.visible {
		if v.rows[index].ID == id {
			v.selectIndex(i)
			return
		}
	}
	// A tray selection may refer to a row hidden by the current search.
	for _, row := range v.rows {
		if row.ID == id {
			v.updating = true
			viewSetText(v.search, "")
			v.updating = false
			v.rebuild(id)
			return
		}
	}
}

func (v *desktopView) command(wParam, lParam uintptr) {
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
		v.rebuild(v.selected)
	}
}

func (v *desktopView) notify(lParam uintptr) uintptr {
	if v.updating || lParam == 0 {
		return 0
	}
	var header win.NMHDR
	desktopCopy.Call(uintptr(unsafe.Pointer(&header)), lParam, unsafe.Sizeof(header))
	if header.HwndFrom == v.list && header.Code == win.NM_RCLICK {
		var click win.NMITEMACTIVATE
		desktopCopy.Call(uintptr(unsafe.Pointer(&click)), lParam, unsafe.Sizeof(click))
		point := click.PtAction
		if win.ClientToScreen(v.list, &point) {
			v.showRowWatchMenu(point)
		}
		return 1 // Suppress the second, default WM_CONTEXTMENU for this click.
	}
	v.updateDetail(false)
	return 0
}

func (v *desktopView) updateDetail(force bool) {
	i := int32(win.SendMessage(v.list, win.LVM_GETNEXTITEM, ^uintptr(0), win.LVNI_SELECTED))
	text, id, path := "", "", ""
	if i >= 0 && int(i) < len(v.visible) {
		row := v.rows[v.visible[i]]
		id = row.ID
		if !force && id == v.selected {
			return
		}
		path = desktopProjectPath(row)
		endpoint := net.JoinHostPort(row.Address, strconv.Itoa(row.Port))
		text = endpoint + "    " + viewOwner(row) + "\r\n" + strings.Join(row.Evidence, "\r\n")
	} else if !force && v.selected == "" {
		return
	}
	if v.err != nil {
		text = tr("Could not read the listener list: ", "读取监听列表失败。") + v.err.Error() + "\r\n" + text
	}
	v.selected = id
	viewSetText(v.path, path)
	win.EnableWindow(v.copyPath, path != "")
	viewSetText(v.detail, text)
}
