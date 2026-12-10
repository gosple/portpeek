//go:build windows && portpeek_gui

package main

import "testing"

func TestDesktopListenerIconsAcrossGroupsAndWatches(t *testing.T) {
	const project = `C:\demo\project`
	node := snapshotRow{PID: 1, Name: "node.exe", RuntimeIcon: "node", Port: 3000, ProjectKind: "project", ProjectPath: project}
	second := node
	second.PID = 2
	third := node
	third.RuntimeIcon, third.Name = "java", "java.exe"
	view := desktopView{ports: []int{3000}, watched: []string{project}}
	for _, tc := range []struct {
		name string
		rows []snapshotRow
		want listenerIconSource
	}{
		{"shared runtime", []snapshotRow{node, second}, listenerIconSource{runtime: "node"}},
		{"mixed owners", []snapshotRow{node, third, second}, listenerIconSource{}},
		{"empty watch", nil, listenerIconSource{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			view.rows = tc.rows
			groups := groupListeners(tc.rows, nil, nil, "")
			if len(tc.rows) > 0 && (len(groups) != 1 || groups[0].processIcon != tc.want) {
				t.Fatalf("group icon for %q: %+v", tc.name, groups)
			}
			for _, item := range view.monitorItems() {
				if item.processIcon != tc.want {
					t.Fatalf("%s icon = %+v, want %+v", item.Label, item.processIcon, tc.want)
				}
			}
		})
	}
}

func TestDesktopNativeIconUsesOnlyExecutablePaths(t *testing.T) {
	const program = `C:\Acme\Editor.exe`
	const helper = `C:\Acme\resources\bin\worker.exe`
	for _, tc := range []struct {
		row  snapshotRow
		want string
	}{
		{snapshotRow{ProjectKind: "executable", ProjectPath: helper, ApplicationPath: program, RuntimeIcon: "node"}, program},
		{snapshotRow{ProjectKind: "application", ProjectPath: program}, program},
		{snapshotRow{ProjectKind: "project", ProjectPath: `C:\work`, ExecutablePath: helper}, helper},
		{snapshotRow{ProjectKind: "project", ProjectPath: `C:\work\name.exe`}, ""},
		{snapshotRow{ProjectKind: "unknown", Name: "Editor.exe"}, ""},
	} {
		if got := listenerIconForRow(tc.row); got != (listenerIconSource{executable: tc.want}) {
			t.Errorf("%+v: icon = %+v, want executable %q", tc.row, got, tc.want)
		}
	}
}
