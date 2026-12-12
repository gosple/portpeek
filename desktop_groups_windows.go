//go:build windows && portpeek_gui

package main

import (
	"cmp"
	"fmt"
	"net"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

type listenerCategory int

const (
	listenerAll listenerCategory = iota
	listenerDirectories
	listenerApplications
	listenerProcesses
	listenerCategoryCount
)

func (c listenerCategory) label() string {
	switch c {
	case listenerDirectories:
		return tr("Directories", "目录")
	case listenerApplications:
		return tr("Applications", "应用")
	case listenerProcesses:
		return tr("Other processes", "其他进程")
	default:
		return tr("All", "全部")
	}
}

func groupCategory(r snapshotRow) listenerCategory {
	if rowWatchTarget(r) != "" {
		return listenerDirectories
	}
	path := listenerGroupPath(r)
	if (r.ProjectKind == "application" || r.ProjectKind == "executable") && filepath.IsAbs(path) &&
		!sharedWindowsHost(path) && (r.ApplicationPath != "" || !sharedWindowsHost(r.Name)) {
		return listenerApplications
	}
	return listenerProcesses
}

type desktopListenerGroup struct {
	Category                                  listenerCategory
	processIcon                               listenerIconSource
	ID, Title, Summary, PortLabel, Icon, Path string
	Members, Ports                            []int
	Followed                                  bool
	matches                                   []int
	priority, rank                            int
}

func listenerGroupPath(r snapshotRow) string {
	if dir := rowWatchTarget(r); dir != "" {
		return dir
	}
	// Windows supplies ApplicationPath only for a verified bundled helper.
	// ProjectPath always retains the executable that actually owns the socket.
	if r.ProjectKind == "executable" && filepath.IsAbs(r.ApplicationPath) {
		return r.ApplicationPath
	}
	return desktopProjectPath(r)
}

func listenerPathKey(path string) string {
	// Preserve component case: Windows also supports case-sensitive folders.
	path = filepath.Clean(path)
	volume := filepath.VolumeName(path)
	return strings.ToLower(volume) + path[len(volume):]
}

func listenerGroupID(r snapshotRow) string {
	dir := rowWatchTarget(r)
	path := listenerGroupPath(r)
	if filepath.IsAbs(path) {
		path = listenerPathKey(path)
		if dir != "" {
			// A directory can contain independent services. Their endpoints
			// and process identities remain separate in the group's details.
			return "directory/" + path
		} else if r.ProjectKind == "executable" || r.ProjectKind == "application" {
			if groupCategory(r) == listenerProcesses {
				if r.PID > 0 {
					return fmt.Sprintf("host/%d/%s", r.PID, path)
				}
				return "listener/" + r.ID
			}
			return "software/" + path
		}
	}
	if r.PID > 0 && dir == "" {
		return fmt.Sprintf("process/%d", r.PID)
	}
	return "listener/" + r.ID
}

func listenerGroupTitle(r snapshotRow) string {
	if path := listenerGroupPath(r); filepath.IsAbs(path) && (r.ProjectKind == "executable" || r.ProjectKind == "application") {
		return filepath.Base(path)
	}
	if path := desktopProjectPath(r); filepath.IsAbs(path) && rowWatchTarget(r) != "" {
		if r.ProjectLabel != "" && !filepath.IsAbs(r.ProjectLabel) {
			return r.ProjectLabel
		}
		return filepath.Base(path)
	}
	if r.Name != "" {
		return r.Name
	}
	if r.PID > 0 {
		return "PID " + strconv.Itoa(r.PID)
	}
	return tr("Unidentified listener", "未识别的监听")
}

func listenerEndpoint(r snapshotRow) string {
	return net.JoinHostPort(r.Address, strconv.Itoa(r.Port))
}

func listenerSearchRank(r snapshotRow, term string) int {
	port := strconv.Itoa(r.Port)
	switch {
	case port == term:
		return 0
	case strings.Contains(port, term):
		return 1
	case groupCategory(r) == listenerDirectories && strings.Contains(strings.ToLower(listenerGroupTitle(r)), term):
		return 2
	}
	for _, field := range []string{listenerGroupTitle(r), viewOwner(r), "PID " + strconv.Itoa(r.PID), "TCP " + strconv.Itoa(r.Port), listenerEndpoint(r), desktopProjectPath(r), r.ApplicationPath, r.ProjectLabel} {
		if strings.Contains(strings.ToLower(field), term) {
			return 3
		}
	}
	return -1
}

func groupListeners(rows []snapshotRow, watched []string, ports []int, term string) []desktopListenerGroup {
	term = strings.ToLower(strings.TrimSpace(term))
	byID := make(map[string]int)
	ranks := make([]int, len(rows))
	var groups []desktopListenerGroup
	for i, r := range rows {
		id := listenerGroupID(r)
		if id == "listener/" {
			id = "anonymous/" + strconv.Itoa(i)
		}
		index, exists := byID[id]
		if !exists {
			index = len(groups)
			byID[id] = index
			g := desktopListenerGroup{ID: id, Category: groupCategory(r), Title: listenerGroupTitle(r), Path: listenerGroupPath(r), Icon: "window", priority: 1 + trayPriority(r)}
			switch g.Category {
			case listenerDirectories:
				g.Icon = "folder"
			case listenerProcesses:
				g.Icon = "watch"
			}
			groups = append(groups, g)
		}
		g := &groups[index]
		g.Members = append(g.Members, i)
		g.processIcon.include(r, len(g.Members) == 1)
		if term != "" {
			ranks[i] = listenerSearchRank(r, term)
			if ranks[i] >= 0 {
				g.matches = append(g.matches, i)
			}
		}
		if !strings.EqualFold(g.Path, listenerGroupPath(r)) {
			g.Path = ""
		}
		g.Ports = append(g.Ports, r.Port)
		if watchedDirectory(r, watched) || slices.Contains(ports, r.Port) {
			g.Followed = true
			g.priority = 0
		}
	}
	groups = slices.DeleteFunc(groups, func(g desktopListenerGroup) bool { return term != "" && len(g.matches) == 0 })
	for i := range groups {
		g := &groups[i]
		slices.Sort(g.Ports)
		g.Ports = slices.Compact(g.Ports)
		lead := rows[g.Members[0]]
		if len(g.matches) != 0 {
			slices.SortStableFunc(g.matches, func(a, b int) int { return cmp.Compare(ranks[a], ranks[b]) })
			g.rank = ranks[g.matches[0]]
			lead = rows[g.matches[0]]
		}
		displayPorts := g.Ports
		if len(g.matches) != 0 && len(g.Ports) > 1 {
			displayPorts = []int{lead.Port}
			for _, port := range g.Ports {
				if port != lead.Port {
					displayPorts = append(displayPorts, port)
				}
			}
		}
		var labels []string
		for _, port := range displayPorts[:min(len(displayPorts), 3)] {
			labels = append(labels, strconv.Itoa(port))
		}
		g.PortLabel = "TCP " + strings.Join(labels, ", ")
		if extra := len(displayPorts) - len(labels); extra > 0 {
			g.PortLabel += " +" + strconv.Itoa(extra)
		}
		if g.Icon == "folder" && g.Path != "" && len(g.matches) == 0 {
			g.Summary = g.Path
		} else {
			owners := make(map[int]bool)
			for _, i := range g.Members {
				if pid := rows[i].PID; pid > 0 {
					owners[pid] = true
				}
			}
			if len(g.matches) == 0 && len(owners) > 1 {
				g.Summary = fmt.Sprintf(tr("%d processes   ·   %d listeners", "%d 个进程   ·   %d 条监听"), len(owners), len(g.Members))
				continue
			}
			var identity []string
			if lead.Name != "" && !strings.EqualFold(lead.Name, g.Title) {
				identity = append(identity, lead.Name)
			}
			if lead.PID > 0 && g.Title != "PID "+strconv.Itoa(lead.PID) {
				identity = append(identity, "PID "+strconv.Itoa(lead.PID))
			}
			g.Summary = strings.Join(append(identity, listenerEndpoint(lead)), "   ·   ")
		}
		if len(g.Members) > 1 {
			g.Summary += fmt.Sprintf(tr("   ·   %d listeners", "   ·   %d 条监听"), len(g.Members))
		}
	}
	slices.SortStableFunc(groups, func(a, b desktopListenerGroup) int {
		return cmp.Or(cmp.Compare(a.Category, b.Category), cmp.Compare(a.priority, b.priority))
	})
	// Directory rows occupy the first section after the category sort.
	count := 0
	for count < len(groups) && groups[count].Category == listenerDirectories {
		count++
	}
	orderDirectoryFamilies(groups[:count])
	if term != "" {
		slices.SortStableFunc(groups, func(a, b desktopListenerGroup) int { return cmp.Compare(a.rank, b.rank) })
	}
	return groups
}

// Keep each visible directory above its descendants. A family keeps the
// position of its highest-ranked member, including a followed descendant.
func orderDirectoryFamilies(groups []desktopListenerGroup) {
	if len(groups) < 2 {
		return
	}
	byPath := make(map[string]int, len(groups))
	for i, group := range groups {
		byPath[listenerPathKey(group.Path)] = i
	}
	const root = -1
	children := make(map[int][]int)
	linked := make([]bool, len(groups))
	for i := range groups {
		// Register each branch on its first appearance in the existing order.
		for !linked[i] {
			linked[i] = true
			parent := root
			path := listenerPathKey(groups[i].Path)
			for dir := filepath.Dir(path); dir != path; dir = filepath.Dir(path) {
				if at, ok := byPath[dir]; ok {
					parent = at
					break
				}
				path = dir
			}
			children[parent] = append(children[parent], i)
			if parent == root {
				break
			}
			i = parent
		}
	}
	if len(children[root]) == len(groups) {
		return
	}
	ordered := make([]desktopListenerGroup, 0, len(groups))
	var appendChildren func(int)
	appendChildren = func(parent int) {
		for _, i := range children[parent] {
			ordered = append(ordered, groups[i])
			appendChildren(i)
		}
	}
	appendChildren(root)
	copy(groups, ordered)
}

func (g desktopListenerGroup) contains(rows []snapshotRow, id string) bool {
	if g.ID == id {
		return true
	}
	for _, i := range g.Members {
		if rows[i].ID == id {
			return true
		}
	}
	return false
}

func (g desktopListenerGroup) orderedMembers() []int {
	members := g.Members
	if len(g.matches) > 0 {
		members = slices.Clone(g.matches)
		matchSet := make(map[int]bool, len(g.matches))
		for _, index := range g.matches {
			matchSet[index] = true
		}
		for _, index := range g.Members {
			if !matchSet[index] {
				members = append(members, index)
			}
		}
	}
	return members
}

func (g desktopListenerGroup) details(rows []snapshotRow) (string, string) {
	members := g.orderedMembers()
	var endpoints, evidence []string
	seen := make(map[string]bool)
	for _, i := range members {
		row := rows[i]
		endpoint := listenerEndpoint(row)
		if row.Name != "" {
			endpoint += "   ·   " + row.Name
		}
		if row.PID > 0 {
			endpoint += fmt.Sprintf("   ·   PID %d", row.PID)
		}
		endpoints = append(endpoints, endpoint)
		lines := row.Evidence
		executable := row.ProjectKind == "executable" && filepath.IsAbs(row.ProjectPath)
		programFile := tr("Executable file  ", "程序文件  ") + display(row.ProjectPath)
		if executable && row.ProjectPath != g.Path {
			// The copyable group path names the application. Keep the actual
			// executable of every helper available in the selected detail.
			lines = append([]string{programFile}, lines...)
		}
		for _, line := range lines {
			if (row.ProjectKind == "unknown" && line == unverifiedDirectoryEvidence()) ||
				(executable && (line == executablePathEvidence() || (line == programFile && row.ProjectPath == g.Path))) {
				continue
			}
			if line != "" && !seen[line] {
				seen[line] = true
				evidence = append(evidence, line)
			}
		}
	}
	return strings.Join(endpoints, "\r\n"), strings.Join(evidence, "\r\n")
}
