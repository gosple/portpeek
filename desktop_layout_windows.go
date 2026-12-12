//go:build windows && portpeek_gui

package main

import (
	"unsafe"

	"github.com/lxn/win"
)

type mainViewLayout struct {
	listCard, details, emptyIcon win.RECT
	field                        win.RECT
	navigation                   win.RECT
	brandText                    bool
}

func (v *desktopView) dp(n int32) int32 { return (n*v.dpi + 48) / 96 }

func (v *desktopView) controls() []win.HWND {
	return append([]win.HWND{v.status, v.search, v.refresh, v.list, v.detail, v.pathLabel, v.path, v.copyPath,
		v.monitorTab, v.allTab, v.settings, v.portInput, v.addPort, v.removeWatch, v.empty, v.watchButton,
		v.evidenceToggle, v.detailTitle, v.emptyTitle}, v.categoryTabs[:]...)
}

func (v *desktopView) updateFont(dpi int32) {
	if dpi == v.dpi {
		return
	}
	v.dpi = dpi
	old := []win.HFONT{v.font, v.headingFont, v.labelFont}
	v.font = uiFont(dpi, 12, win.FW_NORMAL)
	v.headingFont = uiFont(dpi, 13, win.FW_SEMIBOLD)
	v.labelFont = uiFont(dpi, 12, win.FW_NORMAL)
	for _, control := range v.controls() {
		font := v.font
		switch control {
		case v.detailTitle, v.emptyTitle:
			font = v.headingFont
		case v.status, v.pathLabel, v.empty:
			font = v.labelFont
		}
		win.SendMessage(control, win.WM_SETFONT, uintptr(font), 1)
	}
	for _, font := range old {
		if font != 0 {
			win.DeleteObject(win.HGDIOBJ(font))
		}
	}
	// A report list takes its row height from the small-image slot. The native
	// control retains hit testing, scrolling, selection and accessibility.
	if sizes := win.ImageList_Create(1, v.dp(mainListRowHeight), win.ILC_COLOR32, 1, 1); sizes != 0 {
		win.SendMessage(v.list, win.LVM_SETIMAGELIST, win.LVSIL_SMALL, uintptr(sizes))
		if v.rowSize != 0 {
			win.ImageList_Destroy(v.rowSize)
		}
		v.rowSize = sizes
	}
}

func (v *desktopView) destroy() {
	v.appIcons.destroy()
	stock := win.GetStockObject(win.DEFAULT_GUI_FONT)
	for _, h := range v.controls() {
		win.SendMessage(h, win.WM_SETFONT, uintptr(stock), 0)
	}
	for _, font := range []win.HFONT{v.font, v.headingFont, v.labelFont} {
		if font != 0 {
			win.DeleteObject(win.HGDIOBJ(font))
		}
	}
	if v.rowSize != 0 {
		win.SendMessage(v.list, win.LVM_SETIMAGELIST, win.LVSIL_SMALL, 0)
		win.ImageList_Destroy(v.rowSize)
	}
}

func (v *desktopView) resize() {
	var client win.RECT
	if !win.GetClientRect(v.parent, &client) || client.Right <= 0 || client.Bottom <= 0 {
		return
	}
	dpi := int32(win.GetDpiForWindow(v.parent))
	if dpi == 0 {
		dpi = 96
	}
	v.updateFont(dpi)
	width, height := client.Right*96/dpi, client.Bottom*96/dpi
	rect := func(x, y, w, h int32) win.RECT {
		return win.RECT{Left: v.dp(x), Top: v.dp(y), Right: v.dp(x + w), Bottom: v.dp(y + h)}
	}
	previous := v.canvas
	moved := false
	move := func(h win.HWND, x, y, w, ht int32) {
		r := rect(x, y, max(1, w), max(1, ht))
		var current win.RECT
		win.GetWindowRect(h, &current)
		origin := win.POINT{X: current.Left, Y: current.Top}
		win.ScreenToClient(v.parent, &origin)
		if origin.X == r.Left && origin.Y == r.Top && current.Right-current.Left == r.Right-r.Left && current.Bottom-current.Top == r.Bottom-r.Top {
			return
		}
		// Retaining old child pixels on resize leaves a piece of the old
		// action or badge when the new control is narrower.
		win.SetWindowPos(h, 0, r.Left, r.Top, r.Right-r.Left, r.Bottom-r.Top, win.SWP_NOACTIVATE|win.SWP_NOZORDER|win.SWP_NOCOPYBITS|win.SWP_NOREDRAW)
		moved = true
	}
	left, right := int32(22), width-22
	navStart, navWidth := (width-234)/2, int32(112)
	actionWidth := int32(84)
	v.canvas.brandText = width >= 690
	if !v.canvas.brandText {
		left, right = 12, width-12
		navStart, navWidth, actionWidth = 50, 102, 76
	}
	navY := int32(8)
	v.canvas.navigation = rect(navStart-3, navY-3, 2*navWidth+8, 34)
	move(v.monitorTab, navStart, navY, navWidth, 28)
	move(v.allTab, navStart+navWidth+2, navY, navWidth, 28)
	move(v.refresh, right-2*actionWidth-6, navY, actionWidth, 28)
	move(v.settings, right-actionWidth, navY, actionWidth, 28)
	content := right - left
	bar := int32(60)
	statusY := bar + 38
	fieldWidth := content - 168
	field := v.search
	if v.all {
		move(v.watchButton, right-158, bar, 158, 32)
		widths := [listenerCategoryCount]int32{40, 86, 94, 113}
		if uiLanguage == "zh-CN" {
			widths = [listenerCategoryCount]int32{48, 48, 48, 76}
		}
		x := left
		for i, tab := range v.categoryTabs {
			move(tab, x, bar+37, widths[i], 26)
			x += widths[i] + 4
		}
		statusY = bar + 66
	} else {
		input := min(int32(178), content-264)
		fieldWidth, field = input, v.portInput
		move(v.addPort, left+input+7, bar, 113, 32)
		move(v.watchButton, left+input+128, bar, 134, 32)
	}
	v.canvas.field = rect(left, bar, fieldWidth, 32)
	if v.highContrast {
		move(field, left, bar, fieldWidth, 32)
	} else {
		move(field, left+9, bar+7, fieldWidth-18, 21)
	}
	move(v.status, left, statusY, content, 19)
	start := statusY + 26
	count := len(v.visible)
	empty := count == 0
	hasPath := !empty && viewGetText(v.path) != ""
	headerHeight := int32(37)
	if hasPath {
		headerHeight += 22
	}
	wanted := headerHeight + v.detailTextHeight(content-26) + 9
	listHeight, detailHeight := mainSplit(height-start-12, int32(count), wanted)
	v.canvas.listCard = rect(left, start, content, listHeight)
	// If the selected row was in view, keep it visible as the viewport
	// shrinks. Preserve a user's independent scroll position otherwise.
	rowToKeep := -1
	var oldClient, selectedBounds win.RECT
	win.GetClientRect(v.list, &oldClient)
	if !empty && oldClient.Bottom > v.dp(listHeight-8) {
		selected := int32(win.SendMessage(v.list, win.LVM_GETNEXTITEM, ^uintptr(0), win.LVNI_SELECTED))
		if selected >= 0 && viewSendData(v.list, win.LVM_GETITEMRECT, uintptr(selected), unsafe.Pointer(&selectedBounds)) != 0 &&
			selectedBounds.Top < oldClient.Bottom && selectedBounds.Bottom > 0 {
			rowToKeep = int(selected)
		}
	}
	move(v.list, left+5, start+4, content-10, listHeight-8)
	showViewControl(v.list, !empty)
	// Keep native column texts available to accessibility clients. In high
	// contrast the system paints these columns using the user's color scheme.
	// Reserve the vertical scrollbar and inner card padding. Even a small
	// horizontal overflow would hide most of a row at the minimum height.
	colWidth := int32(v.dp(content - 40))
	widths := []int32{colWidth * 38 / 100, colWidth * 13 / 100, colWidth * 24 / 100, colWidth * 25 / 100}
	if !v.all {
		widths = []int32{colWidth / 3, colWidth / 5, colWidth - colWidth/3 - colWidth/5, 0}
	}
	for i, w := range widths {
		if int32(win.SendMessage(v.list, win.LVM_GETCOLUMNWIDTH, uintptr(i), 0)) != w {
			win.SendMessage(v.list, win.LVM_SETCOLUMNWIDTH, uintptr(i), uintptr(w))
		}
	}
	if rowToKeep >= 0 {
		win.SendMessage(v.list, win.LVM_ENSUREVISIBLE, uintptr(rowToKeep), 0)
	}
	v.canvas.emptyIcon = win.RECT{}
	if empty {
		emptyTitle, emptyHelp := tr("Your watchlist is empty", "还没有关注项"), tr("Add a TCP port or choose a project folder above.", "在上方输入 TCP 端口号，或选择要关注的项目目录。")
		if v.all {
			emptyTitle, emptyHelp = tr("No matching listeners", "没有匹配的监听"), tr("Try a different port, process or project name.", "可以换一个端口、进程名或项目名搜索。")
			if v.category != listenerAll && viewGetText(v.search) == "" {
				emptyTitle, emptyHelp = tr("No listeners in this category", "此分类暂无监听"), tr("Select All to see the other listeners.", "选择「全部」查看其他监听。")
			}
			if len(v.rows) == 0 {
				emptyTitle, emptyHelp = tr("No visible TCP listeners", "未发现可见的 TCP 监听"), tr("Refresh to check this device again.", "可以刷新后再次检查本机监听。")
			}
		}
		if v.err != nil {
			emptyTitle, emptyHelp = tr("Could not read listeners", "读取监听失败"), v.err.Error()
		}
		center := start + listHeight/2
		if listHeight >= 120 {
			v.canvas.emptyIcon = rect(left+content/2-18, center-44, 36, 36)
		} else {
			center -= 11
		}
		move(v.emptyTitle, left+8, center, content-16, 22)
		move(v.empty, left+8, center+27, content-16, 32)
		viewSetText(v.emptyTitle, emptyTitle)
		viewSetText(v.empty, emptyHelp)
	}
	showViewControl(v.emptyTitle, empty)
	showViewControl(v.empty, empty)
	v.canvas.details = win.RECT{}
	hasEvidence := !empty && v.evidenceText != ""
	if !empty {
		y := start + listHeight + 8
		v.canvas.details = rect(left, y, content, detailHeight)
		edge := right - 10
		action := func(h win.HWND, width int32) { edge -= width; move(h, edge, y+4, width, 27); edge -= 5 }
		if !v.all {
			action(v.removeWatch, 86)
		}
		if hasPath {
			action(v.copyPath, 101)
		}
		if hasEvidence {
			action(v.evidenceToggle, 104)
		}
		move(v.detailTitle, left+12, y+4, edge-left-14, 27)
		body := y + 37
		if hasPath {
			move(v.pathLabel, left+12, body, 60, 19)
			move(v.path, left+74, body, content-87, 19)
			body += 22
		}
		move(v.detail, left+12, body, content-24, y+detailHeight-body-7)
	}
	showViewControl(v.detailTitle, !empty)
	showViewControl(v.detail, !empty)
	showViewControl(v.evidenceToggle, hasEvidence)
	for _, h := range []win.HWND{v.path, v.pathLabel, v.copyPath} {
		showViewControl(h, hasPath)
	}
	showViewControl(v.removeWatch, !empty && !v.all)
	v.syncDetailScroll()
	if moved || previous != v.canvas {
		win.RedrawWindow(v.parent, nil, 0, win.RDW_INVALIDATE|win.RDW_ERASE|win.RDW_ALLCHILDREN)
	}
}

func (v *desktopView) syncDetailScroll() {
	var r win.RECT
	if !win.GetClientRect(v.detail, &r) || r.Bottom == 0 {
		return
	}
	// EM_POSFROMCHAR honors wrapping and the installed font metrics.
	lines := int(win.SendMessage(v.detail, win.EM_GETLINECOUNT, 0, 0))
	scroll := false
	if lines > 1 {
		last := win.SendMessage(v.detail, win.EM_LINEINDEX, uintptr(lines-1), 0)
		pos := win.SendMessage(v.detail, win.EM_POSFROMCHAR, last, 0)
		scroll = int32(int16(pos>>16))+v.dp(17) > r.Bottom || win.SendMessage(v.detail, win.EM_GETFIRSTVISIBLELINE, 0, 0) > 0
	}
	desktopUser32.NewProc("ShowScrollBar").Call(uintptr(v.detail), win.SB_VERT, uintptr(win.BoolToBOOL(scroll)))
}

func (v *desktopView) setAppearance(dark bool) {
	v.dark = dark
	contrast := desktopHighContrast()
	if contrast != v.highContrast {
		v.highContrast = contrast
		for _, h := range []win.HWND{v.portInput, v.search} {
			style := win.GetWindowLong(h, win.GWL_EXSTYLE)
			if contrast {
				style |= win.WS_EX_CLIENTEDGE
			} else {
				style &^= win.WS_EX_CLIENTEDGE
			}
			win.SetWindowLong(h, win.GWL_EXSTYLE, style)
			win.SetWindowPos(h, 0, 0, 0, 0, 0, win.SWP_NOMOVE|win.SWP_NOSIZE|win.SWP_NOZORDER|win.SWP_NOACTIVATE|win.SWP_FRAMECHANGED)
		}
		v.resize()
	}
	win.InvalidateRect(v.parent, nil, true)
	win.InvalidateRect(v.list, nil, true)
}

func (v *desktopView) surfaceMessage(hwnd win.HWND, msg uint32, w, l uintptr, dark bool) (uintptr, bool) {
	if hwnd != v.parent || v.highContrast || v.dpi == 0 {
		return 0, false
	}
	p := desktopColors(dark)
	switch msg {
	case win.WM_ERASEBKGND:
		var client win.RECT
		win.GetClientRect(hwnd, &client)
		dc := win.HDC(w)
		fillDarkRect(dc, &client, p.Canvas)
		border := p.Border
		focus := win.GetFocus()
		if focus == v.portInput || focus == v.search {
			border = p.Accent
		}
		drawSurface(dc, v.canvas.field, v.dp(6), p.Surface, border)
		nav := v.canvas.navigation
		drawSurface(dc, nav, v.dp(8), p.Subtle, p.Border)
		line := win.RECT{Top: nav.Bottom + v.dp(9), Right: client.Right, Bottom: nav.Bottom + v.dp(9) + 1}
		fillDarkRect(dc, &line, p.Border)
		size := v.dp(26)
		box := win.RECT{Left: v.dp(18), Top: (nav.Top + nav.Bottom - size) / 2}
		box.Right, box.Bottom = box.Left+size, box.Top+size
		icon := win.HICON(win.SendMessage(hwnd, win.WM_GETICON, 1, 0))
		if icon != 0 {
			win.DrawIconEx(dc, box.Left, box.Top, icon, size, size, 0, 0, win.DI_NORMAL)
		} else {
			iconGlyph(dc, box, "port", p.Accent)
		}
		if v.canvas.brandText {
			drawLabel(dc, win.RECT{Left: box.Right + v.dp(8), Top: nav.Top, Right: nav.Left - v.dp(10), Bottom: nav.Bottom}, "PortPeek", v.headingFont, p.Text, win.DT_VCENTER|win.DT_SINGLELINE)
		}
		for _, r := range []win.RECT{v.canvas.listCard, v.canvas.details} {
			if r.Bottom > r.Top {
				shadow := r
				shadow.Top += v.dp(1)
				shadow.Bottom += v.dp(1)
				drawSurface(dc, shadow, v.dp(10), p.Border, p.Border)
				drawSurface(dc, r, v.dp(10), p.Surface, p.Border)
			}
		}
		if r := v.canvas.emptyIcon; r.Right > r.Left {
			drawSurface(dc, r, v.dp(10), p.AccentSoft, p.AccentSoft)
			r.Left += v.dp(8)
			r.Top += v.dp(8)
			r.Right -= v.dp(8)
			r.Bottom -= v.dp(8)
			iconGlyph(dc, r, "watch", p.Accent)
		}
		return 1, true
	case win.WM_LBUTTONDOWN:
		x, y := int32(int16(l)), int32(int16(l>>16))
		f := v.canvas.field
		if x >= f.Left && x < f.Right && y >= f.Top && y < f.Bottom {
			if v.all {
				win.SetFocus(v.search)
			} else {
				win.SetFocus(v.portInput)
			}
			return 0, true
		}
	case win.WM_CTLCOLOREDIT, win.WM_CTLCOLORSTATIC:
		h := win.HWND(l)
		bg, fg := p.Canvas, p.Text
		switch h {
		case v.status:
			fg = p.Muted
		case v.detailTitle, v.emptyTitle, v.path, v.detail, v.search, v.portInput:
			bg = p.Surface
		case v.pathLabel, v.empty:
			bg, fg = p.Surface, p.Muted
		default:
			return 0, false
		}
		dc := win.HDC(w)
		win.SetTextColor(dc, fg)
		win.SetBkColor(dc, bg)
		setBrushColor.Call(w, uintptr(bg))
		return uintptr(win.GetStockObject(win.DC_BRUSH)), true
	}
	return 0, false
}

func (v *desktopView) drawList(lParam uintptr) uintptr {
	if v.highContrast {
		return win.CDRF_DODEFAULT
	}
	var draw win.NMCUSTOMDRAW
	desktopCopy.Call(uintptr(unsafe.Pointer(&draw)), lParam, unsafe.Sizeof(draw))
	if draw.DwDrawStage != win.CDDS_PREPAINT {
		return win.CDRF_DODEFAULT
	}
	var client win.RECT
	if !win.GetClientRect(v.list, &client) || client.Right <= 0 || client.Bottom <= 0 {
		return win.CDRF_DODEFAULT
	}
	// An item DC in a native report list can be clipped to the columns.
	// Paint the full client width in one frame, including the scroll gutter
	// and the area beneath the final row.
	paintBuffered(draw.Hdc, client, func(dc win.HDC) {
		p := desktopColors(v.dark)
		fillDarkRect(dc, &client, p.Surface)
		top := int(win.SendMessage(v.list, win.LVM_GETTOPINDEX, 0, 0))
		for index := max(0, top); index < len(v.visible); index++ {
			row := win.RECT{Left: win.LVIR_BOUNDS}
			if viewSendData(v.list, win.LVM_GETITEMRECT, uintptr(index), unsafe.Pointer(&row)) == 0 || row.Top >= client.Bottom {
				break
			}
			row.Left, row.Right = 0, client.Right
			v.paintRow(dc, p, row, index)
		}
	})
	return win.CDRF_SKIPDEFAULT
}

func (v *desktopView) paintRow(dc win.HDC, p desktopPalette, row win.RECT, index int) {
	selected := win.SendMessage(v.list, win.LVM_GETITEMSTATE, uintptr(index), win.LVIS_SELECTED) != 0
	bg := p.Surface
	if selected {
		bg = p.Selected
	}
	fillDarkRect(dc, &row, bg)
	mid := (row.Top + row.Bottom) / 2
	if selected && win.GetFocus() == v.list {
		mark := win.RECT{Left: row.Left + v.dp(2), Top: mid - v.dp(10), Right: row.Left + v.dp(5), Bottom: mid + v.dp(10)}
		drawSurface(dc, mark, v.dp(2), p.Accent, p.Accent)
	}
	var title, summary, tag, icon string
	var source listenerIconSource
	chipColor, chipBG := p.Muted, p.Subtle
	chipFont := v.labelFont
	followed, folderPath := false, false
	if v.all {
		g := v.groups[v.visible[index]]
		title, summary, tag, icon = g.Title, v.groupSummary(g), g.PortLabel, g.Icon
		source = g.processIcon
		followed, folderPath = g.Followed, g.Path != "" && g.Summary == g.Path
		chipColor, chipBG, chipFont = p.Accent, p.AccentSoft, v.headingFont
	} else {
		item := v.items[v.visible[index]]
		title, summary, tag = item.Label, item.Summary, item.State
		source = item.processIcon
		icon = "port"
		if item.Port == 0 {
			icon = "folder"
		}
		switch item.StatusKind {
		case "listening":
			chipColor, chipBG = p.Green, p.GreenSoft
		case "changed":
			chipColor, chipBG = p.Amber, p.AmberSoft
		case "unknown":
			chipColor, chipBG = p.Amber, p.AmberSoft
		}
	}
	badge := win.RECT{Left: row.Left + v.dp(11), Top: mid - v.dp(13), Right: row.Left + v.dp(37), Bottom: mid + v.dp(13)}
	v.appIcons.drawBadge(dc, badge, source, icon, p, v.dp)
	tagWidth := labelWidth(dc, chipFont, tag) + v.dp(23)
	chip := win.RECT{Left: row.Right - v.dp(14) - tagWidth, Right: row.Right - v.dp(14), Top: mid - v.dp(11), Bottom: mid + v.dp(11)}
	drawSurface(dc, chip, v.dp(8), chipBG, chipBG)
	drawLabel(dc, chip, tag, chipFont, chipColor, win.DT_VCENTER|win.DT_CENTER|win.DT_SINGLELINE|win.DT_NOPREFIX)
	flags := uint32(win.DT_VCENTER | win.DT_SINGLELINE | win.DT_END_ELLIPSIS | win.DT_NOPREFIX)
	line := win.RECT{Left: badge.Right + v.dp(10), Right: chip.Left - v.dp(10), Top: mid - v.dp(18), Bottom: mid + v.dp(1)}
	left := line.Left
	if followed {
		star := line
		star.Right = star.Left + v.dp(17)
		drawLabel(dc, star, "★", v.headingFont, p.Accent, flags)
		line.Left = star.Right
	}
	drawLabel(dc, line, title, v.headingFont, p.Text, flags)
	line.Left = left
	if folderPath {
		flags = flags&^win.DT_END_ELLIPSIS | win.DT_PATH_ELLIPSIS
	}
	line.Top, line.Bottom = mid+v.dp(1), mid+v.dp(19)
	drawLabel(dc, line, summary, v.labelFont, p.Muted, flags)
	if index+1 < len(v.visible) {
		rule := win.RECT{Left: row.Left + v.dp(15), Top: row.Bottom - 1, Right: row.Right - v.dp(15), Bottom: row.Bottom}
		fillDarkRect(dc, &rule, p.Border)
	}

}
