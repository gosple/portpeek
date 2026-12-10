//go:build windows && portpeek_gui

package main

import (
	"fmt"
	"os"
	"runtime"
	"slices"
	"testing"
	"time"

	"github.com/lxn/win"
	"golang.org/x/sys/windows/registry"
)

func TestDesktopPreferences(t *testing.T) {
	path := fmt.Sprintf(`Software\PortPeek.Test.%d.%d`, os.Getpid(), time.Now().UnixNano())
	defer registry.DeleteKey(registry.CURRENT_USER, path)
	defaults := desktopPreferences{RefreshSeconds: 60, Theme: "system", Language: "system"}
	if p, err := readDesktopPreferences(path); p != defaults || err != nil {
		t.Fatalf("new install: %+v, %v", p, err)
	}
	if err := saveDesktopPreferences(path, defaults); err != nil {
		t.Fatalf("create isolated user preferences: %v", err)
	}
	if p := (desktopPreferences{RefreshSeconds: -2, Theme: "invalid", Language: "?"}).normalized(); p != defaults {
		t.Fatalf("invalid preferences: %+v", p)
	}
	for _, seconds := range []int{5, 10, 30, 60} {
		if got := (desktopPreferences{RefreshSeconds: seconds}).normalized().RefreshSeconds; got != seconds {
			t.Fatalf("existing %d-second setting changed to %d", seconds, got)
		}
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	parent := win.CreateWindowEx(0, viewUTF16("STATIC"), nil, win.WS_OVERLAPPEDWINDOW, 0, 0, 640, 480, 0, 0, win.GetModuleHandle(nil), nil)
	if parent == 0 {
		t.Fatal("create settings owner")
	}
	defer win.DestroyWindow(parent)
	s := desktopShell{hwnd: parent, watchKey: path, settings: defaults}
	s.openSettings()
	d := s.settingsDialog
	if d == nil || !win.IsWindowVisible(d.hwnd) {
		t.Fatal("settings did not open")
	}
	// The styled refresh field remains a native, keyboard-operable combo.
	refresh := d.combos[0]
	win.SendMessage(refresh, win.CB_SHOWDROPDOWN, 1, 0)
	if win.SendMessage(refresh, win.CB_GETDROPPEDSTATE, 0, 0) == 0 {
		t.Fatal("refresh choices did not open")
	}
	win.SendMessage(refresh, win.WM_KEYDOWN, win.VK_DOWN, 0)
	win.SendMessage(refresh, win.CB_SHOWDROPDOWN, 0, 0)
	if got := int(win.SendMessage(refresh, win.CB_GETCURSEL, 0, 0)); got != slices.Index(refreshChoices, 300) || viewGetText(refresh) != tr("5 minutes", "5 分钟") {
		t.Fatal("native keyboard selection or its displayed text was lost")
	}
	selectOption := func(index int, option int) {
		win.SendMessage(d.combos[index], win.CB_SETCURSEL, uintptr(option), 0)
	}
	selectOption(1, 2)
	selectOption(2, 1)
	win.SendMessage(d.hwnd, win.WM_COMMAND, win.IDOK, 0)
	want := desktopPreferences{RefreshSeconds: 300, Theme: "dark", Language: "zh-CN"}
	if p, err := readDesktopPreferences(path); err != nil || p != want || s.settings != want || s.refreshInterval() != 5*time.Minute || win.IsWindowVisible(d.hwnd) {
		t.Fatalf("saving settings: stored=%+v, current=%+v, err=%v", p, s.settings, err)
	}
	s.openSettings()
	selectOption(0, 0)
	win.SendMessage(d.hwnd, win.WM_COMMAND, win.IDCANCEL, 0)
	if s.settings != want || win.IsWindowVisible(d.hwnd) {
		t.Fatal("cancel changed preferences or left the dialog open")
	}
	s.openSettings()
	selectOption(0, slices.Index(refreshChoices, manualRefresh))
	win.SendMessage(d.hwnd, win.WM_COMMAND, win.IDOK, 0)
	want.RefreshSeconds = manualRefresh
	if p, err := readDesktopPreferences(path); err != nil || p != want || s.settings != want || s.refreshInterval() >= 0 {
		t.Fatalf("manual-only save: stored=%+v, current=%+v, err=%v", p, s.settings, err)
	}
	oldLanguage := uiLanguage
	t.Cleanup(func() { uiLanguage = oldLanguage })
	t.Setenv("PORTPEEK_LANG", "")
	s.initSettings()
	if uiLanguage != "zh-CN" {
		t.Fatal("stored language not used at startup")
	}
	t.Setenv("PORTPEEK_LANG", "en")
	uiLanguage = detectLanguage()
	s.initSettings()
	if uiLanguage != "en" {
		t.Fatal("per-launch language override did not take precedence")
	}
}
