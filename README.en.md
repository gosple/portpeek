# PortPeek

[简体中文](README.md) | **English**

**Port 3000 is taken. Which copy of my project is running?** PortPeek looks up the local process listening on a TCP port and shows the project directory it can trace that process to.

![Searching for port 3000 in PortPeek on Mac shows that studio/shop is listening](docs/portpeek-demo.gif)

Say you have both `agency/shop` and `studio/shop` open. Both dev servers show up as `node`. The desktop app lists each project next to its ports and adds the parent directory when names match. Search for `3000` to see which copy is running, or run `portpeek 3000` in a terminal.

Open a result to see the full path and how PortPeek found it, such as the process’s working directory and a nearby `package.json`. If the evidence only points to a shared repository, PortPeek marks the subproject as unknown. If it only identifies a port forwarder, it marks the backend as unknown.

You can preview listeners from the Mac menu bar or Windows system tray. The terminal version runs on macOS, Windows, and Linux. All queries are read-only. The app and terminal output use Chinese, so the instructions below include the labels you’ll see on screen.

## Follow ports and project directories

On Mac, right-click a project in the main window or menu bar preview. Choose **关注此目录** (Follow this directory) to follow `studio/shop`, or **关注端口 3000** to follow port 3000. If the row lists several ports, pick one from the **关注端口** submenu. After a refresh, the Followed view shows whichever process or project now listens on that port. On Windows, right-click a project row and choose **关注此目录** to follow its directory or **取消关注此目录** to remove it.

In the Mac main window, click **关注** (Followed) next to **全部** (All) to manage your ports and directories. Type a port number and press Enter to follow it even while it’s idle. Click **添加目录…** (Add directory) to choose a folder, or the **×** beside an entry to remove it. Ports and directories are saved separately. A listener appears if it matches either one.

To follow several projects together, add their parent folder, such as `work/studio`. On Windows, open **关注目录** (Followed directories) in the main window. Projects that PortPeek can trace to that folder or one of its descendants appear first in the main window and the menu bar or tray preview, even if their ports change. You can follow both a parent folder and an individual project. Removing the child entry leaves the parent active. The app remembers your choices the next time you open it.

Followed entries update when you refresh the port list. Search still covers projects in other directories, applications, and forwarders, so you can find a new occupant of port 3000. A project can be running even when its folder has no visible listeners, for example when a service listens only inside a container.

## Windows desktop app

For a 64-bit Intel or AMD PC, choose `PortPeek_0.4.0_windows_desktop_amd64.zip`. For a Windows ARM PC, choose `PortPeek_0.4.0_windows_desktop_arm64.zip`. Extract the ZIP into a folder and double-click **PortPeek.exe**. The main window shows each project or source alongside its ports. Select a row to inspect the listening address, process, and PID.

- Click the blue **P** with the network jack in the system tray to preview up to ten listeners. Starred (★) entries come first, followed by other entries with project directory information. Click the icon again, click outside the preview, or press Esc to close it. If the icon is hidden, click the **^** next to the clock.
- Click a preview entry to see its full path and supporting evidence in the main window. Click **复制路径** (Copy path) to copy the path. Select **打开完整端口列表** (Open full port list) to browse, search, or refresh all entries.
- Click the window’s **×** to hide it and keep the tray icon available. To quit, right-click the tray icon and select **退出 PortPeek** (Quit PortPeek).

The desktop app uses the built-in Windows PowerShell to query the local machine. When it can only verify the executable’s location, the details label it **程序文件** (Executable file). A relative script name or an installation directory alone cannot identify the source project.

## Mac desktop app

Extract `PortPeek_0.4.0_macOS_universal.zip`, drag **PortPeek.app** into Applications, and double-click it. A monochrome network jack icon appears in the menu bar.

- Click the menu bar icon to preview ports. The preview shows the same blue **P** icon as the Dock, the name **PortPeek**, and matching **已关注** (Followed) entries first. Click a row to inspect its full path and supporting evidence. When a file location is available, you can copy the path or reveal it in Finder. Click the icon again, press Esc, or click outside to close the preview.
- Both lists show the Finder icon of the Mac app that owns a listening process. A port forwarder gets its own tool’s icon, with its backend project marked as unknown. When PortPeek can’t identify an app bundle, it uses a project, forwarder, or process icon.
- The main window has filters for **全部** (All), **关注** (Followed), **项目与目录** (Projects and directories), **Mac 应用** (Mac apps), and **其他进程** (Other processes). Searching for a port, process, or path checks all entries.
- Both lists group listeners belonging to the same Mac app. Select a group, then click a listening address at the bottom of the window to inspect that listener’s port, process, PID, and evidence. Projects with the same name and different paths have separate entries.
- Click the refresh icon at the top right or press `⌘R` to run the query again.
- The main window and menu bar preview share an appearance setting and follow the system by default. Click the gear in either window or press `⌘,` to choose **跟随系统** (System), **浅色** (Light), or **深色** (Dark). The app remembers your choice.
- Click the red close button to hide the window and keep the menu bar icon available. Click the Dock icon to bring the main window back, or click it while the window is in front to hide it. Press `⌘Q` to quit.

The app bundle includes the query tool and runs on Apple silicon and Intel Macs with macOS 13 or later.

## Terminal version

Choose the archive for your operating system and processor. Extract it, open a terminal in the extracted folder, and run the command shown below. Each archive contains a standalone executable. You can run it without installing Go, Python, or Node.

| Platform | Archive | Command |
| --- | --- | --- |
| Mac, Apple silicon | `portpeek_0.4.0_macos_arm64.tar.gz` | `./portpeek` |
| Mac, Intel | `portpeek_0.4.0_macos_amd64.tar.gz` | `./portpeek` |
| Windows, 64-bit Intel or AMD | `portpeek_0.4.0_windows_amd64.zip` | `.\portpeek.exe` |
| Windows, ARM64 | `portpeek_0.4.0_windows_arm64.zip` | `.\portpeek.exe` |
| Linux, 64-bit Intel or AMD | `portpeek_0.4.0_linux_amd64.tar.gz` | `./portpeek` |
| Linux, ARM64 | `portpeek_0.4.0_linux_arm64.tar.gz` | `./portpeek` |

Place the executable in a directory on your `PATH` to run `portpeek` from any project. Use `portpeek --version` to check the version.

## Browse ports

Run `portpeek` in a terminal to open the interactive Bubble Tea list. Each listener has its own row, sorted by port number. Use ↑ and ↓ to select a row, Enter to inspect the full path and evidence, and Esc to return. Press `r` to refresh or `q` to quit.

If you redirect output to a file or pipe it to another command, `portpeek` prints one snapshot of all visible listeners and exits. To look up one port from a terminal or script, run `portpeek 3000`.

## Look up a single port

```text
127.0.0.1:3000   TCP 正在监听   node（PID 8421）
  可能的项目目录  /Users/me/work/studio/shop
  进程工作目录  /Users/me/work/studio/shop
  依据  /Users/me/work/studio/shop：目录中有 package.json。
  如果多个应用共用这个目录，具体子项目未知。
```

Here, `node` is listening on port 3000. Its working directory is `/Users/me/work/studio/shop`, and the `package.json` there makes it a likely project directory. The full path tells you which copy of `shop` owns the port. If several applications share the directory, the specific subproject is still unknown. When multiple listeners use one port, PortPeek shows them individually. Once you recognize the service, you can leave it running, stop it with `Ctrl+C` in the terminal where you started it, or choose a different port for your new service.

| Platform | What PortPeek can check |
| --- | --- |
| macOS | Uses the built-in `lsof` to list listeners and checks working directories and absolute launch paths for Node or Python scripts and Java JARs. A system-reported `.app` bundle or executable can identify the application. Standard users may be unable to see other users’ services. |
| Linux | Reads `/proc/net/tcp` and `/proc/net/tcp6` in the current network namespace, then checks which process holds each socket and its working directory. When the process shares the same mount view and root directory, PortPeek can also verify an absolute launch path. Permissions may limit results for other users’ processes to addresses and ports. |
| Windows | Uses the built-in Windows PowerShell to query the listening sockets and processes. When Node or Python runs a script directly, PortPeek shows the script directory if it can verify a local absolute path. A relative script name leaves the project unknown. Verified executable paths appear in the details. |

If the evidence leads only to a shared repository, the specific subproject stays unknown. If PortPeek sees only a container port forwarder, the project inside the container also stays unknown. Some port forwarding happens through system networking rules and may have no corresponding listener on the host.

An empty result means the query succeeded and found no visible listeners at that moment. Text queries exit with `0` on success (including an empty result), `1` if the listener table cannot be read, and `2` for invalid arguments.

## Build from source

Development requires Go 1.26 or later. In the repository directory, run `go test ./...`, then `go build .` to build for your current system. On macOS or Linux, run `./scripts/package.sh` to produce the six terminal archives listed above. The archives and their `SHA256SUMS` checksum file are written to `dist/`.

To build the Mac desktop app, install Apple’s Command Line Tools and run `./scripts/package-macos-app.sh` on a Mac. The script writes a runnable `PortPeek.app` and a ZIP for distribution to `dist/`.

To cross-compile the Windows desktop app with its native icon, run `./scripts/package-windows-app.sh` on macOS or Linux. The script writes a ZIP for each architecture to `dist/`.
