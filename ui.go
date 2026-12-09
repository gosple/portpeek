package main

import (
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

var (
	uiAccent = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("6"))
	uiDim    = lipgloss.NewStyle().Faint(true)
)

type snapshotMsg struct {
	rows []snapshotRow
	err  error
}

type portList struct {
	load                 func() ([]listener, error)
	rows                 []snapshotRow
	width, height        int
	cursor, detailOffset int
	busy, detail         bool
	err                  error
}

func runTUI(input io.Reader, output io.Writer, load func() ([]listener, error)) error {
	model := portList{load: load, width: 80, height: 24, busy: true}
	_, err := tea.NewProgram(model, tea.WithInput(input), tea.WithOutput(output)).Run()
	return err
}

func (m portList) Init() tea.Cmd {
	return func() tea.Msg {
		rows, err := m.load()
		return snapshotMsg{snapshotRows(rows), err}
	}
}

func (m portList) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = max(1, msg.Width), max(1, msg.Height)
	case snapshotMsg:
		m.busy, m.err = false, msg.err
		if msg.err != nil {
			break // Keep the last successful snapshot and label it as stale.
		}
		selected := min(m.cursor, max(0, len(msg.rows)-1))
		if len(m.rows) > 0 {
			old := m.rows[m.cursor]
			for i, row := range msg.rows {
				if row.ID == old.ID {
					selected = i
					break
				}
			}
		}
		m.rows, m.cursor = msg.rows, selected
		m.detail, m.detailOffset = false, 0
	case tea.KeyPressMsg:
		key := msg.String()
		switch key {
		case "q", "ctrl+c":
			return m, tea.Quit
		case "esc":
			if !m.detail {
				return m, tea.Quit
			}
			m.detail = false
		case "r":
			if !m.busy {
				m.detail, m.busy = false, true
				return m, m.Init()
			}
		case "enter":
			if !m.detail && !m.busy && len(m.rows) > 0 {
				m.detail, m.detailOffset = true, 0
			}
		default:
			if m.detail {
				lines := m.detailLines()
				page := max(1, m.height-2)
				m.detailOffset = navigate(key, m.detailOffset, page, max(0, len(lines)-page))
			} else {
				m.cursor = navigate(key, m.cursor, m.pageSize(), max(0, len(m.rows)-1))
			}
		}
	}
	return m, nil
}

func navigate(key string, pos, page, last int) int {
	pos = min(pos, last)
	switch key {
	case "up", "k":
		pos--
	case "down", "j":
		pos++
	case "pgup":
		pos -= page
	case "pgdown":
		pos += page
	case "home":
		pos = 0
	case "end":
		pos = last
	}
	return max(0, min(pos, last))
}

func (m portList) pageSize() int {
	n := m.height - 3 // title, column headings, keys
	if m.err != nil {
		n--
	}
	return max(1, n)
}

func processLabel(row snapshotRow, width int) string {
	name := row.Name
	if name == "" {
		name = "未知"
	}
	pid := "未知"
	if row.PID >= 0 {
		pid = strconv.Itoa(row.PID)
	}
	if width > 0 {
		name = ansi.Truncate(name, max(1, width-3-ansi.StringWidth(pid)), "…")
	}
	return name + " / " + pid
}

func (m portList) detailLines() []string {
	row := m.rows[m.cursor]
	addr := net.JoinHostPort(row.Address, strconv.Itoa(row.Port))
	lines := []string{"监听地址   " + addr, "进程 / PID   " + processLabel(row, 0), ""}
	lines = append(lines, row.Evidence...)
	return strings.Split(ansi.Hardwrap(strings.Join(lines, "\n"), m.width, true), "\n")
}

func paddedCell(text string, width int) string {
	text = ansi.Truncate(text, width, "…")
	return text + strings.Repeat(" ", max(0, width-ansi.StringWidth(text)))
}

func (m portList) tableLine(port, address, process, hint string) string {
	// The address and process remain available in the detail view on small screens.
	line := paddedCell(port, 5) + "  "
	if m.width >= 70 {
		line += paddedCell(address, min(23, m.width/5)) + "  "
	}
	if m.width >= 48 {
		line += paddedCell(process, min(25, m.width/4)) + "  "
	}
	room := max(1, m.width-2-ansi.StringWidth(line))
	if ansi.StringWidth(hint) > room {
		if w := ansi.StringWidth(hint); w > room && room >= 5 {
			left := (room - 1) / 2
			hint = ansi.Cut(hint, 0, left) + "…" + ansi.Cut(hint, w-(room-1-left), w)
		}
	}
	return line + ansi.Truncate(hint, room, "…")
}

func (m portList) View() tea.View {
	title := "PortPeek   TCP 监听"
	keys := "↑↓ 选择   PgUp/PgDn 翻页   Enter 详情   r 刷新   q 退出"
	if m.width < 60 {
		keys = "↑↓ 选择  Enter 详情  r 刷新  q 退出"
	}
	var body []string
	switch {
	case m.detail:
		title = "PortPeek   监听详情"
		keys = "↑↓ 滚动   PgUp/PgDn 翻页   Esc 返回   q 退出"
		lines := m.detailLines()
		offset := min(m.detailOffset, max(0, len(lines)-max(1, m.height-2)))
		body = lines[offset:]
	case len(m.rows) > 0:
		title += fmt.Sprintf("   %d / %d", m.cursor+1, len(m.rows))
		if m.busy {
			title += "   正在刷新…"
		}
		if m.err != nil {
			body = append(body, "刷新失败，保留上次结果。"+display(m.err.Error()))
		}
		head := m.tableLine("端口", "监听地址", "进程 / PID", "项目 / 来源")
		body = append(body, uiDim.Render("  "+head))
		page := m.pageSize()
		first := m.cursor / page * page
		for i := first; i < min(len(m.rows), first+page); i++ {
			row := m.rows[i]
			hint := row.ProjectLabel
			switch row.ProjectKind {
			case "application":
				hint = "应用 · " + hint
			case "executable":
				hint = "程序 · " + hint
			case "workspace":
				hint = "仓库 · " + hint
			case "directory":
				hint = "工作目录 · " + hint
			}
			line := m.tableLine(strconv.Itoa(row.Port), row.Address, processLabel(row, min(25, m.width/4)), hint)
			if i == m.cursor {
				line = uiAccent.Render("› " + line)
			} else {
				line = "  " + line
			}
			body = append(body, line)
		}
	default:
		keys = "r 刷新   q 退出"
		status := "本次查询未发现可见的 TCP 监听记录。"
		if m.busy {
			status = "正在读取本机 TCP 监听…"
		} else if m.err != nil {
			status = "读取 TCP 监听列表失败。" + display(m.err.Error())
		}
		body = strings.Split(ansi.Hardwrap(status, m.width, true), "\n")
	}
	lines := []string{uiAccent.Render(ansi.Truncate(title, m.width, "…"))}
	for i := 0; i < m.height-2; i++ {
		line := ""
		if i < len(body) {
			line = ansi.Truncate(body[i], m.width, "")
		}
		lines = append(lines, line)
	}
	if m.height > 1 {
		lines = append(lines, uiDim.Render(ansi.Truncate(keys, m.width, "…")))
	}
	view := tea.NewView(strings.Join(lines, "\n"))
	view.AltScreen = true
	return view
}
