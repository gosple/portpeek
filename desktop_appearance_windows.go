//go:build windows && portpeek_gui

package main

import (
	"unsafe"

	"github.com/lxn/win"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var (
	titleBarAttribute     = windows.NewLazySystemDLL("dwmapi.dll").NewProc("DwmSetWindowAttribute")
	setBrushColor         = windows.NewLazySystemDLL("gdi32.dll").NewProc("SetDCBrushColor")
	fillClientRect        = desktopUser32.NewProc("FillRect")
	commonControls        = windows.NewLazySystemDLL("comctl32.dll")
	setControlSubclass    = commonControls.NewProc("SetWindowSubclass")
	removeControlSubclass = commonControls.NewProc("RemoveWindowSubclass")
	defaultControlProc    = commonControls.NewProc("DefSubclassProc")
	darkControlCallback   uintptr
	darkWindow            = rgb24(0x1b1c20)
	darkField             = rgb24(0x25262c)
	darkText              = rgb24(0xf1f1f5)
)

func init() {
	darkControlCallback = windows.NewCallback(darkControlProc)
	refreshHighContrast()
}

func useDarkAppearance(preference string) bool {
	if desktopHighContrast() {
		return false
	}
	if preference != "system" {
		return preference == "dark"
	}
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	light, _, err := k.GetIntegerValue("AppsUseLightTheme")
	return err == nil && light == 0
}

func (s *desktopShell) applyAppearance() {
	refreshHighContrast()
	s.dark = useDarkAppearance(s.settings.normalized().Theme)
	if s.view != nil {
		s.view.setAppearance(s.dark)
	}
	palette := desktopColors(s.dark)
	highContrast := desktopHighContrast()
	windowsToStyle := []win.HWND{s.hwnd}
	if s.settingsDialog != nil {
		windowsToStyle = append(windowsToStyle, s.settingsDialog.hwnd)
	}
	if s.aboutDialog != nil {
		windowsToStyle = append(windowsToStyle, s.aboutDialog.hwnd)
	}
	if s.panel != nil {
		windowsToStyle = append(windowsToStyle, s.panel.hwnd)
	}
	var dark int32
	if s.dark {
		dark = 1
	}
	for _, hwnd := range windowsToStyle {
		if hwnd == 0 {
			continue
		}
		if titleBarAttribute.Find() == nil {
			// DWMWA_USE_IMMERSIVE_DARK_MODE. Older builds keep their native caption.
			titleBarAttribute.Call(uintptr(hwnd), 20, uintptr(unsafe.Pointer(&dark)), unsafe.Sizeof(dark))
			if s.panel == nil || hwnd != s.panel.hwnd {
				// Top-level normal windows keep the system's hit tests, snap
				// controls, resize borders, and compositor-provided shadow.
				setFrameAttribute(hwnd, 33, 2) // DWMWA_WINDOW_CORNER_PREFERENCE, ROUND
				if highContrast {
					for _, attr := range []uintptr{34, 35, 36} {
						setFrameAttribute(hwnd, attr, 0xffffffff) // DWMWA_COLOR_DEFAULT
					}
				} else {
					setFrameAttribute(hwnd, 34, uint32(palette.Border))
					setFrameAttribute(hwnd, 35, uint32(palette.Canvas))
					setFrameAttribute(hwnd, 36, uint32(palette.Text))
				}
			}
		}
		themeChildren(hwnd, s.dark, highContrast, palette)
		win.RedrawWindow(hwnd, nil, 0, win.RDW_INVALIDATE|win.RDW_FRAME|win.RDW_ERASE|win.RDW_ALLCHILDREN)
	}
}

func setFrameAttribute(hwnd win.HWND, attribute uintptr, value uint32) {
	titleBarAttribute.Call(uintptr(hwnd), attribute, uintptr(unsafe.Pointer(&value)), unsafe.Sizeof(value))
}

func themeChildren(parent win.HWND, dark, highContrast bool, palette desktopPalette) {
	for h := win.GetWindow(parent, win.GW_CHILD); h != 0; h = win.GetWindow(h, win.GW_HWNDNEXT) {
		class := controlClass(h)
		var theme *uint16
		if dark {
			theme = viewUTF16("DarkMode_Explorer")
		} else if class == "syslistview32" {
			theme = viewUTF16("Explorer")
		}
		win.SetWindowTheme(h, theme, nil)
		if class == "button" {
			styleButton(h, dark, highContrast)
		}
		// Common controls do not apply the dark palette to the column header
		// or to native cue banners. Keep their standard input/accessibility.
		if class == "sysheader32" || class == "edit" {
			kind := uintptr(1)
			if class == "edit" {
				kind = 2
			}
			if dark {
				setControlSubclass.Call(uintptr(h), darkControlCallback, kind, 0)
			} else {
				removeControlSubclass.Call(uintptr(h), darkControlCallback, kind)
			}
		}
		if class == "syslistview32" {
			bg, fg := palette.Surface, palette.Text
			if int(win.GetWindowLongPtr(h, win.GWLP_ID)) == panelListID {
				bg = palette.Canvas
			}
			win.SendMessage(h, win.LVM_SETBKCOLOR, 0, uintptr(bg))
			win.SendMessage(h, win.LVM_SETTEXTBKCOLOR, 0, uintptr(bg))
			win.SendMessage(h, win.LVM_SETTEXTCOLOR, 0, uintptr(fg))
		}
		themeChildren(h, dark, highContrast, palette)
	}
}

func fillDarkRect(dc win.HDC, rect *win.RECT, color win.COLORREF) {
	setBrushColor.Call(uintptr(dc), uintptr(color))
	fillClientRect.Call(uintptr(dc), uintptr(unsafe.Pointer(rect)), uintptr(win.GetStockObject(win.DC_BRUSH)))
}

func darkControlProc(hwnd win.HWND, msg uint32, w, l, kind, _ uintptr) uintptr {
	if msg == win.WM_NCDESTROY {
		removeControlSubclass.Call(uintptr(hwnd), darkControlCallback, kind)
	}
	if msg != win.WM_PAINT && msg != win.WM_PRINTCLIENT {
		value, _, _ := defaultControlProc.Call(uintptr(hwnd), uintptr(msg), w, l)
		return value
	}
	var cue [256]uint16
	if kind == 2 {
		if win.GetFocus() == hwnd || win.SendMessage(hwnd, win.WM_GETTEXTLENGTH, 0, 0) != 0 {
			value, _, _ := defaultControlProc.Call(uintptr(hwnd), uintptr(msg), w, l)
			return value
		}
		// EM_GETCUEBANNER receives the buffer in wParam and its size in lParam.
		value, _, _ := viewSendMessage.Call(uintptr(hwnd), win.EM_GETCUEBANNER, uintptr(unsafe.Pointer(&cue[0])), uintptr(len(cue)))
		if value == 0 || cue[0] == 0 {
			value, _, _ = defaultControlProc.Call(uintptr(hwnd), uintptr(msg), w, l)
			return value
		}
	}
	dc := win.HDC(w)
	var paint win.PAINTSTRUCT
	if msg == win.WM_PAINT {
		dc = win.BeginPaint(hwnd, &paint)
		defer win.EndPaint(hwnd, &paint)
	}
	if dc == 0 {
		return 0
	}
	saved := win.SaveDC(dc)
	defer win.RestoreDC(dc, saved)
	win.SelectObject(dc, win.HGDIOBJ(win.SendMessage(hwnd, win.WM_GETFONT, 0, 0)))
	win.SetBkMode(dc, win.TRANSPARENT)
	var rect win.RECT
	win.GetClientRect(hwnd, &rect)
	const align = win.DT_VCENTER | win.DT_SINGLELINE | win.DT_END_ELLIPSIS | win.DT_NOPREFIX
	if kind == 2 {
		fillDarkRect(dc, &rect, darkField)
		win.SetTextColor(dc, win.RGB(175, 184, 196))
		viewSendData(hwnd, win.EM_GETRECT, 0, unsafe.Pointer(&rect))
		win.DrawTextEx(dc, &cue[0], -1, &rect, align, nil)
		return 0
	}
	fillDarkRect(dc, &rect, darkWindow)
	win.SetTextColor(dc, darkText)
	count := int(win.SendMessage(hwnd, win.HDM_GETITEMCOUNT, 0, 0))
	for i := 0; i < count; i++ {
		var cell win.RECT
		viewSendData(hwnd, win.HDM_GETITEMRECT, uintptr(i), unsafe.Pointer(&cell))
		if cell.Right <= cell.Left {
			continue
		}
		var title [128]uint16
		item := win.HDITEM{Mask: win.HDI_TEXT, PszText: &title[0], CchTextMax: int32(len(title))}
		viewSendData(hwnd, win.HDM_GETITEM, uintptr(i), unsafe.Pointer(&item))
		cell.Left += max(5, 5*int32(win.GetDpiForWindow(hwnd))/96)
		win.DrawTextEx(dc, &title[0], -1, &cell, align, nil)
	}
	return 0
}

func (s *desktopShell) themeMessage(hwnd win.HWND, msg uint32, w, l uintptr) (uintptr, bool) {
	if msg == win.WM_SETTINGCHANGE && hwnd == s.hwnd && s.view != nil {
		s.applyAppearance()
		return 0, false
	}
	if !s.dark {
		return 0, false
	}
	color := darkWindow
	switch msg {
	case win.WM_CTLCOLORSTATIC:
		if controlClass(win.HWND(l)) == "edit" {
			color = darkField
		}
	case win.WM_CTLCOLOREDIT, win.WM_CTLCOLORLISTBOX:
		color = darkField
	case win.WM_CTLCOLORBTN, win.WM_CTLCOLORDLG, win.WM_ERASEBKGND:
	default:
		return 0, false
	}
	dc := win.HDC(w)
	win.SetTextColor(dc, darkText)
	win.SetBkColor(dc, color)
	setBrushColor.Call(w, uintptr(color))
	brush := win.GetStockObject(win.DC_BRUSH)
	if msg == win.WM_ERASEBKGND {
		var client win.RECT
		win.GetClientRect(hwnd, &client)
		fillClientRect.Call(w, uintptr(unsafe.Pointer(&client)), uintptr(brush))
		return 1, true
	}
	return uintptr(brush), true
}
