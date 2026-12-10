//go:build windows && portpeek_gui

package main

import (
	"sync/atomic"
	"unicode/utf16"
	"unsafe"

	"github.com/lxn/win"
	"golang.org/x/sys/windows"
)

type desktopPalette struct {
	Canvas, Surface, Subtle, Text, Muted, Border                          win.COLORREF
	Accent, AccentSoft, Green, GreenSoft, Amber, AmberSoft, Red, Selected win.COLORREF
}

func rgb24(rgb uint32) win.COLORREF {
	return win.RGB(byte(rgb>>16), byte(rgb>>8), byte(rgb))
}

var highContrastMode atomic.Bool

func refreshHighContrast() {
	var hc win.HIGHCONTRAST
	hc.CbSize = uint32(unsafe.Sizeof(hc))
	highContrastMode.Store(win.SystemParametersInfo(win.SPI_GETHIGHCONTRAST, hc.CbSize, unsafe.Pointer(&hc), 0) && hc.DwFlags&win.HCF_HIGHCONTRASTON != 0)
}

func desktopHighContrast() bool {
	return highContrastMode.Load()
}

func desktopColors(dark bool) desktopPalette {
	if desktopHighContrast() {
		base := win.COLORREF(win.GetSysColor(win.COLOR_WINDOW))
		text := win.COLORREF(win.GetSysColor(win.COLOR_WINDOWTEXT))
		accent := win.COLORREF(win.GetSysColor(win.COLOR_HIGHLIGHT))
		return desktopPalette{Canvas: base, Surface: base, Subtle: base, Text: text, Muted: text, Border: text, Accent: text, AccentSoft: base, Green: text, GreenSoft: base, Amber: text, AmberSoft: base, Red: text, Selected: accent}
	}
	if dark {
		return desktopPalette{
			Canvas: rgb24(0x1b1c20), Surface: rgb24(0x25262c), Subtle: rgb24(0x303138),
			Text: rgb24(0xf1f1f5), Muted: rgb24(0xb4b5c1), Border: rgb24(0x3a3c45),
			Accent: rgb24(0xb3b9ff), AccentSoft: rgb24(0x39394e), Green: rgb24(0x84dab1), GreenSoft: rgb24(0x253c34),
			Amber: rgb24(0xf0c27d), AmberSoft: rgb24(0x433729), Red: rgb24(0xf39c9d), Selected: rgb24(0x343646),
		}
	}
	return desktopPalette{
		Canvas: rgb24(0xf2f2f5), Surface: rgb24(0xffffff), Subtle: rgb24(0xf5f5f8),
		Text: rgb24(0x23232a), Muted: rgb24(0x626471), Border: rgb24(0xdcdde4),
		Accent: rgb24(0x4c51a4), AccentSoft: rgb24(0xe8eafb), Green: rgb24(0x256a4b), GreenSoft: rgb24(0xe7f5ed),
		Amber: rgb24(0x865714), AmberSoft: rgb24(0xfcf0d9), Red: rgb24(0xa43f47), Selected: rgb24(0xeff0fa),
	}
}

var setPenColor = windows.NewLazySystemDLL("gdi32.dll").NewProc("SetDCPenColor")

func drawSurface(dc win.HDC, r win.RECT, radius int32, bg, border win.COLORREF) {
	if r.Right <= r.Left || r.Bottom <= r.Top {
		return
	}
	if radius <= 0 && bg == border {
		fillDarkRect(dc, &r, bg)
		return
	}
	if radius > 0 && smoothSurface(dc, r, radius, bg, border) {
		return
	}
	state := win.SaveDC(dc)
	win.SelectObject(dc, win.GetStockObject(win.DC_PEN))
	win.SelectObject(dc, win.GetStockObject(win.DC_BRUSH))
	setPenColor.Call(uintptr(dc), uintptr(border))
	setBrushColor.Call(uintptr(dc), uintptr(bg))
	win.RoundRect(dc, r.Left, r.Top, r.Right, r.Bottom, radius*2, radius*2)
	win.RestoreDC(dc, state)
}

func faceFont(height, weight int32, face string) win.HFONT {
	lf := win.LOGFONT{LfHeight: -height, LfWeight: weight, LfCharSet: win.DEFAULT_CHARSET, LfQuality: win.CLEARTYPE_QUALITY}
	copy(lf.LfFaceName[:], windows.StringToUTF16(face))
	return win.CreateFontIndirect(&lf)
}

func uiFont(dpi, size, weight int32) win.HFONT {
	face := "Segoe UI"
	if uiLanguage == "zh-CN" {
		face = "Microsoft YaHei UI"
	}
	return faceFont(max(1, (size*dpi+48)/96), weight, face)
}

func drawLabel(dc win.HDC, r win.RECT, value string, font win.HFONT, color win.COLORREF, flags uint32) {
	if value == "" || r.Right <= r.Left || r.Bottom <= r.Top {
		return
	}
	state := win.SaveDC(dc)
	if font != 0 {
		win.SelectObject(dc, win.HGDIOBJ(font))
	}
	win.SetBkMode(dc, win.TRANSPARENT)
	win.SetTextColor(dc, color)
	win.DrawTextEx(dc, viewUTF16(value), -1, &r, flags|win.DT_NOPREFIX, nil)
	win.RestoreDC(dc, state)
}

// MDL2 is included in the Windows versions supported by the desktop app.
// Render icons as glyphs at the control's actual DPI to keep strokes smooth.
var uiIcons = map[string]rune{
	"port": '\ue839', "folder": '\ue8b7', "window": '\ue8a7', "settings": '\ue713',
	"exit": '\ue7e8', "refresh": '\ue72c', "plus": '\ue710', "search": '\ue721',
	"copy": '\ue8c8', "watch": '\uea3a', "list": '\ue8fd', "remove": '\ue738',
	"clock": '\ue823', "info": '\ue946', "check": '\ue73e', "chevron": '\ue76c',
}

func iconGlyph(dc win.HDC, r win.RECT, name string, color win.COLORREF) {
	if name == "port" || name == "folder" || name == "watch" {
		drawMonitorGlyph(dc, r, name, color)
		return
	}
	glyph, ok := uiIcons[name]
	if !ok {
		return
	}
	size := min(r.Right-r.Left, r.Bottom-r.Top)
	if size <= 0 {
		return
	}
	font := faceFont(size, win.FW_NORMAL, "Segoe MDL2 Assets")
	drawLabel(dc, r, string(glyph), font, color, win.DT_CENTER|win.DT_VCENTER|win.DT_SINGLELINE)
	if font != 0 {
		win.DeleteObject(win.HGDIOBJ(font))
	}
}

// A connector, a folder with a tab, and an activity trace remain distinct
// even at the small sizes used in the watchlist.
func drawMonitorGlyph(dc win.HDC, r win.RECT, name string, color win.COLORREF) {
	size := min(r.Right-r.Left, r.Bottom-r.Top)
	if size <= 0 {
		return
	}
	thickness := uint32(max(1, (size+6)/13))
	pen := win.ExtCreatePen(win.PS_GEOMETRIC|win.PS_SOLID|win.PS_ENDCAP_ROUND|win.PS_JOIN_ROUND, thickness, &win.LOGBRUSH{LbStyle: win.BS_SOLID, LbColor: color}, 0, nil)
	if pen == 0 {
		return
	}
	state := win.SaveDC(dc)
	win.SelectObject(dc, win.HGDIOBJ(pen))
	x := r.Left + (r.Right-r.Left-size)/2
	y := r.Top + (r.Bottom-r.Top-size)/2
	line := func(points ...win.POINT) {
		for i := range points {
			points[i].X = x + (points[i].X*size+12)/24
			points[i].Y = y + (points[i].Y*size+12)/24
		}
		win.Polyline(dc, unsafe.Pointer(&points[0]), int32(len(points)))
	}
	switch name {
	case "folder":
		line(win.POINT{X: 2, Y: 19}, win.POINT{X: 2, Y: 5}, win.POINT{X: 8, Y: 5}, win.POINT{X: 10, Y: 8}, win.POINT{X: 21, Y: 8}, win.POINT{X: 21, Y: 19}, win.POINT{X: 2, Y: 19})
	case "port":
		line(win.POINT{X: 3, Y: 5}, win.POINT{X: 21, Y: 5}, win.POINT{X: 21, Y: 16}, win.POINT{X: 16, Y: 16}, win.POINT{X: 16, Y: 20}, win.POINT{X: 8, Y: 20}, win.POINT{X: 8, Y: 16}, win.POINT{X: 3, Y: 16}, win.POINT{X: 3, Y: 5})
		for _, pin := range []int32{8, 12, 16} {
			line(win.POINT{X: pin, Y: 6}, win.POINT{X: pin, Y: 10})
		}
	case "watch":
		line(win.POINT{X: 2, Y: 12}, win.POINT{X: 7, Y: 12}, win.POINT{X: 10, Y: 4}, win.POINT{X: 14, Y: 20}, win.POINT{X: 17, Y: 12}, win.POINT{X: 22, Y: 12})
	}
	win.RestoreDC(dc, state)
	win.DeleteObject(win.HGDIOBJ(pen))
}

func labelWidth(dc win.HDC, font win.HFONT, label string) int32 {
	state := win.SaveDC(dc)
	if font != 0 {
		win.SelectObject(dc, win.HGDIOBJ(font))
	}
	var size win.SIZE
	buf := utf16.Encode([]rune(label))
	if len(buf) > 0 {
		win.GetTextExtentPoint32(dc, &buf[0], int32(len(buf)), &size)
	}
	win.RestoreDC(dc, state)
	return size.CX
}

// Input, focus, accelerators, accessibility and routing stay with the Button
// control. Only the client-area paint is shared between the three windows.
var buttonCallback = windows.NewCallback(styledButtonProc)

// Draw in client coordinates on a clean DC, then let GDI apply the target
// window's current clip and viewport once. During resize the real paint DC
// can cover only a strip of a control. The callback fills the whole client.
func paintBuffered(dc win.HDC, client win.RECT, paint func(win.HDC)) {
	width, height := client.Right, client.Bottom
	if width <= 0 || height <= 0 {
		return
	}
	buffer := win.CreateCompatibleDC(dc)
	if buffer != 0 {
		defer win.DeleteDC(buffer)
		bitmap := win.CreateCompatibleBitmap(dc, width, height)
		if bitmap != 0 {
			defer win.DeleteObject(win.HGDIOBJ(bitmap))
			previous := win.SelectObject(buffer, win.HGDIOBJ(bitmap))
			if previous != 0 {
				defer win.SelectObject(buffer, previous)
				paint(buffer)
				if win.BitBlt(dc, 0, 0, width, height, buffer, 0, 0, win.SRCCOPY) {
					return
				}
			}
		}
	}
	paint(dc)
}

func styleButton(hwnd win.HWND, dark, highContrast bool) {
	const subclassID = 7
	if highContrast {
		removeControlSubclass.Call(uintptr(hwnd), buttonCallback, subclassID)
		return
	}
	var mode uintptr
	if dark {
		mode = 1
	}
	setControlSubclass.Call(uintptr(hwnd), buttonCallback, subclassID, mode)
}

func styledButtonProc(hwnd win.HWND, msg uint32, w, l, id, data uintptr) uintptr {
	switch msg {
	case win.WM_ERASEBKGND:
		// paintButton covers the whole client, including the margins around
		// the rounded tab. Never erase it with a native button face first.
		return 1
	case win.WM_PAINT, win.WM_PRINTCLIENT:
		dc := win.HDC(w)
		var ps win.PAINTSTRUCT
		if msg == win.WM_PAINT {
			dc = win.BeginPaint(hwnd, &ps)
			defer win.EndPaint(hwnd, &ps)
		}
		if dc != 0 {
			var client win.RECT
			win.GetClientRect(hwnd, &client)
			paintBuffered(dc, client, func(frame win.HDC) { paintButton(hwnd, frame, data != 0) })
		}
		return 0
	case win.WM_MOUSEMOVE:
		track := win.TRACKMOUSEEVENT{DwFlags: win.TME_LEAVE, HwndTrack: hwnd}
		track.CbSize = uint32(unsafe.Sizeof(track))
		win.TrackMouseEvent(&track)
	}
	result, _, _ := defaultControlProc.Call(uintptr(hwnd), uintptr(msg), w, l)
	switch msg {
	case win.WM_MOUSEMOVE, win.WM_MOUSELEAVE, win.WM_SETFOCUS, win.WM_KILLFOCUS, win.WM_ENABLE, win.BM_SETCHECK, win.BM_SETSTATE, win.WM_LBUTTONUP, win.WM_LBUTTONDOWN:
		win.InvalidateRect(hwnd, nil, false)
	}
	return result
}

func paintButton(hwnd win.HWND, dc win.HDC, dark bool) {
	p := desktopColors(dark)
	id := int(win.GetWindowLongPtr(hwnd, win.GWLP_ID))
	dpi := max(96, int32(win.GetDpiForWindow(hwnd)))
	dp := func(n int32) int32 { return (n*dpi + 48) / 96 }
	var r win.RECT
	win.GetClientRect(hwnd, &r)
	var cur win.POINT
	win.GetCursorPos(&cur)
	hot := win.WindowFromPoint(cur) == hwnd
	enabled := win.IsWindowEnabled(hwnd)
	pressed := win.SendMessage(hwnd, win.BM_GETSTATE, 0, 0)&win.BST_PUSHED != 0
	selected := win.SendMessage(hwnd, win.BM_GETCHECK, 0, 0) == win.BST_CHECKED
	text := viewGetText(hwnd)
	font := win.HFONT(win.SendMessage(hwnd, win.WM_GETFONT, 0, 0))
	base, bg, border, fg := p.Canvas, p.Surface, p.Border, p.Text
	var glyph string
	var segment, primary, iconOnly bool
	switch id {
	case viewMonitorID, viewAllID, panelAllID, panelPortsID, panelDirsID,
		viewCategoryID, viewCategoryID + 1, viewCategoryID + 2, viewCategoryID + 3:
		segment = true
		// The main window has a shared rounded navigation track. In the
		// compact panel the active tab sits directly on the window canvas.
		if id == viewMonitorID || id == viewAllID {
			base = p.Subtle
		}
	case viewSettingsID:
		glyph, bg, border = "settings", base, base
	case panelRefreshID:
		glyph, bg, border, iconOnly = "refresh", base, base, true
	case viewAddPortID:
		glyph, primary = "plus", true
	case viewWatchID:
		glyph = "folder"
	case viewRefreshID:
		glyph, bg, border = "refresh", base, base
	case viewCopyID:
		glyph, base = "copy", p.Surface
	case viewRemoveWatchID:
		glyph, base = "remove", p.Surface
	case viewEvidenceID:
		base, bg, border, fg = p.Surface, p.Surface, p.Surface, p.Muted
	case panelOpenID:
		glyph, bg, border, fg = "window", base, base, p.Text
	case panelSettingsID:
		glyph, bg, border, fg = "settings", base, base, p.Muted
	case panelExitID:
		glyph, bg, border, fg = "exit", base, base, p.Muted
	case win.IDOK:
		primary = true
	}
	if segment {
		bg, border, fg = base, base, p.Muted
		if selected {
			bg, border, fg = p.Surface, p.Border, p.Text
		} else if hot {
			bg, border, fg = p.Surface, p.Surface, p.Text
		}
	} else if primary {
		bg, border, fg = p.Accent, p.Accent, p.Surface
		if dark {
			fg = p.Canvas
		}
	} else if hot {
		bg, border = p.Subtle, p.Border
		if id == panelExitID {
			fg = p.Red
		}
	}
	// Keep the page tabs on their navigation palette through mouse-down.
	// Switching to the action button accent until release produces a flash.
	if pressed && enabled && id != viewMonitorID && id != viewAllID {
		bg, border, fg = p.Selected, p.Accent, p.Accent
	}
	if !enabled {
		bg, border, fg = base, base, p.Muted
	}
	drawSurface(dc, r, 0, base, base)
	card := r
	card.Left += dp(1)
	card.Right -= dp(1)
	card.Top += dp(1)
	card.Bottom -= dp(1)
	if selected && segment {
		shadow := card
		shadow.Top += dp(1)
		shadow.Bottom += dp(1)
		drawSurface(dc, shadow, dp(7), p.Border, p.Border)
	}
	drawSurface(dc, card, dp(7), bg, border)
	if win.GetFocus() == hwnd && win.SendMessage(hwnd, win.WM_QUERYUISTATE, 0, 0)&win.UISF_HIDEFOCUS == 0 {
		focus := card
		focus.Left += dp(2)
		focus.Right -= dp(2)
		focus.Top += dp(2)
		focus.Bottom -= dp(2)
		win.DrawFocusRect(dc, &focus)
	}
	iconSize, gap := dp(14), dp(6)
	if iconOnly {
		iconSize = dp(16)
		x, y := (r.Right-iconSize)/2, (r.Bottom-iconSize)/2
		iconGlyph(dc, win.RECT{Left: x, Top: y, Right: x + iconSize, Bottom: y + iconSize}, glyph, fg)
		return
	}
	labelBounds := card
	labelBounds.Left += dp(4)
	labelBounds.Right -= dp(4)
	flags := uint32(win.DT_CENTER | win.DT_SINGLELINE | win.DT_VCENTER | win.DT_END_ELLIPSIS)
	if glyph != "" {
		tw := labelWidth(dc, font, text)
		free := card.Right - card.Left
		if tw+iconSize+gap+dp(6) <= free {
			x := card.Left + (free-tw-gap-iconSize)/2
			y := card.Top + (card.Bottom-card.Top-iconSize)/2
			iconGlyph(dc, win.RECT{Left: x, Top: y, Right: x + iconSize, Bottom: y + iconSize}, glyph, fg)
			labelBounds.Left = x + iconSize + gap
			flags &^= win.DT_CENTER
		}
	}
	drawLabel(dc, labelBounds, text, font, fg, flags)
}
