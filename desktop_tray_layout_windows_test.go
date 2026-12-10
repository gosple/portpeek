//go:build windows && portpeek_gui

package main

import (
	"fmt"
	"os"
	"runtime"
	"testing"

	"github.com/lxn/win"
)

func TestTrayWatchLabelsFitNarrowPanel(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	previous := uiLanguage
	defer func() { uiLanguage = previous }()
	for _, lang := range []string{"en", "zh-CN"} {
		t.Run(lang, func(t *testing.T) {
			uiLanguage = lang
			p, err := newTrayPanel(&desktopShell{view: &desktopView{}}, fmt.Sprintf("PortPeek.Test.TrayLayout.%d.%s", os.Getpid(), lang))
			if err != nil {
				t.Fatal(err)
			}
			defer p.destroy()
			dpi := max(96, int32(win.GetDpiForWindow(p.hwnd)))
			w := int32(320) * dpi / 96
			win.SetWindowPos(p.hwnd, 0, 0, 0, w, w, win.SWP_NOMOVE|win.SWP_NOZORDER|win.SWP_NOACTIVATE)
			p.layout()
			var status win.RECT
			win.GetWindowRect(p.status, &status)
			dc := win.GetDC(p.hwnd)
			defer win.ReleaseDC(p.hwnd, dc)
			timestamp := tr("Last good read ", "上次成功读取 ") + "23:59:59"
			if labelWidth(dc, p.smallFont, timestamp) > status.Right-status.Left {
				t.Fatalf("%q clipped by status bounds %+v", timestamp, status)
			}
			wanted := [...]string{tr("All watches", "全部关注"), tr("Watched ports", "关注端口"), tr("Watched folders", "关注目录")}
			for i, tab := range p.tabs {
				var rect win.RECT
				win.GetWindowRect(tab, &rect)
				if label := viewGetText(tab); label != wanted[i] || labelWidth(dc, p.font, label)+p.scale(10) > rect.Right-rect.Left {
					t.Fatalf("tab %d: label %q, bounds %+v", i, label, rect)
				}
				if rect.Top < status.Bottom {
					t.Fatalf("tab overlaps timestamp: tab %+v, status %+v", rect, status)
				}
			}
		})
	}
}
