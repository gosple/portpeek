//go:build windows && portpeek_gui

package main

import (
	"os"
	"path/filepath"
	"testing"
	"unsafe"

	"github.com/lxn/win"
	"golang.org/x/sys/windows"
)

func TestDesktopAppIconFromExecutableAndRuntimeAssets(t *testing.T) {
	system, err := windows.GetSystemDirectory()
	if err != nil {
		t.Fatal(err)
	}
	var cache desktopAppIconCache
	defer cache.destroy()
	exe := filepath.Join(system, "WindowsPowerShell", "v1.0", "powershell.exe")
	for _, size := range []int32{26, 39} {
		for _, kind := range []string{"node", "java", "python", "exe"} {
			var icon win.HICON
			if kind == "exe" {
				icon = cache.icon(exe, size)
				if again := cache.icon(exe, size); again != icon {
					t.Fatal("second draw did not reuse the executable icon")
				}
			} else {
				icon = cache.runtimeIcon(kind, size)
			}
			var info win.ICONINFO
			if icon == 0 || !win.GetIconInfo(icon, &info) {
				t.Fatalf("%s has no icon at %d px", kind, size)
			}
			var bitmap win.BITMAP
			got := win.GetObject(win.HGDIOBJ(info.HbmColor), unsafe.Sizeof(bitmap), unsafe.Pointer(&bitmap))
			win.DeleteObject(win.HGDIOBJ(info.HbmColor))
			win.DeleteObject(win.HGDIOBJ(info.HbmMask))
			if got == 0 || bitmap.BmWidth != size || bitmap.BmHeight != size {
				t.Fatalf("%s at %d px has dimensions %d x %d", kind, size, bitmap.BmWidth, bitmap.BmHeight)
			}
		}
	}
}

func TestDesktopAppIconMissingResource(t *testing.T) {
	file := filepath.Join(t.TempDir(), "empty.exe")
	if err := os.WriteFile(file, []byte("contains no icon resource"), 0600); err != nil {
		t.Fatal(err)
	}
	var cache desktopAppIconCache
	defer cache.destroy()
	for _, path := range []string{file, "", "powershell.exe", `\\server\share\remote.exe`} {
		if icon := cache.icon(path, 26); icon != 0 {
			t.Fatalf("unexpected icon for %q", path)
		}
	}
	if icon := cache.runtimeIcon("unknown", 26); icon != 0 {
		t.Fatal("unknown runtime should use the fallback")
	}
}
