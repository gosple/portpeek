package main

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func stepUI(m portList, msg tea.Msg) (portList, tea.Cmd) {
	model, cmd := m.Update(msg)
	return model.(portList), cmd
}

func TestUIWindowAndProjectPaths(t *testing.T) {
	root := filepath.Join(t.TempDir(), strings.Repeat("shared-", 16))
	first, second := filepath.Join(root, "甲", "shop"), filepath.Join(root, "乙", "shop")
	rows := []listener{
		{port: 3000, address: "127.0.0.1", name: "长名字的进程以及更多内容", pid: 12345, cwd: first},
		{port: 3001, address: "::1", name: "node", pid: 23456, cwd: second},
	}
	m, _ := stepUI(portList{width: 80, height: 12}, snapshotMsg{rows: snapshotRows(rows)})
	view := m.View()
	if !view.AltScreen {
		t.Fatal("expected an interactive terminal screen")
	}
	list := ansi.Strip(view.Content)
	for _, value := range []string{"3000", "3001", "127.0.0.1", "12345", "甲", "乙"} {
		if !strings.Contains(list, value) {
			t.Errorf("missing %q in %q", value, list)
		}
	}
	for _, w := range []int{35, 65, 100} {
		m, _ = stepUI(m, tea.WindowSizeMsg{Width: w, Height: 8})
		for _, line := range strings.Split(m.View().Content, "\n") {
			if ansi.StringWidth(line) > w {
				t.Fatalf("window width %d, got %d for %q", w, ansi.StringWidth(line), line)
			}
		}
	}
	m, _ = stepUI(m, tea.KeyPressMsg{Code: tea.KeyDown})
	m, cmd := stepUI(m, tea.KeyPressMsg{Code: tea.KeyEnter})
	if cmd != nil || !m.detail {
		t.Fatal("detail was not requested")
	}
	// Reflow a full path across lines on a small terminal. Scrolling to the last
	// line must expose the rest of its evidence instead of discarding it.
	m, _ = stepUI(m, tea.WindowSizeMsg{Width: 26, Height: 5})
	if lines := strings.Join(m.detailLines(), ""); !strings.Contains(lines, second) || !strings.Contains(lines, "工作目录") {
		t.Fatalf("lost full evidence when wrapping: %s", lines)
	}
	m, _ = stepUI(m, tea.KeyPressMsg{Code: tea.KeyEnd})
	if m.detailOffset == 0 || !strings.Contains(ansi.Strip(m.View().Content), "子项目") {
		t.Fatalf("cannot scroll to end of detail: %s", m.View().Content)
	}
	m, _ = stepUI(m, tea.KeyPressMsg{Code: tea.KeyEsc})
	if m.detail || m.cursor != 1 {
		t.Fatal("return from detail lost selection")
	}
}

func TestUIRefreshEmptyAndFailed(t *testing.T) {
	initial := []listener{{port: 123, pid: 1}, {port: 456, pid: 2}}
	m, _ := stepUI(portList{width: 90, height: 12}, snapshotMsg{rows: snapshotRows(initial)})
	m, _ = stepUI(m, tea.KeyPressMsg{Code: tea.KeyDown})
	m, _ = stepUI(m, tea.KeyPressMsg{Code: 'r'})
	m, cmd := stepUI(m, tea.KeyPressMsg{Code: tea.KeyEnter})
	if cmd != nil || m.detail {
		t.Fatal("cannot open a row whose refresh is pending")
	}
	m, _ = stepUI(m, snapshotMsg{rows: snapshotRows([]listener{{port: 10, pid: 3}, initial[0], initial[1]})})
	if m.cursor != 2 {
		t.Fatalf("selection did not follow the socket after refresh: %d", m.cursor)
	}
	m, _ = stepUI(m, snapshotMsg{err: errors.New("拒绝访问")})
	if s := ansi.Strip(m.View().Content); !strings.Contains(s, "保留上次结果") || !strings.Contains(s, "拒绝访问") {
		t.Fatal("failed refresh showed stale rows as current")
	}
	m, _ = stepUI(m, tea.KeyPressMsg{Code: 'r'})
	m, _ = stepUI(m, tea.KeyPressMsg{Code: tea.KeyEnter})
	m, _ = stepUI(m, snapshotMsg{})
	if m.detail || !strings.Contains(m.View().Content, "未发现可见") {
		t.Fatal("empty refresh did not return to empty list")
	}
	m, _ = stepUI(m, snapshotMsg{err: errors.New("读取出错")})
	if !strings.Contains(m.View().Content, "读取 TCP 监听列表失败") {
		t.Fatal("could not distinguish a failed query from an empty result")
	}
}

func TestUIPageKeys(t *testing.T) {
	rows := make([]listener, 20)
	for i := range rows {
		rows[i] = listener{port: 3000 + i, pid: -1}
	}
	m, _ := stepUI(portList{width: 75, height: 8}, snapshotMsg{rows: snapshotRows(rows)})
	m, _ = stepUI(m, tea.KeyPressMsg{Code: tea.KeyPgDown})
	if m.cursor != 5 || !strings.Contains(m.View().Content, "3005") || strings.Contains(m.View().Content, "3000") {
		t.Fatal("page down did not move to the next page")
	}
	m, _ = stepUI(m, tea.KeyPressMsg{Code: tea.KeyPgUp})
	if m.cursor != 0 {
		t.Fatal("page up did not restore the first page")
	}
	_, quit := stepUI(m, tea.KeyPressMsg{Code: 'q'})
	if quit == nil {
		t.Fatal("q did not exit")
	}
}

func TestEnglishUI(t *testing.T) {
	previous := uiLanguage
	t.Cleanup(func() { uiLanguage = previous })
	uiLanguage = "en"
	m := portList{width: 85, height: 9, busy: true}
	check := func(want ...string) {
		t.Helper()
		view := ansi.Strip(m.View().Content)
		for _, s := range want {
			if !strings.Contains(view, s) {
				t.Errorf("missing %q in %q", s, view)
			}
		}
	}
	check("TCP listeners", "Reading local TCP listeners", "q Quit")
	m, _ = stepUI(m, snapshotMsg{})
	check("No visible TCP listeners found.")
	m, _ = stepUI(m, snapshotMsg{rows: snapshotRows([]listener{{address: "::1", port: 3000, name: "本地服务", pid: 42}})})
	check("Port", "Address", "Process / PID", "Project / source", "本地服务 / 42")
	m, _ = stepUI(m, tea.WindowSizeMsg{Width: 35, Height: 10})
	check("3000", "Enter View", "q Quit")
	m, _ = stepUI(m, tea.KeyPressMsg{Code: tea.KeyEnter})
	check("Listener details", "Listening address   [::1]:3000", "本地服务 / 42", "Esc Back", "q Quit")
	m, _ = stepUI(m, tea.KeyPressMsg{Code: tea.KeyEsc})
	m, _ = stepUI(m, snapshotMsg{err: errors.New("test error")})
	check("Refresh failed.", "3000")
}
