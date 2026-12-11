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
    $readStarted = [DateTime]::UtcNow.Ticks
    $sockets = @(Get-CimInstance -Namespace root/StandardCimv2 -ClassName MSFT_NetTCPConnection -Filter '__SOCKET_FILTER__')
    $rows = @(foreach ($s in $sockets) {
        @{address = $s.LocalAddress; port = $s.LocalPort; pid = $s.OwningProcess; created = UtcTicks $s.CreationTime; readStarted = $readStarted}
    })
    [Console]::WriteLine((ConvertTo-Json -InputObject $rows -Compress))
} catch {
    if (AccessDenied $_) { exit 5 }
    $reason = [string]$_.Exception.NativeErrorCode
    if (-not $reason) { $reason = [string]$_.CategoryInfo.Category }
    [Console]::WriteLine((ConvertTo-Json -InputObject @{listError = $reason} -Compress))
    exit 1
}
$runtimes = @{}
# Owning processes whose immediate parent should be described next.
$parentIds = New-Object 'System.Collections.Generic.HashSet[int]'
function ReadOwners($ids, $launch) {
    if ($launch) {
        $properties = 'ProcessId','Name','CreationDate','CommandLine'
        # Restrict the provider query by the previously observed name as well as PID.
        $filter = ($ids | ForEach-Object { "(ProcessId = $_ AND Name = '$($runtimes[[int]$_].name)')" }) -join ' OR '
    } else {
        $properties = 'ProcessId','ParentProcessId','Name','CreationDate','ExecutablePath'
        $filter = ($ids | ForEach-Object { "ProcessId = $_" }) -join ' OR '
    }
    $processes = @(Get-CimInstance -ClassName Win32_Process -Filter $filter -Property $properties)
    foreach ($p in $processes) {
        if ($launch) {
            $detail = $runtimes[[int]$p.ProcessId]
            if (!$detail -or $detail.name -ne $p.Name -or $detail.started -ne (UtcTicks $p.CreationDate) -or !$p.CommandLine) { continue }
            $detail.line = $p.CommandLine
        } else {
            $detail = @{pid = $p.ProcessId; parent = $p.ParentProcessId; name = $p.Name; exe = $p.ExecutablePath; started = UtcTicks $p.CreationDate}
            if ($detail.started -gt 0 -and $p.Name -match '^(node|javaw?|pythonw?(3(\.[0-9]+)?)?)\.exe$') {
                $runtimes[[int]$p.ProcessId] = $detail
            }
            if ($p.ParentProcessId -gt 0) { [void]$parentIds.Add([int]$p.ParentProcessId) }
        }
        [Console]::WriteLine((ConvertTo-Json -InputObject $detail -Compress))
    }
}
function ReadBatches($ids, $launch) {
    for ($i = 0; $i -lt $ids.Count; $i += 32) {
        $end = [Math]::Min($i + 31, $ids.Count - 1)
        $batch = @($ids[$i..$end])
        try {
            ReadOwners $batch $launch
        } catch {
            if ($batch.Count -eq 1) {
                if (!$launch) {
                    [Console]::WriteLine((ConvertTo-Json -InputObject @{pid = $batch[0]; denied = AccessDenied $_} -Compress))
                }
                continue
            }
            foreach ($idToRead in $batch) {
                try { ReadOwners $idToRead $launch }
                catch {
                    if (!$launch) {
                        [Console]::WriteLine((ConvertTo-Json -InputObject @{pid = $idToRead; denied = AccessDenied $_} -Compress))
                    }
                }
            }
        }
    }
}
$owners = @($sockets | Select-Object -ExpandProperty OwningProcess -Unique)
ReadBatches $owners $false
# Describe the immediate parent of each owner so the UI can answer "who started
# this process". Emitted after identities so a failure here never hides one.
function ReadParents($ids) {
    $list = @($ids)
    if ($list.Count -eq 0) { return }
    $properties = 'ProcessId','Name','CreationDate','CommandLine'
    for ($i = 0; $i -lt $list.Count; $i += 32) {
        $end = [Math]::Min($i + 31, $list.Count - 1)
        $batch = @($list[$i..$end])
        $filter = ($batch | ForEach-Object { "ProcessId = $_" }) -join ' OR '
        try {
            $processes = @(Get-CimInstance -ClassName Win32_Process -Filter $filter -Property $properties)
            foreach ($p in $processes) {
                [Console]::WriteLine((ConvertTo-Json -InputObject @{parentRecord = $true; pid = $p.ProcessId; name = $p.Name; line = $p.CommandLine; started = UtcTicks $p.CreationDate} -Compress))
            }
        } catch {
            foreach ($idToRead in $batch) {
                try {
                    $processes = @(Get-CimInstance -ClassName Win32_Process -Filter "ProcessId = $idToRead" -Property $properties)
                    foreach ($p in $processes) {
                        [Console]::WriteLine((ConvertTo-Json -InputObject @{parentRecord = $true; pid = $p.ProcessId; name = $p.Name; line = $p.CommandLine; started = UtcTicks $p.CreationDate} -Compress))
                    }
                } catch {}
            }
        }
    }
}
ReadParents @($parentIds)
# Emit all basic identities before optional launch details. A denial, timeout
# or process exit during this pass leaves the previous identity intact.
ReadBatches @($runtimes.Keys) $true`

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
	return parseWindowsQuery(output, port, windowsVerifiedLaunch, windowsVerifiedLocalFile)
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
