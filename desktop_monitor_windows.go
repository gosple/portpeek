//go:build windows && portpeek_gui

package main

import (
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

type monitorItem struct {
	processIcon               listenerIconSource
	ID, Label, State, Summary string
	StatusKind                string
	Path, Detail              string
	Endpoints, Evidence       string
	Port                      int
}

type monitorOwnerChange struct {
	previous, current string
	at                time.Time
	recent            bool
}

func directoryMonitorID(path string) string {
	return "dir/" + strings.ToLower(filepath.Clean(path))
}

func portMonitorID(port int) string { return "port/" + strconv.Itoa(port) }

func (v *desktopView) hasMonitors() bool {
	return len(v.ports) != 0 || len(v.watched) != 0
}

func listenersByPort(rows []snapshotRow) map[int][]snapshotRow {
	groups := make(map[int][]snapshotRow)
	for _, row := range rows {
		groups[row.Port] = append(groups[row.Port], row)
	}
	return groups
}

func listenerOwners(rows []snapshotRow) (pids []int, label string) {
	names := make(map[int]string)
	for _, row := range rows {
		if _, seen := names[row.PID]; !seen || row.Name != "" {
			names[row.PID] = row.Name
		}
	}
	pids = slices.Sorted(maps.Keys(names))
	labels := make([]string, 0, len(pids))
	byName := make(map[string][]int)
	for _, pid := range pids {
		name := names[pid]
		byName[name] = append(byName[name], pid)
	}
	for _, pid := range pids {
		name := names[pid]
		group := byName[name]
		if group[0] != pid {
			continue
		}
		if len(group) == 1 {
			labels = append(labels, viewOwner(snapshotRow{PID: pid, Name: name}))
			continue
		}
		var ids []string
		for _, p := range group {
			ids = append(ids, strconv.Itoa(p))
		}
		label := "PID " + strings.Join(ids, tr(", ", "、"))
		if name != "" {
			label = name + " · " + label
		}
		labels = append(labels, label)
	}
	return pids, strings.Join(labels, ", ")
}

func (v *desktopView) recordOwnerChanges(rows []snapshotRow) {
	if len(v.ports) == 0 {
		return
	}
	previous, next := listenersByPort(v.rows), listenersByPort(rows)
	for _, port := range v.ports {
		before, from := listenerOwners(previous[port])
		after, to := listenerOwners(next[port])
		switch {
		case len(before) == 0 || len(after) == 0 || before[0] < 0 || after[0] < 0:
			delete(v.ownerChanges, port)
		case !slices.Equal(before, after):
			if v.ownerChanges == nil {
				v.ownerChanges = make(map[int]monitorOwnerChange)
			}
			v.ownerChanges[port] = monitorOwnerChange{previous: from, current: to, at: v.lastRead, recent: true}
		default:
			if change, ok := v.ownerChanges[port]; ok && change.recent {
				change.recent = false
				v.ownerChanges[port] = change
			}
		}
	}
}

func (v *desktopView) monitorItems() []monitorItem {
	items := make([]monitorItem, 0, len(v.ports)+len(v.watched))
	for _, port := range v.ports {
		items = append(items, monitorItem{ID: portMonitorID(port), Label: "TCP " + strconv.Itoa(port), Port: port})
	}
	labels := make(map[string]struct{}, len(v.watched))
	for _, dir := range v.watched {
		labels[dir] = struct{}{}
	}
	short := distinctPathLabels(labels)
	for _, dir := range v.watched {
		items = append(items, monitorItem{ID: directoryMonitorID(dir), Label: short[dir], Path: dir})
	}
	portGroups := listenersByPort(v.rows)
	for i := range items {
		item := &items[i]
		var matches []snapshotRow
		if item.Port != 0 {
			matches = portGroups[item.Port]
			if len(matches) > 0 {
				item.Path = desktopProjectPath(matches[0])
			}
		} else {
			for _, row := range v.rows {
				if watchedDirectory(row, []string{item.Path}) {
					matches = append(matches, row)
				}
			}
		}
		_, item.Summary = listenerOwners(matches)
		g := desktopListenerGroup{}
		for i, row := range matches {
			item.processIcon.include(row, i == 0)
			if item.Port != 0 && !strings.EqualFold(item.Path, desktopProjectPath(row)) {
				item.Path = "" // No single full path identifies all listeners.
			}
			g.Members = append(g.Members, i)
		}
		g.Path = item.Path
		item.Endpoints, item.Evidence = g.details(matches)
		if item.Port == 0 && len(matches) > 0 {
			var ports []string
			for _, port := range slices.Sorted(maps.Keys(listenersByPort(matches))) {
				ports = append(ports, strconv.Itoa(port))
			}
			item.Summary = "TCP " + strings.Join(ports, ", ") + "   ·   " + item.Summary
		}
		switch {
		case v.err != nil || v.lastRead.IsZero():
			item.StatusKind = "unknown"
			item.State = tr("Unknown", "状态未知")
			if len(matches) > 0 {
				item.Summary = tr("Last seen: ", "上次可见：") + item.Summary
			}
		case len(matches) > 0:
			item.StatusKind = "listening"
			item.State = tr("Listening", "监听中")
			if change, ok := v.ownerChanges[item.Port]; ok {
				if change.recent {
					item.StatusKind = "changed"
					item.Summary = tr("Owner changed · ", "占用者变化 · ") + item.Summary
				}
				notice := fmt.Sprintf(tr("Last owner change at %s: %s → %s", "最近占用者变化 %s：%s → %s"), change.at.Format("15:04:05"), change.previous, change.current)
				item.Endpoints = notice + "\r\n" + item.Endpoints
			}
		case item.Port > 0:
			item.StatusKind = "idle"
			item.State = tr("No listener", "未监听")
			item.Summary = tr("No visible TCP listener", "本机未发现可见的 TCP 监听")
		default:
			item.StatusKind = "unmatched"
			item.State = tr("No match", "未发现匹配")
			item.Summary = tr("No listener attributed to this folder", "本机未发现能归到此目录的监听")
		}
		item.Detail = strings.TrimSpace(item.Endpoints + "\r\n\r\n" + item.Evidence)
	}
	return items
}
