package main

import (
	"context"
	"encoding/binary"
	"errors"
	"net/netip"
	"strconv"
)

// GetExtendedTcpTable(TCP_TABLE_OWNER_PID_LISTENER) returns a DWORD count
// followed by MIB_TCPROW_OWNER_PID or MIB_TCP6ROW_OWNER_PID records.
// Addresses, scope IDs and ports use network byte order; DWORDs are native.
func decodeTCPTable(data []byte, ipv6 bool, wanted int, started int64) ([]windowsSocket, error) {
	size, portOffset := 24, 8
	if ipv6 {
		size, portOffset = 56, 20
	}
	invalid := errors.New(tr("Windows returned an incomplete TCP table.", "Windows 返回的 TCP 监听表不完整。"))
	if len(data) < 4 {
		return nil, invalid
	}
	count := int(binary.LittleEndian.Uint32(data))
	data = data[4:]
	if count < 0 || count > len(data)/size {
		return nil, invalid
	}
	var rows []windowsSocket
	for range count {
		r := data[:size]
		data = data[size:]
		port := int(binary.BigEndian.Uint16(r[portOffset:]))
		if port == 0 {
			return nil, invalid
		}
		if wanted != 0 && port != wanted {
			continue
		}
		ip := netip.AddrFrom4([4]byte(r[4:8]))
		if ipv6 {
			ip = netip.AddrFrom16([16]byte(r[:16]))
			if scope := binary.BigEndian.Uint32(r[16:]); scope != 0 {
				ip = ip.WithZone(strconv.FormatUint(uint64(scope), 10))
			}
		}
		rows = append(rows, windowsSocket{Address: ip.String(), Port: port, PID: int(binary.LittleEndian.Uint32(r[size-4:])), ReadStarted: started})
	}
	return rows, nil
}

// Never enrich an endpoint with metadata from a process created after the
// table read began. Keep the endpoint even if the process cannot be opened.
func collectWindowsProcesses(ctx context.Context, sockets []windowsSocket, read func(pid int, before int64, parent bool) windowsOwner) (map[int]*windowsOwner, map[int]windowsParent) {
	owners := make(map[int]*windowsOwner)
	parents := make(map[int]windowsParent)
	for _, s := range sockets {
		if ctx.Err() != nil {
			break
		}
		if s.PID <= 0 || owners[s.PID] != nil {
			continue
		}
		p := read(s.PID, s.ReadStarted, false)
		owners[s.PID] = &p
	}
	for _, p := range owners {
		if ctx.Err() != nil {
			break
		}
		if p.Parent <= 0 || p.Started <= 0 {
			continue
		}
		if _, ok := parents[p.Parent]; ok {
			continue
		}
		if owner := owners[p.Parent]; owner != nil && owner.Line != "" {
			parents[p.Parent] = windowsParent{owner.Name, owner.Line, owner.Started}
			continue
		}
		parent := read(p.Parent, p.Started, true)
		parents[p.Parent] = windowsParent{parent.Name, parent.Line, parent.Started}
	}
	return owners, parents
}
