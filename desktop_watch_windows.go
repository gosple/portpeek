//go:build windows && portpeek_gui

package main

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"unsafe"

	"github.com/lxn/win"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const watchedKey = `Software\PortPeek`
const watchedValue = "WatchedDirectories"

func readWatchedDirectories(keyPath string) ([]string, error) {
	key, err := registry.OpenKey(registry.CURRENT_USER, keyPath, registry.QUERY_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer key.Close()
	dirs, _, err := key.GetStringsValue(watchedValue)
	if errors.Is(err, registry.ErrNotExist) {
		return nil, nil
	}
	return dirs, err
}

func saveWatchedDirectories(keyPath string, dirs []string) error {
	key, _, err := registry.CreateKey(registry.CURRENT_USER, keyPath, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer key.Close()
	return key.SetStringsValue(watchedValue, dirs)
}

// Match only directory evidence. A program installed inside a watched tree,
// or a forwarder executable located there, cannot identify its source project.
func rowDirectory(row snapshotRow) string {
	switch row.ProjectKind {
	case "project", "workspace", "script", "directory":
		if filepath.IsAbs(row.ProjectPath) {
			return filepath.Clean(row.ProjectPath)
		}
	}
	return ""
}

func rowWatchTarget(row snapshotRow) string {
	path := rowDirectory(row)
	if path == "" || filepath.Dir(path) == path {
		return ""
	}
	return path
}

func directoryWatchState(path string, dirs []string) (direct int, viaParent bool) {
	direct = -1
	if !filepath.IsAbs(path) {
		return
	}
	for i, dir := range dirs {
		if !filepath.IsAbs(dir) {
			continue
		}
		relative, err := filepath.Rel(dir, path)
		if err != nil {
			continue
		}
		if relative == "." {
			direct = i
		} else if filepath.IsLocal(relative) {
			viaParent = true
		}
	}
	return
}

func watchedDirectory(row snapshotRow, dirs []string) bool {
	direct, viaParent := directoryWatchState(rowDirectory(row), dirs)
	return direct >= 0 || viaParent
}

func pickWatchedDirectory(owner win.HWND) (string, error) {
	hr := win.CoInitializeEx(nil, win.COINIT_APARTMENTTHREADED)
	if hr < 0 {
		return "", fmt.Errorf(tr("Could not open the folder picker (0x%08X).", "无法打开目录选择器（0x%08X）。"), uint32(hr))
	}
	defer win.CoUninitialize()

	const filesystemDirectories = 0x0001
	const newDialogStyle = 0x0040
	const editBox = 0x0010
	const noNewFolderButton = 0x0200
	var name [windows.MAX_PATH]uint16
	info := win.BROWSEINFO{HwndOwner: owner, LpszTitle: viewUTF16(tr("Select a project directory or parent directory to follow.", "选择要关注的项目目录或上级目录")),
		PszDisplayName: &name[0], UlFlags: filesystemDirectories | newDialogStyle | editBox | noNewFolderButton}
	item := win.SHBrowseForFolder(&info)
	if item == 0 {
		return "", nil
	}
	defer win.CoTaskMemFree(item)
	// SHGetPathFromIDListW has a MAX_PATH limit. Ask the shell for an allocated path.
	const filesystemPath = 0x80058000
	var path *uint16
	getName := windows.NewLazySystemDLL("shell32.dll").NewProc("SHGetNameFromIDList")
	result, _, _ := getName.Call(item, filesystemPath, uintptr(unsafe.Pointer(&path)))
	if int32(result) < 0 || path == nil {
		return "", errors.New(tr("Could not get the full path of the selected directory.", "无法取得所选目录的完整路径。"))
	}
	defer win.CoTaskMemFree(uintptr(unsafe.Pointer(path)))
	return filepath.Clean(windows.UTF16PtrToString(path)), nil
}

func (v *desktopView) updateWatchButton() {
	label := tr("Follow directory…", "关注目录…")
	if len(v.watched) > 0 {
		label = fmt.Sprintf(tr("Followed directories (%d) ▾", "关注目录 (%d) ▾"), len(v.watched))
	}
	viewSetText(v.watchButton, label)
}

func (v *desktopView) loadWatchSettings() bool {
	// Retry a failed initial read before allowing a write over existing settings.
	if v.watchErr == nil {
		return true
	}
	v.watched, v.watchErr = readWatchedDirectories(v.watchKey)
	if v.watchErr != nil {
		win.MessageBox(v.parent, viewUTF16(tr("Could not read followed directories: ", "无法读取关注目录。")+v.watchErr.Error()), viewUTF16("PortPeek"), win.MB_ICONERROR|win.MB_OK)
		return false
	}
	v.updateWatchButton()
	v.rebuild(v.selected)
	return true
}

func (v *desktopView) manageWatchedDirectories() {
	if !v.loadWatchSettings() {
		return
	}

	const add = 1
	const firstRemove = 2
	choice := add
	if len(v.watched) > 0 {
		menu := win.CreatePopupMenu()
		if menu == 0 {
			return
		}
		appendDesktopItem(menu, add, tr("Follow another directory…", "添加关注目录…"), 0)
		appendDesktopItem(menu, 0, "", win.MF_SEPARATOR)
		for i, dir := range v.watched {
			appendDesktopItem(menu, uintptr(firstRemove+i), tr("Unfollow  ", "取消关注  ")+dir, 0)
		}
		var anchor win.RECT
		win.GetWindowRect(v.watchButton, &anchor)
		choice = int(win.TrackPopupMenuEx(menu, win.TPM_RETURNCMD|win.TPM_NONOTIFY,
			anchor.Left, anchor.Bottom, v.parent, nil))
		win.DestroyMenu(menu)
	}

	switch {
	case choice == add:
		dir, err := pickWatchedDirectory(v.parent)
		if err != nil {
			win.MessageBox(v.parent, viewUTF16(err.Error()), viewUTF16("PortPeek"), win.MB_ICONERROR|win.MB_OK)
			return
		}
		if dir != "" {
			v.setDirectoryWatched(dir, true)
		}
	case choice >= firstRemove && choice-firstRemove < len(v.watched):
		v.setDirectoryWatched(v.watched[choice-firstRemove], false)
	}
}

func (v *desktopView) setDirectoryWatched(path string, enable bool) {
	direct, _ := directoryWatchState(path, v.watched)
	if (direct >= 0) == enable {
		return
	}
	updated := slices.Clone(v.watched)
	if enable {
		updated = append(updated, path)
	} else {
		updated = slices.Delete(updated, direct, direct+1)
	}
	if err := saveWatchedDirectories(v.watchKey, updated); err != nil {
		win.MessageBox(v.parent, viewUTF16(tr("Could not save followed directories: ", "无法保存关注目录。")+err.Error()), viewUTF16("PortPeek"), win.MB_ICONERROR|win.MB_OK)
		return
	}
	v.watched = updated
	v.updateWatchButton()
	v.rebuild(v.selected)
}

// WM_CONTEXTMENU gives screen coordinates, or (-1, -1) for the keyboard.
func (v *desktopView) rowAtContextPoint(point win.POINT) (int, win.POINT) {
	if point.X == -1 && point.Y == -1 {
		index := int(int32(win.SendMessage(v.list, win.LVM_GETNEXTITEM, ^uintptr(0), win.LVNI_SELECTED)))
		if index < 0 || index >= len(v.visible) {
			return -1, point
		}
		win.SendMessage(v.list, win.LVM_ENSUREVISIBLE, uintptr(index), 0)
		bounds := win.RECT{Left: win.LVIR_BOUNDS}
		if viewSendData(v.list, win.LVM_GETITEMRECT, uintptr(index), unsafe.Pointer(&bounds)) == 0 {
			return -1, point
		}
		point = win.POINT{X: max(0, bounds.Left), Y: bounds.Bottom}
		if !win.ClientToScreen(v.list, &point) {
			return -1, point
		}
		return index, point
	}
	hit := win.LVHITTESTINFO{Pt: point}
	if !win.ScreenToClient(v.list, &hit.Pt) {
		return -1, point
	}
	index := int(int32(viewSendData(v.list, win.LVM_SUBITEMHITTEST, 0, unsafe.Pointer(&hit))))
	if index < 0 || index >= len(v.visible) || hit.Flags&win.LVHT_ONITEM == 0 {
		return -1, point
	}
	return index, point
}

func (v *desktopView) showRowWatchMenu(point win.POINT) {
	index, anchor := v.rowAtContextPoint(point)
	if index < 0 {
		return
	}
	// A refresh may reorder or replace this row while the native menu runs.
	// Keep the exact directory and the operation that the user saw.
	path := rowWatchTarget(v.rows[v.visible[index]])
	if path == "" {
		return
	}
	v.selectIndex(index)
	if !v.loadWatchSettings() {
		return
	}
	direct, viaParent := directoryWatchState(path, v.watched)
	action := tr("Follow this directory", "关注此目录")
	if direct >= 0 {
		action = tr("Unfollow this directory", "取消关注此目录")
	}
	menu := win.CreatePopupMenu()
	if menu == 0 {
		return
	}
	defer win.DestroyMenu(menu)
	appendDesktopItem(menu, 0, path, win.MF_GRAYED)
	if viaParent {
		hint := tr("You follow a parent directory. You can also follow this one.", "上级目录已关注，也可单独关注此目录")
		if direct >= 0 {
			hint = tr("You follow a parent directory, so this one will stay at the top.", "上级目录已关注，取消后仍会置顶")
		}
		appendDesktopItem(menu, 0, hint, win.MF_GRAYED)
	}
	const toggle = 1
	appendDesktopItem(menu, toggle, action, 0)
	cmd := win.TrackPopupMenuEx(menu, win.TPM_RETURNCMD|win.TPM_NONOTIFY|win.TPM_RIGHTBUTTON,
		anchor.X, anchor.Y, v.parent, nil)
	if cmd == toggle {
		v.setDirectoryWatched(path, direct < 0)
	}
}
