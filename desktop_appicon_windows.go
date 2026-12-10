//go:build windows && portpeek_gui

package main

import (
	"embed"
	"path/filepath"
	"strings"
	"unsafe"

	"github.com/lxn/win"
)

//go:embed assets/runtime-icons/*.png
var desktopRuntimeIcons embed.FS

var createRuntimeIcon = desktopUser32.NewProc("CreateIconFromResourceEx")

type desktopAppIconKey struct {
	source string
	size   int32
}

type desktopCachedIcon struct {
	handle win.HICON
	used   uint64
}

// Owned by the UI thread. Both lists borrow handles for one draw at a time.
type desktopAppIconCache struct {
	entries map[desktopAppIconKey]desktopCachedIcon
	clock   uint64
}

func (c *desktopAppIconCache) icon(path string, size int32) win.HICON {
	if !strings.EqualFold(filepath.Ext(path), ".exe") {
		return 0
	}
	return c.lookup(path, size, extractDesktopAppIcon)
}

func extractDesktopAppIcon(path string, size int32) win.HICON {
	// Check the same local drive/file policy as the listener query before the
	// shell opens a file. Request the first embedded icon at the physical DPI.
	if file, _ := windowsVerifiedLocalFile(path); file == "" {
		return 0
	}
	var icon win.HICON
	if win.SHDefExtractIcon(desktopText(path), 0, 0, &icon, nil, uint32(size)) != win.S_OK {
		return 0
	}
	return icon
}

func (c *desktopAppIconCache) runtimeIcon(kind string, size int32) win.HICON {
	switch kind {
	case "node", "java", "python":
		return c.lookup(kind, size, loadDesktopRuntimeIcon)
	}
	return 0
}

func loadDesktopRuntimeIcon(kind string, size int32) win.HICON {
	png, err := desktopRuntimeIcons.ReadFile("assets/runtime-icons/" + kind + ".png")
	if err != nil || len(png) == 0 {
		return 0
	}
	// Windows accepts a PNG as the image data of a single RT_ICON resource.
	icon, _, _ := createRuntimeIcon.Call(uintptr(unsafe.Pointer(&png[0])), uintptr(len(png)),
		1, 0x00030000, uintptr(size), uintptr(size), 0)
	return win.HICON(icon)
}

func (c *desktopAppIconCache) lookup(source string, size int32, load func(string, int32) win.HICON) win.HICON {
	if size <= 0 || size > 0xffff {
		return 0
	}
	key := desktopAppIconKey{source, size}
	c.clock++
	if entry, found := c.entries[key]; found {
		entry.used = c.clock
		c.entries[key] = entry
		return entry.handle
	}
	const limit = 128
	if len(c.entries) == limit {
		var oldest desktopAppIconKey
		age := c.clock
		for k, entry := range c.entries {
			if entry.used < age {
				oldest, age = k, entry.used
			}
		}
		if handle := c.entries[oldest].handle; handle != 0 {
			win.DestroyIcon(handle)
		}
		delete(c.entries, oldest)
	}
	if c.entries == nil {
		c.entries = make(map[desktopAppIconKey]desktopCachedIcon)
	}
	// Keep misses too: many console executables have no icon resource.
	handle := load(source, size)
	c.entries[key] = desktopCachedIcon{handle, c.clock}
	return handle
}

func (c *desktopAppIconCache) destroy() {
	for _, entry := range c.entries {
		if entry.handle != 0 {
			win.DestroyIcon(entry.handle)
		}
	}
	*c = desktopAppIconCache{}
}
