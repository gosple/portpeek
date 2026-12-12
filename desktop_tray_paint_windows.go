//go:build windows && portpeek_gui

package main

import (
	"fmt"
	"unsafe"

	"github.com/lxn/win"
	"golang.org/x/sys/windows"
)

var (
	trayRoundRegion = windows.NewLazySystemDLL("gdi32.dll").NewProc("CreateRoundRectRgn")
	traySetRegion   = desktopUser32.NewProc("SetWindowRgn")
)

func (p *trayPanel) scale(n int32) int32 { return (n*max(96, p.dpi) + 48) / 96 }

// A composited frame gives Win11 responsibility for antialiased corners and
// a real exterior shadow. A window region would disable those DWM effects.
func (p *trayPanel) setCompositorFrame() {
	if titleBarAttribute.Find() != nil {
		return
	}
	var rounded int32 = 2 // DWMWCP_ROUND
	hr, _, _ := titleBarAttribute.Call(uintptr(p.hwnd), 33, uintptr(unsafe.Pointer(&rounded)), unsafe.Sizeof(rounded))
	p.composed = int32(hr) >= 0
	if p.composed {
		enabled := int32(2) // DWMNCRP_ENABLED
		titleBarAttribute.Call(uintptr(p.hwnd), 2, uintptr(unsafe.Pointer(&enabled)), unsafe.Sizeof(enabled))
		margins := [4]int32{1, 1, 1, 1}
		windows.NewLazySystemDLL("dwmapi.dll").NewProc("DwmExtendFrameIntoClientArea").Call(uintptr(p.hwnd), uintptr(unsafe.Pointer(&margins)))
	}
}

func (p *trayPanel) frameColor() {
	if p.composed {
		border := desktopColors(p.shell.dark).Border
		titleBarAttribute.Call(uintptr(p.hwnd), 34, uintptr(unsafe.Pointer(&border)), unsafe.Sizeof(border))
	}
}

func (p *trayPanel) shape(r win.RECT, dpi int32) {
	if p.composed {
		return
	}
	size := win.SIZE{CX: r.Right, CY: r.Bottom}
	if size == p.regionSize && dpi == p.regionDPI || r.Right < 1 || r.Bottom < 1 {
		return
	}
	p.regionSize, p.regionDPI = size, dpi
	edge := uintptr(p.scale(22))
	region, _, _ := trayRoundRegion.Call(0, 0, uintptr(r.Right+1), uintptr(r.Bottom+1), edge, edge)
	if region != 0 {
		ok, _, _ := traySetRegion.Call(uintptr(p.hwnd), region, 1)
		if ok == 0 {
			win.DeleteObject(win.HGDIOBJ(region))
		}
	}
}

func (p *trayPanel) paintMessage(hwnd win.HWND, msg uint32, w, l uintptr) (uintptr, bool) {
	switch msg {
	case win.WM_PAINT, win.WM_PRINTCLIENT, win.WM_ERASEBKGND:
		var ps win.PAINTSTRUCT
		dc := win.HDC(w)
		if msg == win.WM_PAINT {
			dc = win.BeginPaint(hwnd, &ps)
			defer win.EndPaint(hwnd, &ps)
		}
		var r win.RECT
		win.GetClientRect(hwnd, &r)
		c := desktopColors(p.shell.dark)
		drawSurface(dc, r, 0, c.Canvas, c.Canvas)
		if !p.composed {
			drawSurface(dc, r, p.scale(11), c.Canvas, c.Border)
		}
		drawSurface(dc, win.RECT{Left: 1, Top: r.Bottom - p.scale(48), Right: r.Right - 1, Bottom: r.Bottom - p.scale(48) + 1}, 0, c.Border, c.Border)
		return 1, true
	case win.WM_DRAWITEM:
		if l == 0 {
			return 0, false
		}
		var item win.DRAWITEMSTRUCT
		desktopCopy.Call(uintptr(unsafe.Pointer(&item)), l, unsafe.Sizeof(item))
		switch item.CtlID {
		case panelBrandID, panelHeadingID, panelStatusID, panelEmptyID:
			p.paintSection(item)
			return 1, true
		}
	}
	return 0, false
}

const trayTextFlags = win.DT_VCENTER | win.DT_SINGLELINE | win.DT_NOPREFIX | win.DT_END_ELLIPSIS

func (p *trayPanel) paintSection(item win.DRAWITEMSTRUCT) {
	dc, r := item.HDC, item.RcItem
	c := desktopColors(p.shell.dark)
	dp := p.scale
	drawSurface(dc, r, 0, c.Canvas, c.Canvas)
	switch item.CtlID {
	case panelBrandID:
		markSize := dp(28)
		mark := win.RECT{Left: dp(1), Top: (r.Bottom - markSize) / 2, Right: dp(1) + markSize, Bottom: (r.Bottom + markSize) / 2}
		p.brandMark(dc, mark, c)
		drawLabel(dc, win.RECT{Left: mark.Right + dp(8), Right: r.Right, Bottom: r.Bottom}, "PortPeek", p.brandFont, c.Text, trayTextFlags)
	case panelHeadingID:
		if len(p.all) == 0 {
			return
		}
		active := 0
		for _, target := range p.all {
			if target.StatusKind == "listening" || target.StatusKind == "changed" {
				active++
			}
		}
		summary := fmt.Sprintf(tr("%d / %d listening", "%d / %d 项监听中"), active, len(p.all))
		fg, bg := c.Green, c.GreenSoft
		if p.shell.lastErr != nil || p.shell.lastRead.IsZero() {
			summary = tr("Status unknown", "状态未知")
			fg, bg = c.Amber, c.AmberSoft
		} else if active == 0 {
			fg, bg = c.Muted, c.Subtle
		}
		p.badge(dc, r, summary, fg, bg, true)
	case panelStatusID:
		var text string
		switch {
		case p.shell.busy:
			text = tr("Refreshing…", "正在刷新…")
		case p.shell.lastErr != nil && !p.shell.lastRead.IsZero():
			text = tr("Last good read ", "上次成功读取 ") + p.shell.lastRead.Format("15:04:05")
		case p.shell.lastErr != nil:
			text = tr("Read failed", "读取失败")
		case !p.shell.lastRead.IsZero():
			text = tr("Updated ", "更新于 ") + p.shell.lastRead.Format("15:04:05")
		}
		drawLabel(dc, r, text, p.smallFont, c.Muted, trayTextFlags|win.DT_RIGHT)
	case panelEmptyID:
		r.Bottom -= dp(5)
		drawSurface(dc, r, dp(9), c.Surface, c.Border)
		title, help := p.emptyCopy()
		cx, cy := r.Right/2, (r.Top+r.Bottom)/2
		tile := win.RECT{Left: cx - dp(16), Top: cy - dp(45), Right: cx + dp(16), Bottom: cy - dp(13)}
		titleRect := win.RECT{Left: dp(8), Top: cy - dp(5), Right: r.Right - dp(8), Bottom: cy + dp(17)}
		helpRect := win.RECT{Left: dp(8), Top: cy + dp(19), Right: r.Right - dp(8), Bottom: cy + dp(41)}
		align := uint32(trayTextFlags | win.DT_CENTER)
		if r.Bottom-r.Top < dp(96) {
			tile = win.RECT{Left: dp(12), Top: cy - dp(16), Right: dp(44), Bottom: cy + dp(16)}
			titleRect = win.RECT{Left: dp(54), Top: cy - dp(19), Right: r.Right - dp(8), Bottom: cy + dp(1)}
			helpRect = win.RECT{Left: titleRect.Left, Top: cy + dp(1), Right: titleRect.Right, Bottom: cy + dp(20)}
			align = trayTextFlags
		}
		drawSurface(dc, tile, dp(9), c.AccentSoft, c.AccentSoft)
		iconGlyph(dc, win.RECT{Left: tile.Left + dp(7), Top: tile.Top + dp(7), Right: tile.Right - dp(7), Bottom: tile.Bottom - dp(7)}, "watch", c.Accent)
		drawLabel(dc, titleRect, title, p.headingFont, c.Text, align)
		drawLabel(dc, helpRect, help, p.font, c.Muted, align)
	}
}

func (p *trayPanel) emptyCopy() (string, string) {
	switch p.scope {
	case 1:
		return tr("No watched ports", "还没有关注端口"), tr("Add a TCP port in the main window.", "在主窗口添加要监控的 TCP 端口。")
	case 2:
		return tr("No watched folders", "还没有关注目录"), tr("Add a project folder in the main window.", "在主窗口添加要监控的项目目录。")
	default:
		return tr("No watches yet", "还没有关注项"), tr("Add a port or project folder in the main window.", "在主窗口添加要监控的端口或项目目录。")
	}
}

// A small version of PortPeek's bracket-and-colon mark. Keep the symbol sharp
// at notification-area scale without loading a second icon resource.
func (p *trayPanel) brandMark(dc win.HDC, r win.RECT, c desktopPalette) {
	bg, frame, signal := win.RGB(46, 43, 78), win.RGB(245, 243, 255), win.RGB(138, 231, 255)
	if desktopHighContrast() {
		bg, frame, signal = c.Text, c.Surface, c.Surface
	}
	drawSurface(dc, r, p.scale(7), bg, bg)
	fill := func(x, y, w, h int32, col win.COLORREF) {
		b := win.RECT{Left: r.Left + p.scale(x), Top: r.Top + p.scale(y), Right: r.Left + p.scale(x+w), Bottom: r.Top + p.scale(y+h)}
		drawSurface(dc, b, 0, col, col)
	}
	fill(5, 9, 2, 10, frame)
	fill(5, 8, 5, 2, frame)
	fill(5, 18, 5, 2, frame)
	fill(21, 9, 2, 10, frame)
	fill(18, 8, 5, 2, frame)
	fill(18, 18, 5, 2, frame)
	fill(13, 10, 2, 2, signal)
	fill(13, 16, 2, 2, signal)
}

func (p *trayPanel) badge(dc win.HDC, r win.RECT, text string, fg, bg win.COLORREF, header bool) int32 {
	dp := p.scale
	var measured win.RECT
	last := win.SelectObject(dc, win.HGDIOBJ(p.smallFont))
	win.DrawTextEx(dc, viewUTF16(text), -1, &measured, win.DT_CALCRECT|win.DT_SINGLELINE|win.DT_NOPREFIX, nil)
	win.SelectObject(dc, last)
	limit := (r.Right - r.Left) * 43 / 100
	if header {
		limit = r.Right - r.Left
	}
	w := min(measured.Right+dp(25), max(dp(32), limit))
	h := dp(21)
	cy := (r.Top + r.Bottom) / 2
	b := win.RECT{Left: r.Right - w, Top: cy - h/2, Right: r.Right, Bottom: cy + (h+1)/2}
	drawSurface(dc, b, dp(10), bg, bg)
	dot := win.RECT{Left: b.Left + dp(8), Top: cy - dp(2), Right: b.Left + dp(13), Bottom: cy + dp(3)}
	drawSurface(dc, dot, dp(3), fg, fg)
	b.Left += dp(17)
	b.Right -= dp(6)
	drawLabel(dc, b, text, p.smallFont, fg, trayTextFlags)
	return r.Right - w
}

func selectedTrayColors(c desktopPalette, highContrast bool) desktopPalette {
	c.Surface, c.Border = c.Selected, c.Accent
	if highContrast {
		text := win.COLORREF(win.GetSysColor(win.COLOR_HIGHLIGHTTEXT))
		c.Text, c.Muted, c.Accent, c.Green, c.Amber, c.Border = text, text, text, text, text, text
		c.Subtle, c.AccentSoft, c.GreenSoft, c.AmberSoft = c.Selected, c.Selected, c.Selected, c.Selected
	}
	return c
}

func (p *trayPanel) paintList(ptr uintptr) uintptr {
	var draw win.NMCUSTOMDRAW
	desktopCopy.Call(uintptr(unsafe.Pointer(&draw)), ptr, unsafe.Sizeof(draw))
	switch draw.DwDrawStage {
	case win.CDDS_PREPAINT:
		return win.CDRF_NOTIFYITEMDRAW | win.CDRF_NOTIFYPOSTPAINT
	case win.CDDS_POSTPAINT:
		// The native list paints its subitem backgrounds below the last row.
		// Restore the panel canvas in that unused area.
		if len(p.items) > 0 {
			row := win.RECT{Left: win.LVIR_BOUNDS}
			var r win.RECT
			if viewSendData(p.list, win.LVM_GETITEMRECT, uintptr(len(p.items)-1), unsafe.Pointer(&row)) != 0 && win.GetClientRect(p.list, &r) && row.Bottom < r.Bottom {
				r.Top = max(r.Top, row.Bottom)
				canvas := desktopColors(p.shell.dark).Canvas
				drawSurface(draw.Hdc, r, 0, canvas, canvas)
			}
		}
	case win.CDDS_ITEMPREPAINT:
		index := int(draw.DwItemSpec)
		if index < 0 || index >= len(p.items) {
			return win.CDRF_DODEFAULT
		}
		c, dp := desktopColors(p.shell.dark), p.scale
		var client win.RECT
		win.GetClientRect(p.list, &client)
		r := win.RECT{Left: win.LVIR_BOUNDS}
		if viewSendData(p.list, win.LVM_GETITEMRECT, draw.DwItemSpec, unsafe.Pointer(&r)) == 0 {
			return win.CDRF_DODEFAULT
		}
		r.Left, r.Right = 0, client.Right
		drawSurface(draw.Hdc, r, 0, c.Canvas, c.Canvas)
		selection := win.SendMessage(p.list, win.LVM_GETITEMSTATE, draw.DwItemSpec, win.LVIS_SELECTED|win.LVIS_FOCUSED)
		if selection&win.LVIS_SELECTED != 0 {
			c = selectedTrayColors(c, desktopHighContrast())
		}
		// Clip a shared rounded surface to this row's band. Middle rows are
		// contiguous; only the outside of the first/last row has rounded corners.
		saved := win.SaveDC(draw.Hdc)
		win.IntersectClipRect(draw.Hdc, r.Left, r.Top, r.Right, r.Bottom)
		card := r
		if index > 0 {
			card.Top -= dp(14)
		}
		if index < len(p.items)-1 {
			card.Bottom += dp(14)
		}
		drawSurface(draw.Hdc, card, dp(10), c.Surface, c.Border)
		if index < len(p.items)-1 {
			drawSurface(draw.Hdc, win.RECT{Left: r.Left + dp(10), Top: r.Bottom - 1, Right: r.Right - dp(10), Bottom: r.Bottom}, 0, c.Border, c.Border)
		}
		win.RestoreDC(draw.Hdc, saved)
		target := p.items[index]
		cy := (r.Top + r.Bottom) / 2
		tile := win.RECT{Left: dp(10), Top: cy - dp(15), Right: dp(40), Bottom: cy + dp(15)}
		glyph := "port"
		if target.Port == 0 {
			glyph = "folder"
		}
		p.shell.view.appIcons.drawBadge(draw.Hdc, tile, target.processIcon, glyph, c, dp)
		fg, bg := c.Muted, c.Subtle
		switch target.StatusKind {
		case "listening":
			fg, bg = c.Green, c.GreenSoft
		case "changed", "unknown":
			fg, bg = c.Amber, c.AmberSoft
		}
		left := p.badge(draw.Hdc, win.RECT{Left: r.Left, Top: r.Top, Right: r.Right - dp(10), Bottom: r.Bottom - dp(20)}, target.State, fg, bg, false)
		label := win.RECT{Left: tile.Right + dp(9), Top: cy - dp(19), Right: max(tile.Right+dp(10), left-dp(8)), Bottom: cy + dp(1)}
		drawLabel(draw.Hdc, label, target.Label, p.headingFont, c.Text, trayTextFlags)
		detail := target.Summary
		if detail == "" && target.Path != "" {
			detail = target.Path
		}
		if detail == "" {
			detail = tr("Waiting for a successful read", "等待成功读取")
		}
		label.Top, label.Bottom = cy+dp(1), cy+dp(19)
		// The status badge only occupies the title line.
		label.Right = r.Right - dp(10)
		flags := uint32(trayTextFlags)
		if detail == target.Path {
			flags = flags&^win.DT_END_ELLIPSIS | win.DT_PATH_ELLIPSIS
		}
		drawLabel(draw.Hdc, label, detail, p.smallFont, c.Muted, flags)
		if selection&win.LVIS_FOCUSED != 0 && win.GetFocus() == p.list && desktopHighContrast() {
			win.DrawFocusRect(draw.Hdc, &r)
		}
		return win.CDRF_SKIPDEFAULT
	}
	return win.CDRF_DODEFAULT
}
