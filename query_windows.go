//go:build windows

package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode/utf16"

	"golang.org/x/sys/windows"
)

// Send the complete socket snapshot first. A disappearing process or a slow
// metadata provider must not turn a known listener into an empty result.
const windowsQuery = `
$ErrorActionPreference = 'Stop'
[Console]::OutputEncoding = [Text.UTF8Encoding]::new($false)
function AccessDenied($err) {
    $err.CategoryInfo.Category -eq 'PermissionDenied' -or
        $err.Exception -is [UnauthorizedAccessException] -or
        $err.Exception.NativeErrorCode -eq 'AccessDenied'
}
function UtcTicks($date) {
    if ($date -and $date.Year -ge 1970) { $date.ToUniversalTime().Ticks } else { 0 }
}
try {
    $sockets = @(Get-CimInstance -Namespace root/StandardCimv2 -ClassName MSFT_NetTCPConnection -Filter '__SOCKET_FILTER__')
    $rows = @(foreach ($s in $sockets) {
        @{address = $s.LocalAddress; port = $s.LocalPort; pid = $s.OwningProcess; created = UtcTicks $s.CreationTime}
    })
    [Console]::WriteLine((ConvertTo-Json -InputObject $rows -Compress))
} catch {
    if (AccessDenied $_) { exit 5 }
    $reason = [string]$_.Exception.NativeErrorCode
    if (-not $reason) { $reason = [string]$_.CategoryInfo.Category }
    [Console]::WriteLine((ConvertTo-Json -InputObject @{listError = $reason} -Compress))
    exit 1
}
function ReadOwners($ids) {
    $filter = ($ids | ForEach-Object { "ProcessId = $_" }) -join ' OR '
    $processes = @(Get-CimInstance -ClassName Win32_Process -Filter $filter -Property ProcessId,Name,ExecutablePath,CommandLine,CreationDate)
    foreach ($p in $processes) {
        $detail = @{pid = $p.ProcessId; name = $p.Name; exe = $p.ExecutablePath; started = UtcTicks $p.CreationDate}
        if ($p.Name -match '^(node|pythonw?(3(\.[0-9]+)?)?)\.exe$') {
            $detail.line = $p.CommandLine
        }
        [Console]::WriteLine((ConvertTo-Json -InputObject $detail -Compress))
    }
}
$owners = @($sockets | Select-Object -ExpandProperty OwningProcess -Unique)
for ($i = 0; $i -lt $owners.Count; $i += 32) {
    $end = [Math]::Min($i + 31, $owners.Count - 1)
    $batch = @($owners[$i..$end])
    try {
        ReadOwners $batch
    } catch {
        if ($batch.Count -eq 1) {
            [Console]::WriteLine((ConvertTo-Json -InputObject @{pid = $batch[0]; denied = AccessDenied $_} -Compress))
            continue
        }
        # A denied batch does not establish which individual owner was denied.
        foreach ($idToRead in $batch) {
            try { ReadOwners $idToRead }
            catch {
                [Console]::WriteLine((ConvertTo-Json -InputObject @{pid = $idToRead; denied = AccessDenied $_} -Compress))
            }
        }
    }
}`

func query(port int) ([]listener, error) {
	return queryWindows(context.Background(), port)
}

func queryWindows(parent context.Context, port int) ([]listener, error) {
	system, err := windows.GetSystemDirectory()
	if err != nil {
		return nil, fmt.Errorf(tr("Could not locate the Windows system directory (%v).", "无法取得 Windows 系统目录（%v）。"), err)
	}
	exe := filepath.Join(system, "WindowsPowerShell", "v1.0", "powershell.exe")
	filter := "State = 2"
	if port != 0 {
		filter += " AND LocalPort = " + strconv.Itoa(port)
	}
	source := strings.ReplaceAll(windowsQuery, "__SOCKET_FILTER__", filter)
	// Windows PowerShell's -EncodedCommand accepts UTF-16LE.
	utf16le := make([]byte, 0, 2*len(source))
	for _, unit := range utf16.Encode([]rune(source)) {
		utf16le = binary.LittleEndian.AppendUint16(utf16le, unit)
	}
	ctx, cancel := context.WithTimeout(parent, 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, "-NoLogo", "-NoProfile", "-NonInteractive",
		"-EncodedCommand", base64.StdEncoding.EncodeToString(utf16le))
	// A desktop refresh must not open a PowerShell console in front of the window.
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
	output, err := cmd.Output()
	if parent.Err() != nil {
		return nil, parent.Err()
	}
	if ctx.Err() != nil && !bytes.Contains(output, []byte{'\n'}) {
		return nil, errors.New(tr("Timed out reading TCP listeners from Windows.", "读取 Windows 的 TCP 监听列表超时。"))
	}
	if err != nil && len(bytes.TrimSpace(output)) == 0 {
		var exit *exec.ExitError
		if os.IsPermission(err) || errors.As(err, &exit) && exit.ExitCode() == 5 {
			return nil, errors.New(tr("Permission denied reading TCP listeners from Windows.", "系统拒绝读取 Windows 的 TCP 监听列表。"))
		}
		return nil, fmt.Errorf(tr("Could not read TCP listeners using Windows PowerShell (%v).", "无法通过 Windows PowerShell 读取监听列表（%v）。"), err)
	}
	return parseWindowsQuery(output, port, windowsVerifiedScript, windowsVerifiedLocalFile)
}

func windowsVerifiedScript(name, line string) (script string, denied bool) {
	args, err := windows.DecomposeCommandLine(line)
	if err != nil {
		return "", false
	}
	script = windowsScriptArgument(name, args)
	if script == "" {
		return "", false
	}
	return windowsVerifiedLocalFile(script)
}

func windowsVerifiedLocalFile(file string) (string, bool) {
	if len(file) < 4 || !isDriveLetter(file[0]) || file[1] != ':' || file[2] != '\\' {
		return "", false
	}
	root, err := windows.UTF16PtrFromString(file[:3])
	if err != nil {
		return "", false
	}
	switch windows.GetDriveType(root) {
	case windows.DRIVE_FIXED, windows.DRIVE_REMOVABLE, windows.DRIVE_CDROM, windows.DRIVE_RAMDISK:
	default:
		return "", false
	}
	info, err := os.Stat(file)
	if err != nil || !info.Mode().IsRegular() {
		return "", os.IsPermission(err)
	}
	return file, false
}
