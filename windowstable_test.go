package main

import (
	"context"
	"encoding/binary"
	"testing"
)

func TestNativeWindowsTCPTable(t *testing.T) {
	v4 := make([]byte, 4+2*24)
	binary.LittleEndian.PutUint32(v4, 2)
	copy(v4[4:], []byte{2, 0, 0, 0, 127, 0, 0, 1, 0x1f, 0x90, 0xff, 0xff})
	binary.LittleEndian.PutUint32(v4[24:], 123456)
	copy(v4[28:], []byte{2, 0, 0, 0, 0, 0, 0, 0, 0, 80})
	binary.LittleEndian.PutUint32(v4[48:], 42)
	v6 := make([]byte, 4+56)
	v6[0], v6[4], v6[5], v6[19] = 1, 0xfe, 0x80, 1
	binary.BigEndian.PutUint32(v6[20:], 12)
	binary.BigEndian.PutUint16(v6[24:], 65535)
	binary.LittleEndian.PutUint32(v6[52:], 2)
	binary.LittleEndian.PutUint32(v6[56:], 54321)
	for _, tc := range []struct {
		ipv6                     bool
		data                     []byte
		filter, count, port, pid int
		addr                     string
	}{
		{false, v4, 0, 2, 8080, 123456, "127.0.0.1"},
		{false, v4, 80, 1, 80, 42, "0.0.0.0"},
		{false, v4, 9, 0, 0, 0, ""},
		{true, v6, 65535, 1, 65535, 54321, "fe80::1%12"},
		{true, make([]byte, 4), 0, 0, 0, 0, ""},
	} {
		rows, err := decodeTCPTable(tc.data, tc.ipv6, tc.filter, 91)
		if err != nil || len(rows) != tc.count || len(rows) > 0 && rows[0] != (windowsSocket{Address: tc.addr, Port: tc.port, PID: tc.pid, ReadStarted: 91}) {
			t.Fatalf("decode %v: %+v %v", tc, rows, err)
		}
	}
	for _, bad := range [][]byte{nil, v4[:3], v4[:51], {255, 255, 255, 255}, append([]byte{1, 0, 0, 0}, make([]byte, 24)...)} {
		if _, err := decodeTCPTable(bad, false, 0, 1); err == nil {
			t.Fatal("accepted incomplete table")
		}
	}
}

func TestNativeWindowsSnapshot(t *testing.T) {
	sockets := []windowsSocket{{PID: 1, Port: 80, ReadStarted: 60}, {PID: 1, Port: 81, ReadStarted: 60}, {PID: 2, Port: 82, ReadStarted: 60}, {PID: 3, Port: 83, ReadStarted: 60}, {PID: 4, Port: 84, ReadStarted: 60}}
	calls := map[int]int{}
	read := func(pid int, before int64, parent bool) windowsOwner {
		calls[pid]++
		if parent != (pid == 5) {
			t.Fatal("unrelated parent lookup")
		}
		switch pid {
		case 1, 2:
			return windowsOwner{Parent: 5, Started: 40, Name: "node.exe", Line: "sample"}
		case 3:
			return windowsOwner{Denied: true}
		case 4:
			return windowsOwner{Name: "recycled.exe", Started: 61}
		case 5:
			return windowsOwner{Name: "editor.exe", Started: 12, Line: "editor"}
		}
		t.Fatal("unexpected PID")
		return windowsOwner{}
	}
	owners, parents := collectWindowsProcesses(context.Background(), sockets, read)
	verified := 0
	rows := assembleWindowsListeners(sockets, owners, parents, func(string, string, int, int64) (windowsLaunch, bool) {
		verified++
		return windowsLaunch{script: "file.js"}, false
	}, nil)
	if len(rows) != 5 || rows[0].parentName != "editor.exe" || rows[1].script != "file.js" || !rows[3].denied || rows[4].name != "" || verified != 2 {
		t.Fatalf("unexpected snapshot %+v", rows)
	}
	for pid := 1; pid <= 5; pid++ {
		if calls[pid] != 1 {
			t.Errorf("PID %d read %d times", pid, calls[pid])
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	owners, parents = collectWindowsProcesses(ctx, sockets, read)
	if len(owners)+len(parents) != 0 {
		t.Fatal("queried after cancellation")
	}
}
