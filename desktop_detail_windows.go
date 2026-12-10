//go:build windows && portpeek_gui

package main

import (
	"strings"

	"github.com/lxn/win"
)

const mainListRowHeight = 44

// Fit short lists and details to their actual contents. If both require
// scrolling, keep several visible rows while making the lower half available
// to the addresses and evidence for the selected group.
func mainSplit(available, rows, detailWanted int32) (list, detail int32) {
	if rows == 0 {
		return min(max(1, available), 180), 0
	}
	const gap = 8
	listWanted := rows*(mainListRowHeight+1) + 8
	listMinimum := min(listWanted, max(int32(mainListRowHeight+8), available*42/100))
	detail = min(max(48, detailWanted), max(1, available-gap-listMinimum))
	list = min(listWanted, max(1, available-gap-detail))
	return list, detail
}

func (v *desktopView) detailTextHeight(width int32) int32 {
	value := viewGetText(v.detail)
	if value == "" || v.dpi <= 0 {
		return 18
	}
	// Measure with the actual chosen CJK/system font and the width available
	// after the edit control's text margins and a possible scrollbar.
	dc := win.GetDC(v.detail)
	if dc == 0 {
		return int32(strings.Count(value, "\n")+1) * 19
	}
	defer win.ReleaseDC(v.detail, dc)
	old := win.SelectObject(dc, win.HGDIOBJ(v.font))
	defer win.SelectObject(dc, old)
	r := win.RECT{Right: v.dp(max(10, width-20))}
	flags := uint32(win.DT_CALCRECT | win.DT_WORDBREAK | win.DT_EDITCONTROL | win.DT_NOPREFIX)
	win.DrawTextEx(dc, viewUTF16(value), -1, &r, flags, nil)
	return max(18, (r.Bottom*96+v.dpi-1)/v.dpi+2)
}

func (v *desktopView) presentDetail(id, title, path, summary, evidence string, force bool) {
	if !force && id == v.selected {
		return
	}
	if v.err != nil {
		summary = tr("Status unknown. Could not read the listener list: ", "状态未知。读取监听列表失败。") + v.err.Error() + "\r\n" + summary
	}
	same := v.selected == id
	v.selected, v.endpointText, v.evidenceText = id, summary, evidence
	win.EnableWindow(v.removeWatch, !v.all && id != "")
	win.EnableWindow(v.copyPath, path != "")
	if viewGetText(v.detailTitle) != title {
		viewSetText(v.detailTitle, title)
	}
	if viewGetText(v.path) != path {
		viewSetText(v.path, path)
	}
	v.refreshDetailText(same)
	v.resize()
}

func (v *desktopView) setEvidenceOpen(open bool) {
	v.evidenceOpen = open
	viewSetText(v.evidenceToggle, tr("Show evidence", "查看依据"))
	if open {
		viewSetText(v.evidenceToggle, tr("Hide evidence", "收起依据"))
	}
	v.refreshDetailText(false)
	v.resize()
}

func (v *desktopView) refreshDetailText(keepScroll bool) {
	text := v.endpointText
	if v.evidenceOpen && v.evidenceText != "" {
		if text != "" {
			text += "\r\n\r\n"
		}
		text += v.evidenceText
	}
	// WM_SETTEXT would discard a user's selection or scroll position every
	// time the next polling interval completed with the same endpoints.
	if viewGetText(v.detail) == text {
		return
	}
	var top uintptr
	if keepScroll {
		top = win.SendMessage(v.detail, win.EM_GETFIRSTVISIBLELINE, 0, 0)
	}
	viewSetText(v.detail, text)
	if top > 0 {
		win.SendMessage(v.detail, win.EM_LINESCROLL, 0, top)
	}
}
