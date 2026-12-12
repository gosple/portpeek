//go:build windows && portpeek_gui

package main

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unsafe"

	"github.com/lxn/win"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

func localHTTPURL(row snapshotRow) string {
	switch row.Address {
	case "*", "0.0.0.0":
		row.Address = "127.0.0.1"
	case "::":
		row.Address = "::1"
	default:
		if !net.ParseIP(row.Address).IsLoopback() {
			return ""
		}
	}
	return "http://" + listenerEndpoint(row) + "/"
}

func copyListenerText(owner win.HWND, text string) bool {
	data, err := windows.UTF16FromString(text)
	if err != nil || !win.OpenClipboard(owner) {
		return false
	}
	defer win.CloseClipboard()
	mem := win.GlobalAlloc(win.GMEM_MOVEABLE, uintptr(len(data))*2)
	if mem == 0 {
		return false
	}
	ptr := win.GlobalLock(mem)
	if ptr == nil {
		win.GlobalFree(mem)
		return false
	}
	copy(unsafe.Slice((*uint16)(ptr), len(data)), data)
	win.GlobalUnlock(mem)
	if !win.EmptyClipboard() || win.SetClipboardData(win.CF_UNICODETEXT, win.HANDLE(mem)) == 0 {
		win.GlobalFree(mem)
		return false
	}
	return true // Clipboard now owns the allocation.
}

// Capture values before TrackPopupMenuEx can dispatch a new snapshot.
type listenerActions struct {
	owner    win.HWND
	first    int
	commands []func() bool
}

func (a *listenerActions) add(menu win.HMENU, title string, run func() bool) {
	appendDesktopItem(menu, uintptr(a.first+len(a.commands)), title, 0)
	a.commands = append(a.commands, run)
}

func (a *listenerActions) open(menu win.HMENU, title, file, args, dir string) {
	a.add(menu, title, func() bool {
		var params, cwd *uint16
		if args != "" {
			params = viewUTF16(args)
		}
		if dir != "" {
			cwd = viewUTF16(dir)
		}
		return windows.ShellExecute(windows.Handle(a.owner), nil, viewUTF16(file), params, cwd, win.SW_SHOWNORMAL) == nil
	})
}

func (a *listenerActions) endpoint(menu win.HMENU, row snapshotRow, nested bool) {
	if nested {
		sub := win.CreatePopupMenu()
		if sub == 0 {
			return
		}
		label := listenerEndpoint(row)
		if row.PID > 0 {
			label += fmt.Sprintf(" · PID %d", row.PID)
		}
		caption := viewUTF16(label)
		ok, _, _ := desktopAppend.Call(uintptr(menu), win.MF_POPUP, uintptr(sub), uintptr(unsafe.Pointer(caption)))
		if ok == 0 {
			win.DestroyMenu(sub)
			return
		}
		menu = sub
	}
	a.add(menu, tr("Copy address", "复制监听地址"), func() bool { return copyListenerText(a.owner, listenerEndpoint(row)) })
	a.add(menu, tr("Copy port", "复制端口号"), func() bool { return copyListenerText(a.owner, strconv.Itoa(row.Port)) })
	if row.PID > 0 {
		a.add(menu, tr("Copy PID", "复制 PID"), func() bool { return copyListenerText(a.owner, strconv.Itoa(row.PID)) })
	}
	if url := localHTTPURL(row); url != "" {
		a.open(menu, tr("Open in browser (HTTP)", "在浏览器打开（HTTP）"), url, "", "")
	}
}

// Only launch installed editors registered with Windows, never an executable
// found by searching the listener's working directory.
func registeredEditor(name string) string {
	for _, root := range []registry.Key{registry.CURRENT_USER, registry.LOCAL_MACHINE} {
		key, err := registry.OpenKey(root, `Software\Microsoft\Windows\CurrentVersion\App Paths\`+name, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		path, _, err := key.GetStringValue("")
		key.Close()
		path = strings.Trim(path, `"`)
		if err == nil && filepath.IsAbs(path) && strings.EqualFold(filepath.Base(path), name) {
			if info, err := os.Stat(path); err == nil && !info.IsDir() {
				return path
			}
		}
	}
	return ""
}

func (a *listenerActions) directory(menu win.HMENU, path string) {
	if !filepath.IsAbs(path) || len(filepath.VolumeName(path)) != 2 {
		return
	}
	if system, err := windows.GetSystemDirectory(); err == nil {
		a.open(menu, tr("Open in Command Prompt", "在命令提示符打开"), filepath.Join(system, "cmd.exe"), "/D", path)
	}
	for _, editor := range []struct{ name, file string }{{"VS Code", "Code.exe"}, {"Cursor", "Cursor.exe"}, {"IntelliJ IDEA", "idea64.exe"}} {
		if app := registeredEditor(editor.file); app != "" {
			a.open(menu, fmt.Sprintf(tr("Open in %s", "在 %s 打开"), editor.name), app, windows.EscapeArg(path), "")
		}
	}
}
