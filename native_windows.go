//go:build windows

package main

import (
	"errors"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"
)

var getExtendedTCPTable = windows.NewLazySystemDLL("iphlpapi.dll").NewProc("GetExtendedTcpTable")

func windowsTCPTable(family uint32) ([]byte, error) {
	const ownerPIDListener = 3
	if err := getExtendedTCPTable.Find(); err != nil {
		return nil, err
	}
	// A small initial buffer normally avoids a sizing call. The table can
	// grow between calls, so allow bounded retries.
	buf := make([]byte, 4096)
	for range 5 {
		size := uint32(len(buf))
		result, _, _ := getExtendedTCPTable.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)), 0, uintptr(family), ownerPIDListener, 0)
		switch windows.Errno(result) {
		case 0:
			if size > uint32(len(buf)) {
				return nil, windows.ERROR_INVALID_DATA
			}
			return buf[:size], nil
		case windows.ERROR_INSUFFICIENT_BUFFER:
			if size > 64<<20 || size <= uint32(len(buf)) {
				return nil, windows.ERROR_INVALID_DATA
			}
			buf = make([]byte, size)
		default:
			return nil, windows.Errno(result)
		}
	}
	return nil, windows.ERROR_INSUFFICIENT_BUFFER
}

// Convert FILETIME (1601 epoch) to the 100ns ticks used by listener.started.
func processTicks(t windows.Filetime) int64 {
	return dotNetTicksAtUnixEpoch + t.Nanoseconds()/100
}

func readWindowsProcess(pid int, before int64, parent bool) windowsOwner {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return windowsOwner{Denied: errors.Is(err, windows.ERROR_ACCESS_DENIED)}
	}
	defer windows.CloseHandle(h)
	var created, exit, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(h, &created, &exit, &kernel, &user); err != nil {
		return windowsOwner{Denied: errors.Is(err, windows.ERROR_ACCESS_DENIED)}
	}
	p := windowsOwner{Started: processTicks(created)}
	if p.Started >= before || p.Started <= 0 {
		return windowsOwner{}
	}
	var info windows.PROCESS_BASIC_INFORMATION
	if !parent && windows.NtQueryInformationProcess(h, windows.ProcessBasicInformation, unsafe.Pointer(&info), uint32(unsafe.Sizeof(info)), nil) == nil {
		p.Parent = int(info.InheritedFromUniqueProcessId)
	}
	for _, capacity := range []int{512, 32768} {
		path := make([]uint16, capacity)
		size := uint32(len(path))
		err = windows.QueryFullProcessImageName(h, 0, &path[0], &size)
		if !errors.Is(err, windows.ERROR_INSUFFICIENT_BUFFER) {
			if err == nil && size > 0 {
				p.Exe = windows.UTF16ToString(path[:size])
				p.Name = filepath.Base(p.Exe)
			}
			break
		}
	}
	p.Denied = errors.Is(err, windows.ERROR_ACCESS_DENIED)
	if parent || windowsRuntime(p.Name) != "" {
		p.Line = windowsCommandLine(h)
	}
	return p
}

// The returned UNICODE_STRING points inside the caller's buffer. Check the
// range before slicing, and never dereference an address outside the result.
func windowsCommandLine(h windows.Handle) string {
	buf := make([]uint16, 1024)
	for range 2 {
		var n uint32
		base := unsafe.Pointer(&buf[0])
		err := windows.NtQueryInformationProcess(h, windows.ProcessCommandLineInformation, base, uint32(len(buf)*2), &n)
		if err != nil {
			if n <= uint32(len(buf)*2) || n > 128<<10 {
				return ""
			}
			buf = make([]uint16, (n+1)/2)
			continue
		}
		header := (*windows.NTUnicodeString)(base)
		if uintptr(n) < unsafe.Sizeof(*header) || n > uint32(len(buf)*2) {
			return ""
		}
		offset := uintptr(unsafe.Pointer(header.Buffer)) - uintptr(base)
		if offset < unsafe.Sizeof(*header) || offset > uintptr(n) || offset%2 != 0 || header.Length%2 != 0 ||
			header.Length > header.MaximumLength || uintptr(header.Length) > uintptr(n)-offset {
			return ""
		}
		return windows.UTF16ToString(buf[offset/2 : offset/2+uintptr(header.Length)/2])
	}
	return ""
}
