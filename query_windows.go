//go:build windows

package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/windows"
)

func query(port int) ([]listener, error) {
	return queryWindows(context.Background(), port)
}

func queryWindows(parent context.Context, port int) ([]listener, error) {
	ctx, cancel := context.WithTimeout(parent, 20*time.Second)
	defer cancel()
	var sockets []windowsSocket
	for _, family := range []uint32{windows.AF_INET, windows.AF_INET6} {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		started := dotNetTicksAtUnixEpoch + time.Now().UnixNano()/100
		table, err := windowsTCPTable(family)
		if err != nil {
			if family == windows.AF_INET6 && (errors.Is(err, windows.ERROR_NOT_SUPPORTED) || errors.Is(err, windows.WSAEAFNOSUPPORT)) {
				continue
			}
			if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
				return nil, errors.New(tr("Permission denied reading TCP listeners from Windows.", "系统拒绝读取 Windows 的 TCP 监听列表。"))
			}
			return nil, fmt.Errorf(tr("Could not read Windows TCP listeners (%w).", "无法读取 Windows TCP 监听列表（%w）。"), err)
		}
		rows, err := decodeTCPTable(table, family == windows.AF_INET6, port, started)
		if err != nil {
			return nil, err
		}
		sockets = append(sockets, rows...)
	}
	owners, parents := collectWindowsProcesses(ctx, sockets, readWindowsProcess)
	if err := parent.Err(); err != nil {
		return nil, err
	}
	return assembleWindowsListeners(sockets, owners, parents, windowsVerifiedLaunch, windowsVerifiedLocalFile), nil
}

func windowsVerifiedLaunch(name, line string, pid int, started int64) (windowsLaunch, bool) {
	args, err := windows.DecomposeCommandLine(line)
	if err != nil {
		return windowsLaunch{}, false
	}
	// Only an actual relative -jar operand justifies reading the owner's cwd.
	// Never use PortPeek's own directory or attribute the cwd by itself.
	verifyFile := windowsVerifiedLocalFile
	if len(args) > 1 && windowsRuntime(name) == "java" {
		jar := javaJarArgs(args[1:])
		if len(jar) > 0 && relativeJavaJar(filepath.ToSlash(jar[0])) && filepath.IsLocal(jar[0]) {
			dir, err := windowsProcessDirectory(pid, started)
			if err != nil || !filepath.IsAbs(dir) || len(filepath.VolumeName(dir)) != 2 {
				return windowsLaunch{}, errors.Is(err, windows.ERROR_ACCESS_DENIED)
			}
			jar[0] = filepath.Join(dir, jar[0])
			verifyFile = windowsVerifiedRelativeJar
		}
	}
	launch := windowsLaunchArguments(name, args)
	if launch.script == "" {
		return windowsLaunch{}, false
	}
	if file, denied := verifyFile(launch.script); file == "" {
		return windowsLaunch{}, denied
	}
	if launch.packageDir != "" {
		home, _ := os.UserHomeDir()
		var manifest struct {
			Dependencies, DevDependencies map[string]string
		}
		if strings.EqualFold(launch.packageDir, home) ||
			!readPackageManifest(filepath.Join(launch.packageDir, "package.json"), &manifest) ||
			(manifest.Dependencies["vite"] == "" && manifest.DevDependencies["vite"] == "") {
			return windowsLaunch{}, false
		}
	}
	return launch, false
}

func windowsLocalDrive(file string) bool {
	if len(file) < 4 || !isDriveLetter(file[0]) || file[1] != ':' || file[2] != '\\' {
		return false
	}
	root, err := windows.UTF16PtrFromString(file[:3])
	if err != nil {
		return false
	}
	switch windows.GetDriveType(root) {
	case windows.DRIVE_FIXED, windows.DRIVE_REMOVABLE, windows.DRIVE_CDROM, windows.DRIVE_RAMDISK:
		return true
	}
	return false
}

// A junction in a relative launch path can point outside the apparent
// repository or onto a network share. Check each component before descending.
func windowsVerifiedRelativeJar(file string) (string, bool) {
	if !windowsLocalDrive(file) {
		return "", false
	}
	for i := 3; i <= len(file); i++ {
		if i < len(file) && file[i] != '\\' {
			continue
		}
		info, err := os.Lstat(file[:i])
		if err != nil {
			return "", os.IsPermission(err)
		}
		if i == len(file) && !info.Mode().IsRegular() || i < len(file) && !info.IsDir() {
			return "", false
		}
	}
	return file, false
}

func windowsVerifiedLocalFile(file string) (string, bool) {
	if !windowsLocalDrive(file) {
		return "", false
	}
	info, err := os.Stat(file)
	if err != nil || !info.Mode().IsRegular() {
		return "", os.IsPermission(err)
	}
	return file, false
}

func listenerRuntimeIcon(row listener) string {
	name := row.name
	if row.exePath != "" {
		name = windowsExecutableName(row.exePath)
	}
	return windowsRuntime(name)
}
