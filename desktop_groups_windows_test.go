//go:build windows && portpeek_gui

package main

import (
	"fmt"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/lxn/win"
)

func TestWindowsListenerGroupsUseVerifiedSourceOrProcess(t *testing.T) {
	rows := []snapshotRow{
		{ID: "a", PID: 11, Port: 3000, ProjectKind: "project", ProjectPath: `C:\work\app`},
		{ID: "b", PID: 12, Port: 3001, ProjectKind: "project", ProjectPath: `C:\work\app`},
		{ID: "c", PID: 11, Port: 3002, ProjectKind: "workspace", ProjectPath: `C:\work`},
		{ID: "d", PID: 12, Port: 3003, ProjectKind: "workspace", ProjectPath: `C:\work`},
		{ID: "e", PID: 21, Port: 4000, ProjectKind: "executable", ProjectPath: `C:\One\same.exe`},
		{ID: "f", PID: 22, Port: 4001, ProjectKind: "executable", ProjectPath: `c:\One\same.exe`},
		{ID: "g", PID: 23, Port: 4002, ProjectKind: "executable", ProjectPath: `C:\Two\same.exe`},
		{ID: "h", PID: 31, Port: 5000, Name: "server.exe"},
		{ID: "i", PID: 31, Port: 5001, Name: "server.exe"},
		{ID: "j", PID: 32, Port: 5002, Name: "server.exe"},
		{ID: "k", PID: -1, Port: 6000}, {ID: "l", PID: -1, Port: 6001},
	}
	groups := groupListeners(rows, nil, []int{5001}, "")
	processes := slices.IndexFunc(groups, func(g desktopListenerGroup) bool { return g.Category == listenerProcesses })
	if len(groups) != 8 || processes < 0 || !groups[processes].Followed || groups[processes].Title != "server.exe" || !slices.Equal(groups[processes].Members, []int{7, 8}) {
		t.Fatalf("unexpected group membership or priority: %+v", groups)
	}
	for _, pair := range [][2]int{{0, 1}, {2, 3}, {4, 5}, {7, 8}} {
		if listenerGroupID(rows[pair[0]]) != listenerGroupID(rows[pair[1]]) {
			t.Errorf("%v should share a directory, application or process group", pair)
		}
	}
	for _, pair := range [][2]int{{0, 2}, {4, 6}, {7, 9}, {10, 11}} {
		if listenerGroupID(rows[pair[0]]) == listenerGroupID(rows[pair[1]]) {
			t.Errorf("%v lacks a common project, executable, or process", pair)
		}
	}
}

func TestDirectoryGroupsUseFullPathAcrossEvidenceKinds(t *testing.T) {
	const root = `D:\projects\demo`
	rows := []snapshotRow{
		{ID: "frontend", PID: 10, Name: "node.exe", Port: 8899, Address: "127.0.0.1", ProjectKind: "workspace", ProjectPath: root, RuntimeIcon: "node"},
		{ID: "backend", PID: 11, Name: "java.exe", Port: 19989, Address: "127.0.0.1", ProjectKind: "script", ProjectPath: `d:/projects/demo/`, RuntimeIcon: "java"},
		{ID: "project", PID: 12, Port: 3000, ProjectKind: "project", ProjectPath: root},
		{ID: "cwd", PID: -1, Port: 3001, ProjectKind: "directory", ProjectPath: root},
		{ID: "nested", PID: 10, Port: 3002, ProjectKind: "project", ProjectPath: root + `\ui`},
		{ID: "namesake", PID: 10, Port: 3003, ProjectKind: "workspace", ProjectPath: `D:\other\demo`},
	}
	groups := groupListeners(rows, nil, nil, "")
	if len(groups) != 3 {
		t.Fatalf("expected three distinct directories, got %d", len(groups))
	}
	at := slices.IndexFunc(groups, func(g desktopListenerGroup) bool { return g.contains(rows, "frontend") })
	if at < 0 {
		t.Fatal("missing frontend")
	}
	g := groups[at]
	if g.Category != listenerDirectories || g.Path != root || !slices.Equal(g.Members, []int{0, 1, 2, 3}) ||
		!slices.Equal(g.Ports, []int{3000, 3001, 8899, 19989}) || g.processIcon != (listenerIconSource{}) {
		t.Fatalf("incorrect directory group: %+v", g)
	}
}

func TestWindowsFlatDirectoryOrder(t *testing.T) {
	const project = `D:\code\demo`
	dir := func(id, path string, port int) snapshotRow {
		return snapshotRow{ID: id, Port: port, ProjectPath: path, ProjectKind: "project"}
	}
	rows := []snapshotRow{
		dir("unrelated", `C:\other\demo`, 3000),
		dir("ui", project+`\ui`, 3001),
		dir("prefix", project+`-ui`, 3002),
		dir("tools", `d:\code\demo\missing\build\tools`, 3003),
		dir("case", `D:\code\DEMO\ui`, 3004),
		dir("build", project+`\missing\build`, 3005),
		dir("root", project, 3006),
		{ID: "app", Port: 3007, ProjectPath: `D:\code\demo\app.exe`, ProjectKind: "application"},
		{ID: "process", Port: 3008, PID: 90, Name: "other"},
	}
	check := func(watch []int, search string, want ...string) {
		t.Helper()
		groups := groupListeners(rows, nil, watch, search)
		var got []string
		for _, group := range groups {
			if len(group.Members) != 1 {
				t.Fatalf("ordering changed group %s membership: %v", group.ID, group.Members)
			}
			row := rows[group.Members[0]]
			if group.Followed != slices.Contains(watch, row.Port) {
				t.Fatalf("ordering changed follow state for %s", group.ID)
			}
			got = append(got, row.ID)
		}
		if !slices.Equal(got, want) {
			t.Fatalf("watch %v search %q: got %v, want %v", watch, search, got, want)
		}
	}
	check(nil, "", "unrelated", "root", "ui", "build", "tools", "prefix", "case", "app", "process")
	check([]int{3003}, "", "root", "build", "tools", "ui", "unrelated", "prefix", "case", "app", "process")
	check(nil, "3003", "tools") // Never add a parent that did not match.
}

func TestDesktopCategoryFiltersKeepSearchAndRevealSelections(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	parent := win.CreateWindowEx(0, viewUTF16("STATIC"), nil, win.WS_OVERLAPPEDWINDOW, 0, 0, 800, 600, 0, 0, win.GetModuleHandle(nil), nil)
	if parent == 0 {
		t.Fatal("could not create test window")
	}
	defer win.DestroyWindow(parent)
	v, err := newDesktopView(parent, `Software\PortPeek.Test.CategoryFilters`)
	if err != nil {
		t.Fatal(err)
	}
	defer v.destroy()
	rows := []snapshotRow{
		{ID: "runtime", Name: "java.exe", PID: 9, Port: 9002, ProjectKind: "executable", ProjectPath: `C:\JDK\bin\java.exe`},
		{ID: "app", Name: "editor.exe", PID: 5, Port: 9001, ProjectKind: "executable", ProjectPath: `C:\Apps\editor.exe`},
		{ID: "project", Name: "java.exe", PID: 4, Port: 9000, ProjectKind: "project", ProjectPath: `C:\work\backend`},
	}
	v.switchPage(true, "")
	v.setSnapshot(rows, nil, false)
	if len(v.groups) != 3 || v.groups[0].Category != listenerDirectories || v.groups[1].Category != listenerApplications || v.groups[2].Category != listenerProcesses {
		t.Fatalf("unexpected category order: %+v", v.groups)
	}
	viewSetText(v.search, "java")
	filter := func(c listenerCategory) {
		v.command(uintptr(viewCategoryID+int(c)), uintptr(v.categoryTabs[c]))
	}
	filter(listenerProcesses)
	if len(v.visible) != 1 || !v.groups[0].contains(rows, "runtime") || viewGetText(v.search) != "java" {
		t.Fatal("process filter lost the search or included a project")
	}
	filter(listenerApplications)
	if len(v.visible) != 0 || v.selected != "" {
		t.Fatal("empty filter retained an unrelated listener")
	}
	v.selectID("project")
	if v.category != listenerAll || viewGetText(v.search) != "" || v.selected != listenerGroupID(rows[2]) {
		t.Fatal("external selection did not reveal the hidden project")
	}
}

func TestWindowsListenerGroupSearchPreservesAllBindings(t *testing.T) {
	rows := []snapshotRow{
		{ID: "a", Name: "service.exe", PID: 42, Port: 1000, Address: "::", Evidence: []string{"verified"}},
		{ID: "b", Name: "service.exe", PID: 42, Port: 1000, Address: "127.0.0.1", Evidence: []string{"verified"}},
		{ID: "c", Name: "service.exe", PID: 42, Port: 2000, Address: "127.0.0.1"},
		{ID: "d", Name: "service.exe", PID: 42, Port: 3000, Address: "127.0.0.1"},
		{ID: "e", Name: "service.exe", PID: 42, Port: 4444, Address: "::1", Evidence: []string{"other evidence"}},
		{ID: "f", Name: "service.exe", PID: 84, Port: 4445, Address: "::1"},
	}
	groups := groupListeners(rows, nil, nil, "4444")
	if len(groups) != 1 {
		t.Fatalf("got %d matching groups", len(groups))
	}
	g := groups[0]
	if !slices.Equal(g.Ports, []int{1000, 2000, 3000, 4444}) || !strings.HasPrefix(g.PortLabel, "TCP 4444") || g.Path != "" {
		t.Fatalf("matching port not made visible: %+v", g)
	}
	summary, evidence := g.details(rows)
	if !strings.HasPrefix(summary, "[::1]:4444") || strings.Count(summary, "42") != 5 ||
		!strings.Contains(summary, "[::]:1000") || !strings.Contains(summary, "127.0.0.1:1000") ||
		strings.Count(evidence, "verified") != 1 || !strings.Contains(evidence, "other evidence") {
		t.Fatalf("group lost a binding, PID, or its evidence: %q %q", summary, evidence)
	}
}

func TestWindowsWatchSummaryListsSameProcessNameOnce(t *testing.T) {
	rows := []snapshotRow{{PID: 10, Name: "node.exe"}, {PID: 15, Name: "node.exe"}, {PID: 10, Name: "node.exe"}}
	pids, summary := listenerOwners(rows)
	if !slices.Equal(pids, []int{10, 15}) || strings.Count(summary, "node.exe") != 1 ||
		!strings.Contains(summary, "10") || !strings.Contains(summary, "15") {
		t.Fatalf("owner summary lost or repeated an owner: %q %v", summary, pids)
	}
}

func TestSharedRuntimePathDoesNotIdentifyAnApplication(t *testing.T) {
	for _, name := range []string{"node.exe", "Python3.12.exe", "pythonw.exe", "svchost.exe", "dotnet.exe"} {
		r := snapshotRow{ID: "a", Name: name, PID: 12, Port: 3000, ProjectKind: "executable", ProjectPath: `C:\Program Files\` + name}
		other := r
		other.ID, other.PID = "b", 15
		groups := groupListeners([]snapshotRow{r, other}, nil, nil, "")
		if len(groups) != 2 || !strings.Contains(groups[0].Summary, "PID 12") || !strings.Contains(groups[1].Summary, "PID 15") {
			t.Fatalf("%s instances should remain independently identifiable: %#v", name, groups)
		}
	}
}

func TestGroupPortMenuTargetsEachDistinctPort(t *testing.T) {
	menu := win.CreatePopupMenu()
	if menu == 0 {
		t.Fatal("could not create test menu")
	}
	defer win.DestroyMenu(menu)
	addGroupPortMenu(menu, []int{135, 445}, []int{445})
	sub := win.GetSubMenu(menu, 0)
	if sub == 0 || win.GetMenuItemCount(sub) != 2 || win.GetMenuItemID(sub, 1) != firstGroupPort+1 ||
		desktopTestMenuText(sub, 0) != tr("Follow port 135", "关注端口 135") ||
		desktopTestMenuText(sub, 1) != tr("Unfollow port 445", "取消关注端口 445") {
		t.Fatal("group menu did not expose independent follow actions for both ports")
	}
}

func TestVerifiedBundledHelperSharesApplicationGroup(t *testing.T) {
	const app = `C:\Acme\Acme.exe`
	const helper = `C:\Acme\resources\bin\language_server.exe`
	rows := []snapshotRow{
		{ID: "helper", Name: "language_server.exe", PID: 5, Port: 55517, Address: "::1", ProjectKind: "executable", ProjectPath: helper, ApplicationPath: app},
		{ID: "app1", Name: "Acme.exe", PID: 2, Port: 7354, Address: "127.0.0.1", ProjectKind: "executable", ProjectPath: app},
		{ID: "app2", Name: "Acme.exe", PID: 4, Port: 7364, Address: "::1", ProjectKind: "executable", ProjectPath: app},
		{ID: "unverified", Name: "other.exe", PID: 8, Port: 8080, Address: "::", ProjectKind: "executable", ProjectPath: `C:\Acme\resources\bin\other.exe`},
	}
	groups := groupListeners(rows, nil, nil, "")
	if len(groups) != 2 || groups[0].Title != "Acme.exe" || groups[0].Path != app || len(groups[0].Members) != 3 || strings.Contains(groups[0].Summary, app) {
		t.Fatalf("group did not retain only verified software membership: %+v", groups)
	}
	results := groupListeners(rows, nil, nil, "language_server.exe")
	if len(results) != 1 || !strings.Contains(results[0].Summary, "language_server.exe") || !strings.Contains(results[0].Summary, "PID 5") {
		t.Fatalf("helper match did not identify its owning software and process: %+v", results)
	}
	endpoints, evidence := results[0].details(rows)
	if !strings.HasPrefix(endpoints, "[::1]:55517") || !strings.Contains(endpoints, "127.0.0.1:7354") || !strings.Contains(evidence, helper) {
		t.Fatalf("raw helper or application bindings lost: %q %q", endpoints, evidence)
	}
}

func TestDesktopSoftwareDetailsKeepOnlyAdditionalEvidence(t *testing.T) {
	rows := snapshotRows([]listener{{name: "example.exe", pid: 10, port: 3000, address: "::", exePath: `C:\apps\example.exe`}})
	plain := groupListeners(rows, nil, nil, "")[0]
	if endpoints, evidence := plain.details(rows); !strings.Contains(endpoints, "PID 10") || evidence != "" || plain.Path != rows[0].ProjectPath {
		t.Fatalf("a known executable needs just its path and binding: %q %q %q", endpoints, evidence, plain.Path)
	}
	rows[0].Evidence = append(rows[0].Evidence, "Permission to read other process details denied")
	_, evidence := plain.details(rows)
	if evidence != "Permission to read other process details denied" {
		t.Fatalf("an additional clue was lost: %q", evidence)
	}
}

func TestListenerRefreshPreservesOffscreenSelectionAndScroll(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	parent := win.CreateWindowEx(0, viewUTF16("STATIC"), nil, win.WS_OVERLAPPEDWINDOW, 0, 0, 860, 640, 0, 0, win.GetModuleHandle(nil), nil)
	if parent == 0 {
		t.Fatal("could not create test window")
	}
	defer win.DestroyWindow(parent)
	v, err := newDesktopView(parent, `Software\PortPeek.Test.GroupScrolling`)
	if err != nil {
		t.Fatal(err)
	}
	defer v.destroy()
	rows := make([]snapshotRow, 80)
	for i := range rows {
		rows[i] = snapshotRow{ID: fmt.Sprint(i), PID: 1000 + i, Port: 2000 + i, Name: "service.exe", Address: "::"}
	}
	v.switchPage(true, "")
	v.setSnapshot(rows, nil, false)
	// Scroll away from the selected first group without selecting another.
	win.SendMessage(v.list, win.LVM_ENSUREVISIBLE, 65, 0)
	topGroup := func() string {
		i := int(win.SendMessage(v.list, win.LVM_GETTOPINDEX, 0, 0))
		if i < 0 || i >= len(v.visible) {
			t.Fatalf("invalid top row %d", i)
		}
		return v.groups[v.visible[i]].ID
	}
	top, selected := topGroup(), v.selected
	if top == selected {
		t.Fatal("test did not scroll beyond the selection")
	}
	check := func() {
		t.Helper()
		if topGroup() != top || v.selected != selected {
			t.Fatalf("view moved from top %s, selected %s to %s, %s", top, selected, topGroup(), v.selected)
		}
	}
	v.setSnapshot(rows, nil, true)
	check()
	v.setSnapshot(slices.Clone(rows), nil, false)
	check()
	newGroup := snapshotRow{ID: "new", PID: 500, Port: 80, Name: "another.exe", Address: "::"}
	v.setSnapshot(append([]snapshotRow{newGroup}, rows...), nil, false)
	check()
}

func TestRankedSearchAcrossGroupsAndWithinDirectory(t *testing.T) {
	rows := []snapshotRow{
		{ID: "partial", Port: 8080, PID: 11, ProjectKind: "project", ProjectPath: `C:\work\app`},
		{ID: "exact", Port: 80, PID: 12, ProjectKind: "project", ProjectPath: `C:\work\app`, Address: "::"},
		{ID: "parent", Port: 18080, PID: 13, ProjectKind: "project", ProjectPath: `C:\work`},
		{ID: "label", Port: 5001, PID: 14, ProjectKind: "project", ProjectPath: `C:\work\web80`},
		{ID: "pid", Port: 5002, PID: 808, ProjectKind: "project", ProjectPath: `C:\work\api`},
		{ID: "system", Port: 80, PID: 16, Name: "svc"},
	}
	groups := groupListeners(rows, nil, []int{8080}, " 80 ")
	var got []string
	for _, g := range groups {
		got = append(got, rows[g.orderedMembers()[0]].ID)
	}
	if !slices.Equal(got, []string{"exact", "system", "parent", "label", "pid"}) {
		t.Fatalf("unexpected ranking: %v", got)
	}
	text, _ := groups[0].details(rows)
	if !strings.HasPrefix(text, "[::]:80") || groups[0].PortLabel != "TCP 80, 8080" {
		t.Fatalf("exact port not promoted: %q, %q", text, groups[0].PortLabel)
	}
}

func TestLocalHTTPAction(t *testing.T) {
	for host, want := range map[string]string{"::": "http://[::1]:3000/", "::1": "http://[::1]:3000/", "0.0.0.0": "http://127.0.0.1:3000/", "127.0.0.2": "http://127.0.0.2:3000/", "192.168.0.1": "", "": "", "example.com": ""} {
		if got := localHTTPURL(snapshotRow{Address: host, Port: 3000}); got != want {
			t.Errorf("%q: got %q want %q", host, got, want)
		}
	}
}
