//go:build windows

package main

import (
	"io"
	"slices"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Read just CurrentDirectory.DosPath from the Java process. Keep the same
// handle for the identity check and all reads so a reused PID cannot supply
// another process's working directory. No debug privilege is requested.
func windowsProcessDirectory(pid int, started int64) (string, error) {
	if pid <= 0 || int(uint32(pid)) != pid || started <= 0 {
		return "", windows.ERROR_INVALID_PARAMETER
	}
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_INFORMATION|windows.PROCESS_VM_READ, false, uint32(pid))
	if err != nil {
		return "", err
	}
	defer windows.CloseHandle(h)
	var created, exit, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(h, &created, &exit, &kernel, &user); err != nil {
		return "", err
	}
	// CIM truncates the native creation timestamp to microseconds.
	const unixEpochTicks = 621355968000000000 // .NET ticks at 1970-01-01 UTC
	if (started-unixEpochTicks)/10 != created.Nanoseconds()/1000 {
		return "", windows.ERROR_INVALID_DATA
	}

	if unsafe.Sizeof(uintptr(0)) == 8 {
		var wow64PEB uintptr
		if err := windows.NtQueryInformationProcess(h, windows.ProcessWow64Information,
			unsafe.Pointer(&wow64PEB), uint32(unsafe.Sizeof(wow64PEB)), nil); err != nil {
			return "", err
		}
		if wow64PEB != 0 {
			// PEB32.ProcessParameters and RTL_USER_PROCESS_PARAMETERS32.CurrentDirectory.
			return readWindowsDirectory[uint32](h, wow64PEB, 0x10, 0x24)
		}
	}
	var info windows.PROCESS_BASIC_INFORMATION
	if err := windows.NtQueryInformationProcess(h, windows.ProcessBasicInformation,
		unsafe.Pointer(&info), uint32(unsafe.Sizeof(info)), nil); err != nil {
		return "", err
	}
	return readWindowsDirectory[uintptr](h, uintptr(unsafe.Pointer(info.PebBaseAddress)),
		unsafe.Offsetof(windows.PEB{}.ProcessParameters),
		unsafe.Offsetof(windows.RTL_USER_PROCESS_PARAMETERS{}.CurrentDirectory))
}

// Remote addresses are integers, never Go pointers. The target's pointer
// width determines both the pointer size and UNICODE_STRING's alignment.
func readWindowsDirectory[P uint32 | uintptr](h windows.Handle, peb, paramsOffset, dirOffset uintptr) (string, error) {
	read := func(address uintptr, dst unsafe.Pointer, size uintptr) error {
		var n uintptr
		if err := windows.ReadProcessMemory(h, address, (*byte)(dst), size, &n); err != nil {
			return err
		}
		if n != size {
			return io.ErrUnexpectedEOF
		}
		return nil
	}
	var params P
	if err := read(peb+paramsOffset, unsafe.Pointer(&params), unsafe.Sizeof(params)); err != nil {
		return "", err
	}
	var path struct {
		length, maximum uint16
		buffer          P
	}
	if err := read(uintptr(params)+dirOffset, unsafe.Pointer(&path), unsafe.Sizeof(path)); err != nil {
		return "", err
	}
	if path.length == 0 || path.length%2 != 0 || path.length > path.maximum || path.buffer == 0 {
		return "", windows.ERROR_INVALID_DATA
	}
	buf := make([]uint16, path.length/2)
	if err := read(uintptr(path.buffer), unsafe.Pointer(&buf[0]), uintptr(path.length)); err != nil {
		return "", err
	}
	if slices.Contains(buf, 0) {
		return "", windows.ERROR_INVALID_DATA
	}
	return windows.UTF16ToString(buf), nil
}
