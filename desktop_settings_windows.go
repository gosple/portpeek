//go:build windows && portpeek_gui

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"
	"unsafe"

	"github.com/lxn/win"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const preferencesValue = "DesktopPreferences"
const manualRefresh = -1

var refreshChoices = []int{5, 10, 30, 60, 300, manualRefresh}
var themeChoices = []string{"system", "light", "dark"}
var languageChoices = []string{"system", "zh-CN", "en"}

type desktopPreferences struct {
	RefreshSeconds int    `json:"refreshSeconds"`
	Theme          string `json:"theme"`
	Language       string `json:"language"`
}

func (p desktopPreferences) normalized() desktopPreferences {
	if !slices.Contains(refreshChoices, p.RefreshSeconds) {
		p.RefreshSeconds = 60
	}
	if !slices.Contains(themeChoices, p.Theme) {
		p.Theme = "system"
	}
	if !slices.Contains(languageChoices, p.Language) {
		p.Language = "system"
	}
	return p
}

func readDesktopPreferences(path string) (desktopPreferences, error) {
	var p desktopPreferences
	key, err := registry.OpenKey(registry.CURRENT_USER, path, registry.QUERY_VALUE)
	if err == nil {
		defer key.Close()
		var raw string
		raw, _, err = key.GetStringValue(preferencesValue)
		if err == nil {
			err = json.Unmarshal([]byte(raw), &p)
		}
	}
	if errors.Is(err, registry.ErrNotExist) {
		err = nil
	}
	return p.normalized(), err
}

func saveDesktopPreferences(path string, p desktopPreferences) error {
	data, err := json.Marshal(p.normalized())
	if err != nil {
		return err
	}
	key, _, err := registry.CreateKey(registry.CURRENT_USER, path, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer key.Close()
	return key.SetStringValue(preferencesValue, string(data))
}

func (s *desktopShell) initSettings() {
	s.settings, _ = readDesktopPreferences(s.watchKey)
	if os.Getenv("PORTPEEK_LANG") == "" && s.settings.Language != "system" {
		uiLanguage = s.settings.Language
	}
}

func (s *desktopShell) refreshInterval() time.Duration {
	return time.Duration(s.settings.normalized().RefreshSeconds) * time.Second
}

type preferencesDialog struct {
	shell                     *desktopShell
	hwnd                      win.HWND
	combos                    [3]win.HWND
	labels                    [3]win.HWND
	heading, version          win.HWND
	sections                  [2]win.HWND
	hint, save, cancel, about win.HWND
	fonts                     [4]win.HFONT
}

func (d *preferencesDialog) windowProc(hwnd win.HWND, msg uint32, w, l uintptr) uintptr {
	switch msg {
	case win.WM_ERASEBKGND:
		return 1
	case win.WM_PAINT:
		var paint win.PAINTSTRUCT
		dc := win.BeginPaint(hwnd, &paint)
		d.paint(hwnd, dc)
		win.EndPaint(hwnd, &paint)
		return 0
	case win.WM_PRINTCLIENT:
		d.paint(hwnd, win.HDC(w))
		return 0
	case win.WM_CTLCOLORSTATIC:
		if brush := d.staticBrush(win.HDC(w), win.HWND(l)); brush != 0 {
			return uintptr(brush)
		}
	}
	if result, handled := d.shell.themeMessage(hwnd, msg, w, l); handled {
		return result
	}
	switch msg {
	case win.WM_COMMAND:
		switch uint16(w) {
		case win.IDOK:
			d.shell.saveSettingsFromDialog(d)
			return 0
		case win.IDCANCEL:
			win.ShowWindow(hwnd, win.SW_HIDE)
			return 0
		case aboutButtonID:
			d.shell.openAbout()
			return 0
		}
	case win.WM_CLOSE:
		win.ShowWindow(hwnd, win.SW_HIDE)
		return 0
	case win.WM_DPICHANGED:
		var rect win.RECT
		desktopCopy.Call(uintptr(unsafe.Pointer(&rect)), l, unsafe.Sizeof(rect))
		win.SetWindowPos(hwnd, 0, rect.Left, rect.Top, rect.Right-rect.Left, rect.Bottom-rect.Top, win.SWP_NOZORDER|win.SWP_NOACTIVATE)
		d.layout()
		return 0
	case win.WM_NCDESTROY:
		for i, font := range d.fonts {
			if font != 0 {
				win.DeleteObject(win.HGDIOBJ(font))
				d.fonts[i] = 0
			}
		}
	}
	return win.DefWindowProc(hwnd, msg, w, l)
}

func (s *desktopShell) openSettings() {
	if s.settingsDialog == nil {
		d := &preferencesDialog{shell: s}
		name := viewUTF16(fmt.Sprintf("PortPeek.Settings.%x", s.hwnd))
		instance := win.GetModuleHandle(nil)
		class := win.WNDCLASSEX{LpszClassName: name, HInstance: instance,
			LpfnWndProc: windows.NewCallback(d.windowProc),
			HIcon:       win.LoadIcon(instance, win.MAKEINTRESOURCE(1)), HIconSm: s.trayIcon,
			HCursor: win.LoadCursor(0, win.MAKEINTRESOURCE(win.IDC_ARROW)), HbrBackground: win.COLOR_BTNFACE + 1}
		class.CbSize = uint32(unsafe.Sizeof(class))
		if win.RegisterClassEx(&class) == 0 {
			win.MessageBox(s.hwnd, viewUTF16(tr("Could not create Settings.", "无法创建设置窗口。")), viewUTF16("PortPeek"), win.MB_ICONERROR)
			return
		}
		dpi := max(96, int32(win.GetDpiForWindow(s.hwnd)))
		width, height := 456*dpi/96, 380*dpi/96
		var bounds win.RECT
		win.GetWindowRect(s.hwnd, &bounds)
		monitor := win.MONITORINFO{}
		monitor.CbSize = uint32(unsafe.Sizeof(monitor))
		win.GetMonitorInfo(win.MonitorFromWindow(s.hwnd, win.MONITOR_DEFAULTTONEAREST), &monitor)
		x := max(monitor.RcWork.Left, min((bounds.Left+bounds.Right-width)/2, monitor.RcWork.Right-width))
		y := max(monitor.RcWork.Top, min((bounds.Top+bounds.Bottom-height)/2, monitor.RcWork.Bottom-height))
		d.hwnd = win.CreateWindowEx(win.WS_EX_CONTROLPARENT, name, viewUTF16(tr("PortPeek Settings", "PortPeek 设置")),
			win.WS_OVERLAPPED|win.WS_CAPTION|win.WS_SYSMENU|win.WS_CLIPCHILDREN, x, y, width, height, s.hwnd, 0, instance, nil)
		if d.hwnd == 0 || !d.createControls() {
			if d.hwnd != 0 {
				win.DestroyWindow(d.hwnd)
			}
			win.UnregisterClass(name)
			win.MessageBox(s.hwnd, viewUTF16(tr("Could not open Settings.", "无法打开设置窗口。")), viewUTF16("PortPeek"), win.MB_ICONERROR)
			return
		}
		s.settingsDialog = d
		d.layout()
		s.applyAppearance()
	}
	d := s.settingsDialog
	p := s.settings.normalized()
	for i, selection := range []int{slices.Index(refreshChoices, p.RefreshSeconds), slices.Index(themeChoices, p.Theme), slices.Index(languageChoices, p.Language)} {
		win.SendMessage(d.combos[i], win.CB_SETCURSEL, uintptr(selection), 0)
	}
	win.ShowWindow(d.hwnd, win.SW_SHOW)
	win.SetForegroundWindow(d.hwnd)
	win.SetFocus(d.combos[0])
}

func (d *preferencesDialog) createControls() bool {
	create := func(class, text string, style uint32, id int) win.HWND {
		return win.CreateWindowEx(0, viewUTF16(class), viewUTF16(text), win.WS_CHILD|win.WS_VISIBLE|style,
			0, 0, 0, 0, d.hwnd, win.HMENU(id), win.GetModuleHandle(nil), nil)
	}
	seconds := make([]string, len(refreshChoices))
	for i, value := range refreshChoices {
		switch value {
		case manualRefresh:
			seconds[i] = tr("Manual only", "仅手动")
		case 60:
			seconds[i] = tr("1 minute", "1 分钟")
		case 300:
			seconds[i] = tr("5 minutes", "5 分钟")
		default:
			seconds[i] = fmt.Sprintf(tr("%d seconds", "%d 秒"), value)
		}
	}
	options := [][]string{seconds, {tr("Use system setting", "跟随系统"), tr("Light", "浅色"), tr("Dark", "深色")}, {tr("Use system language", "跟随系统"), "简体中文", "English"}}
	d.heading = create("STATIC", tr("Settings", "设置"), win.SS_CENTERIMAGE, 0)
	d.version = create("STATIC", "PortPeek "+strings.TrimSpace(version), win.SS_RIGHT|win.SS_CENTERIMAGE, 0)
	d.sections[0] = create("STATIC", tr("Listeners", "监听"), win.SS_CENTERIMAGE, 0)
	d.sections[1] = create("STATIC", tr("Interface", "界面"), win.SS_CENTERIMAGE, 0)
	comboCallback := windows.NewCallback(d.comboProc)
	for i, label := range []string{tr("Refresh interval", "刷新间隔"), tr("Appearance", "外观"), "Language / 语言"} {
		d.labels[i] = create("STATIC", label, win.SS_CENTERIMAGE, 0)
		d.combos[i] = create("COMBOBOX", "", win.WS_TABSTOP|win.CBS_DROPDOWNLIST|win.WS_VSCROLL, 2200+i)
		if d.labels[i] == 0 || d.combos[i] == 0 {
			return false
		}
		setControlSubclass.Call(uintptr(d.combos[i]), comboCallback, 1, 0)
		for _, opt := range options[i] {
			viewSendData(d.combos[i], win.CB_ADDSTRING, 0, unsafe.Pointer(viewUTF16(opt)))
		}
	}
	d.hint = create("STATIC", tr("Language changes take effect the next time PortPeek starts.", "语言设置在下次启动 PortPeek 时生效。"), win.SS_NOPREFIX|win.SS_CENTERIMAGE, 0)
	d.save = create("BUTTON", tr("Save", "保存"), win.WS_TABSTOP|win.BS_DEFPUSHBUTTON, win.IDOK)
	d.cancel = create("BUTTON", tr("Cancel", "取消"), win.WS_TABSTOP|win.BS_PUSHBUTTON, win.IDCANCEL)
	d.about = create("BUTTON", tr("About PortPeek", "关于 PortPeek"), win.WS_TABSTOP|win.BS_PUSHBUTTON, aboutButtonID)
	return d.heading != 0 && d.version != 0 && d.sections[0] != 0 && d.sections[1] != 0 &&
		d.hint != 0 && d.save != 0 && d.cancel != 0 && d.about != 0
}

// Paint the closed field. The native combo still owns its list, focus,
// selection, keyboard navigation, and accessibility information.
func (d *preferencesDialog) comboProc(hwnd win.HWND, msg uint32, w, l, id, data uintptr) uintptr {
	switch msg {
	case win.WM_PAINT, win.WM_PRINTCLIENT:
		if !desktopHighContrast() {
			dc := win.HDC(w)
			var ps win.PAINTSTRUCT
			if msg == win.WM_PAINT {
				dc = win.BeginPaint(hwnd, &ps)
				defer win.EndPaint(hwnd, &ps)
			}
			if dc != 0 {
				d.paintCombo(hwnd, dc)
			}
			return 0
		}
	}
	result, _, _ := defaultControlProc.Call(uintptr(hwnd), uintptr(msg), w, l)
	switch msg {
	case win.WM_SETFOCUS, win.WM_KILLFOCUS, win.CB_SETCURSEL, win.CB_SHOWDROPDOWN:
		win.InvalidateRect(hwnd, nil, false)
	}
	return result
}

func (d *preferencesDialog) paintCombo(hwnd win.HWND, dc win.HDC) {
	m := settingsWindowMetrics(hwnd)
	p := desktopColors(d.shell.dark)
	var client win.RECT
	win.GetClientRect(hwnd, &client)
	fillDarkRect(dc, &client, p.Surface)
	border := p.Border
	if win.GetFocus() == hwnd || win.SendMessage(hwnd, win.CB_GETDROPPEDSTATE, 0, 0) != 0 {
		border = p.Accent
	}
	drawSurface(dc, client, (7*m.dpi+48)/96, p.Subtle, border)
	drawLabel(dc, m.rect(9, 0, m.width-25, m.height), viewGetText(hwnd), d.fonts[0], p.Text,
		win.DT_LEFT|win.DT_SINGLELINE|win.DT_VCENTER|win.DT_END_ELLIPSIS)
	arrow := m.rect(m.width-20, m.height/2-2, m.width-12, m.height/2+2)
	points := [...]win.POINT{{X: arrow.Left, Y: arrow.Top}, {X: (arrow.Left + arrow.Right) / 2, Y: arrow.Bottom}, {X: arrow.Right, Y: arrow.Top}}
	state := win.SaveDC(dc)
	win.SelectObject(dc, win.GetStockObject(win.DC_PEN))
	setPenColor.Call(uintptr(dc), uintptr(p.Muted))
	win.Polyline(dc, unsafe.Pointer(&points[0]), int32(len(points)))
	win.RestoreDC(dc, state)
}

type settingsMetrics struct{ dpi, width, height int32 }

func settingsWindowMetrics(hwnd win.HWND) settingsMetrics {
	dpi := max(96, int32(win.GetDpiForWindow(hwnd)))
	var client win.RECT
	win.GetClientRect(hwnd, &client)
	return settingsMetrics{dpi, (client.Right*96 + dpi/2) / dpi, (client.Bottom*96 + dpi/2) / dpi}
}

func (m settingsMetrics) rect(left, top, right, bottom int32) win.RECT {
	scale := func(n int32) int32 { return (n*m.dpi + 48) / 96 }
	return win.RECT{Left: scale(left), Top: scale(top), Right: scale(right), Bottom: scale(bottom)}
}

func (d *preferencesDialog) paint(hwnd win.HWND, dc win.HDC) {
	m := settingsWindowMetrics(hwnd)
	p := desktopColors(d.shell.dark)
	var client win.RECT
	win.GetClientRect(hwnd, &client)
	fillDarkRect(dc, &client, p.Canvas)
	drawSurface(dc, m.rect(16, 80, m.width-16, 126), (10*m.dpi+48)/96, p.Surface, p.Border)
	drawSurface(dc, m.rect(16, 162, m.width-16, 270), (10*m.dpi+48)/96, p.Surface, p.Border)
	for _, line := range []win.RECT{m.rect(30, 205, m.width-30, 206), m.rect(0, m.height-52, m.width, m.height-51)} {
		fillDarkRect(dc, &line, p.Border)
	}
	drawSurface(dc, m.rect(16, 15, 48, 47), (9*m.dpi+48)/96, p.AccentSoft, p.AccentSoft)
	iconGlyph(dc, m.rect(23, 22, 41, 40), "settings", p.Accent)
}

func (d *preferencesDialog) staticBrush(dc win.HDC, hwnd win.HWND) win.HBRUSH {
	p := desktopColors(d.shell.dark)
	var bg, fg win.COLORREF
	switch hwnd {
	case d.heading:
		bg, fg = p.Canvas, p.Text
	case d.version, d.sections[0], d.sections[1]:
		bg, fg = p.Canvas, p.Muted
	case d.labels[0], d.labels[1], d.labels[2]:
		bg, fg = p.Surface, p.Text
	case d.hint:
		bg, fg = p.Surface, p.Muted
	default:
		return 0
	}
	win.SetTextColor(dc, fg)
	win.SetBkColor(dc, bg)
	setBrushColor.Call(uintptr(dc), uintptr(bg))
	return win.HBRUSH(win.GetStockObject(win.DC_BRUSH))
}

func (d *preferencesDialog) layout() {
	if d.cancel == 0 {
		return
	}
	m := settingsWindowMetrics(d.hwnd)
	old := d.fonts
	d.fonts = [4]win.HFONT{uiFont(m.dpi, 13, 400), uiFont(m.dpi, 18, 600), uiFont(m.dpi, 12, 600), uiFont(m.dpi, 11, 400)}
	for i := range d.fonts {
		if d.fonts[i] == 0 {
			d.fonts[i], old[i] = old[i], 0
		}
	}
	move := func(hwnd win.HWND, rect win.RECT, font win.HFONT) {
		win.SendMessage(hwnd, win.WM_SETFONT, uintptr(font), 0)
		win.MoveWindow(hwnd, rect.Left, rect.Top, rect.Right-rect.Left, rect.Bottom-rect.Top, true)
	}
	move(d.heading, m.rect(58, 15, m.width-158, 47), d.fonts[1])
	move(d.version, m.rect(m.width-152, 15, m.width-18, 47), d.fonts[3])
	move(d.sections[0], m.rect(19, 55, m.width-19, 78), d.fonts[2])
	move(d.sections[1], m.rect(19, 137, m.width-19, 160), d.fonts[2])
	dropLeft := m.width / 2
	rowTops := [3]int32{80, 162, 206}
	for i := range d.labels {
		y := rowTops[i]
		move(d.labels[i], m.rect(30, y+4, dropLeft-8, y+40), d.fonts[0])
		move(d.combos[i], m.rect(dropLeft, y+8, m.width-30, y+148), d.fonts[0])
		win.SendMessage(d.combos[i], win.CB_SETITEMHEIGHT, ^uintptr(0), uintptr((24*m.dpi+48)/96))
	}
	move(d.hint, m.rect(30, 244, m.width-30, 265), d.fonts[3])
	move(d.save, m.rect(m.width-190, m.height-41, m.width-108, m.height-11), d.fonts[0])
	move(d.cancel, m.rect(m.width-100, m.height-41, m.width-18, m.height-11), d.fonts[0])
	move(d.about, m.rect(18, m.height-41, 150, m.height-11), d.fonts[0])
	for _, font := range old {
		if font != 0 {
			win.DeleteObject(win.HGDIOBJ(font))
		}
	}
	win.InvalidateRect(d.hwnd, nil, true)
}

func (s *desktopShell) saveSettingsFromDialog(d *preferencesDialog) {
	var i [3]int
	for n, combo := range d.combos {
		i[n] = int(int32(win.SendMessage(combo, win.CB_GETCURSEL, 0, 0)))
	}
	if i[0] < 0 || i[0] >= len(refreshChoices) || i[1] < 0 || i[1] >= len(themeChoices) || i[2] < 0 || i[2] >= len(languageChoices) {
		return
	}
	p := desktopPreferences{RefreshSeconds: refreshChoices[i[0]], Theme: themeChoices[i[1]], Language: languageChoices[i[2]]}
	if err := saveDesktopPreferences(s.watchKey, p); err != nil {
		win.MessageBox(d.hwnd, viewUTF16(tr("Could not save settings: ", "无法保存设置：")+err.Error()), viewUTF16("PortPeek"), win.MB_ICONERROR)
		return
	}
	s.settings = p
	s.applyAppearance()
	s.configureRefreshTimer()
	win.ShowWindow(d.hwnd, win.SW_HIDE)
}

func controlClass(hwnd win.HWND) string {
	var buf [128]uint16
	win.GetClassName(hwnd, &buf[0], len(buf))
	return strings.ToLower(windows.UTF16ToString(buf[:]))
}
