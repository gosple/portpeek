//go:build windows && portpeek_gui

package main

import (
	"fmt"
	"strings"
	"unsafe"

	"github.com/lxn/win"
	"golang.org/x/sys/windows"
)

const (
	aboutButtonID  = 2300
	aboutUpdateID  = 2301
	aboutWebsiteID = 2302
	aboutIssuesID  = 2303
	aboutLicenseID = 2304
)

const aboutLicenseText = `MIT License

Copyright (c) 2026 PortPeek Contributors

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.`

type aboutDialog struct {
	shell   *desktopShell
	hwnd    win.HWND
	update  win.HWND
	website win.HWND
	issues  win.HWND
	license win.HWND
	close   win.HWND
	fonts   [5]win.HFONT
}

func (d *aboutDialog) windowProc(hwnd win.HWND, msg uint32, w, l uintptr) uintptr {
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
	case win.WM_COMMAND:
		switch uint16(w) {
		case win.IDCANCEL:
			win.ShowWindow(hwnd, win.SW_HIDE)
			return 0
		case aboutUpdateID:
			aboutOpenURL(hwnd, "https://github.com/gosple/portpeek/releases")
			return 0
		case aboutWebsiteID:
			aboutOpenURL(hwnd, "https://github.com/gosple/portpeek")
			return 0
		case aboutIssuesID:
			aboutOpenURL(hwnd, "https://github.com/gosple/portpeek/issues")
			return 0
		case aboutLicenseID:
			win.MessageBox(hwnd, viewUTF16(aboutLicenseText), viewUTF16(tr("Open-source license", "开源许可")), win.MB_OK|win.MB_ICONINFORMATION)
			return 0
		}
	case win.WM_CLOSE:
		win.ShowWindow(hwnd, win.SW_HIDE)
		return 0
	case win.WM_KEYDOWN:
		if w == win.VK_ESCAPE {
			win.ShowWindow(hwnd, win.SW_HIDE)
			return 0
		}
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
	if result, handled := d.shell.themeMessage(hwnd, msg, w, l); handled {
		return result
	}
	return win.DefWindowProc(hwnd, msg, w, l)
}

func aboutOpenURL(owner win.HWND, url string) {
	_ = windows.ShellExecute(windows.Handle(owner), nil, viewUTF16(url), nil, nil, win.SW_SHOWNORMAL)
}

func (s *desktopShell) openAbout() {
	if s.aboutDialog != nil {
		win.ShowWindow(s.aboutDialog.hwnd, win.SW_SHOW)
		win.SetForegroundWindow(s.aboutDialog.hwnd)
		return
	}
	d := &aboutDialog{shell: s}
	name := viewUTF16(fmt.Sprintf("PortPeek.About.%x", s.hwnd))
	instance := win.GetModuleHandle(nil)
	class := win.WNDCLASSEX{LpszClassName: name, HInstance: instance,
		LpfnWndProc: windows.NewCallback(d.windowProc),
		HIcon:       win.LoadIcon(instance, win.MAKEINTRESOURCE(1)), HIconSm: s.trayIcon,
		HCursor: win.LoadCursor(0, win.MAKEINTRESOURCE(win.IDC_ARROW)), HbrBackground: win.COLOR_BTNFACE + 1}
	class.CbSize = uint32(unsafe.Sizeof(class))
	if win.RegisterClassEx(&class) == 0 {
		win.MessageBox(s.hwnd, viewUTF16(tr("Could not create About PortPeek.", "无法创建关于 PortPeek 窗口。")), viewUTF16("PortPeek"), win.MB_ICONERROR)
		return
	}
	dpi := max(96, int32(win.GetDpiForWindow(s.hwnd)))
	width, height := 420*dpi/96, 480*dpi/96
	var bounds win.RECT
	win.GetWindowRect(s.hwnd, &bounds)
	monitor := win.MONITORINFO{}
	monitor.CbSize = uint32(unsafe.Sizeof(monitor))
	win.GetMonitorInfo(win.MonitorFromWindow(s.hwnd, win.MONITOR_DEFAULTTONEAREST), &monitor)
	x := max(monitor.RcWork.Left, min((bounds.Left+bounds.Right-width)/2, monitor.RcWork.Right-width))
	y := max(monitor.RcWork.Top, min((bounds.Top+bounds.Bottom-height)/2, monitor.RcWork.Bottom-height))
	d.hwnd = win.CreateWindowEx(win.WS_EX_CONTROLPARENT, name, viewUTF16(tr("About PortPeek", "关于 PortPeek")),
		win.WS_OVERLAPPED|win.WS_CAPTION|win.WS_SYSMENU|win.WS_CLIPCHILDREN, x, y, width, height, s.hwnd, 0, instance, nil)
	if d.hwnd == 0 || !d.createControls() {
		if d.hwnd != 0 {
			win.DestroyWindow(d.hwnd)
		}
		win.UnregisterClass(name)
		win.MessageBox(s.hwnd, viewUTF16(tr("Could not open About PortPeek.", "无法打开关于 PortPeek 窗口。")), viewUTF16("PortPeek"), win.MB_ICONERROR)
		return
	}
	s.aboutDialog = d
	d.layout()
	s.applyAppearance()
	win.ShowWindow(d.hwnd, win.SW_SHOW)
	win.SetForegroundWindow(d.hwnd)
}

func (d *aboutDialog) createControls() bool {
	create := func(text string, id int) win.HWND {
		return win.CreateWindowEx(0, viewUTF16("BUTTON"), viewUTF16(text), win.WS_CHILD|win.WS_VISIBLE|win.WS_TABSTOP|win.BS_PUSHBUTTON,
			0, 0, 0, 0, d.hwnd, win.HMENU(id), win.GetModuleHandle(nil), nil)
	}
	d.update = create(tr("Check for updates", "检查更新"), aboutUpdateID)
	d.website = create(tr("Open", "打开"), aboutWebsiteID)
	d.issues = create(tr("Open", "打开"), aboutIssuesID)
	d.license = create(tr("View", "查看"), aboutLicenseID)
	d.close = create(tr("Close", "关闭"), win.IDCANCEL)
	return d.update != 0 && d.website != 0 && d.issues != 0 && d.license != 0 && d.close != 0
}

func (d *aboutDialog) paint(hwnd win.HWND, dc win.HDC) {
	m := settingsWindowMetrics(hwnd)
	p := desktopColors(d.shell.dark)
	var client win.RECT
	win.GetClientRect(hwnd, &client)
	fillDarkRect(dc, &client, p.Canvas)

	drawSurface(dc, m.rect((m.width-56)/2, 16, (m.width+56)/2, 72), (14*m.dpi+48)/96, p.AccentSoft, p.AccentSoft)
	iconGlyph(dc, m.rect((m.width-28)/2, 30, (m.width+28)/2, 58), "info", p.Accent)
	drawLabel(dc, m.rect(0, 76, m.width, 106), "PortPeek", d.fonts[1], p.Text,
		win.DT_CENTER|win.DT_VCENTER|win.DT_SINGLELINE)
	drawLabel(dc, m.rect(0, 107, m.width, 128), tr("See which project is running on which port.", "看哪个项目正在使用哪个端口。"), d.fonts[3], p.Muted,
		win.DT_CENTER|win.DT_VCENTER|win.DT_SINGLELINE)

	drawSurface(dc, m.rect(20, 138, m.width-20, 370), (10*m.dpi+48)/96, p.Surface, p.Border)
	rows := []string{tr("Version", "版本"), tr("Project homepage", "项目主页"), tr("Report an issue", "反馈问题"), tr("Open-source license", "开源许可")}
	details := []string{strings.TrimSpace(version), "github.com/gosple/portpeek", "github.com/gosple/portpeek/issues", "MIT License"}
	for i := 0; i < 4; i++ {
		top := int32(138) + int32(i)*58
		if i > 0 {
			line := m.rect(36, top, m.width-36, top+1)
			fillDarkRect(dc, &line, p.Border)
		}
		drawLabel(dc, m.rect(40, top+7, m.width-190, top+29), rows[i], d.fonts[0], p.Text,
			win.DT_LEFT|win.DT_VCENTER|win.DT_SINGLELINE)
		drawLabel(dc, m.rect(40, top+27, m.width-190, top+49), details[i], d.fonts[2], p.Muted,
			win.DT_LEFT|win.DT_VCENTER|win.DT_SINGLELINE)
	}
	drawLabel(dc, m.rect(0, 378, m.width, 396), tr("PortPeek is free and open source software.", "PortPeek 是免费的开源软件。"), d.fonts[2], p.Muted,
		win.DT_CENTER|win.DT_VCENTER|win.DT_SINGLELINE)
	drawLabel(dc, m.rect(0, 396, m.width, 414), "Copyright © 2026 PortPeek Contributors", d.fonts[2], p.Muted,
		win.DT_CENTER|win.DT_VCENTER|win.DT_SINGLELINE)
}

func (d *aboutDialog) layout() {
	if d.close == 0 {
		return
	}
	m := settingsWindowMetrics(d.hwnd)
	old := d.fonts
	d.fonts = [5]win.HFONT{uiFont(m.dpi, 13, 400), uiFont(m.dpi, 22, 600), uiFont(m.dpi, 10, 400), uiFont(m.dpi, 11, 400), uiFont(m.dpi, 13, 600)}
	for i := range d.fonts {
		if d.fonts[i] == 0 {
			d.fonts[i], old[i] = old[i], 0
		}
	}
	move := func(hwnd win.HWND, rect win.RECT, font win.HFONT) {
		win.SendMessage(hwnd, win.WM_SETFONT, uintptr(font), 0)
		win.MoveWindow(hwnd, rect.Left, rect.Top, rect.Right-rect.Left, rect.Bottom-rect.Top, true)
	}
	move(d.update, m.rect(m.width-158, 150, m.width-30, 182), d.fonts[0])
	move(d.website, m.rect(m.width-100, 208, m.width-30, 240), d.fonts[0])
	move(d.issues, m.rect(m.width-100, 266, m.width-30, 298), d.fonts[0])
	move(d.license, m.rect(m.width-100, 324, m.width-30, 356), d.fonts[0])
	move(d.close, m.rect(m.width-100, m.height-42, m.width-24, m.height-12), d.fonts[0])
	for _, font := range old {
		if font != 0 {
			win.DeleteObject(win.HGDIOBJ(font))
		}
	}
	win.InvalidateRect(d.hwnd, nil, true)
}
