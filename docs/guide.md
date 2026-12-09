← Back to [README](../README.md) · **English** · [简体中文](guide.zh-CN.md)

# PortPeek User Guide

## Choose a language

PortPeek supports English and Simplified Chinese in the desktop apps, terminal list, and query results.

- **Mac** — Click the gear in the main window or menu bar preview, or press `⌘,`. Under **Language / 语言**, select **English** or **简体中文**, then restart PortPeek from the settings window. To use your Mac’s preferred language again, select the system option and restart.
- **Windows** — PortPeek follows your Windows display language. To open it in English for one PowerShell session, quit it from the tray, then run `$env:PORTPEEK_LANG = 'en'` and `.\PortPeek.exe` in the app folder.
- **Terminal** — On macOS and Linux the default comes from `LC_ALL`, `LC_MESSAGES`, then `LANG`. Windows uses your display language. Set `PORTPEEK_LANG` to `en` or `zh-CN` to override the default. For example, `PORTPEEK_LANG=en portpeek 3000` runs a single lookup in English on macOS or Linux.

---

## Follow Ports & Project Directories

Pin the ports and folders you work with every day so they stay at the top of your list even when processes restart or switch ports.

- **Follow from a row (Mac)**: Right-click a project in the main window or menu bar preview and choose **Follow this directory** to follow `studio/shop`, or **Follow port 3000**. If a row has multiple ports, pick a specific one from the **Follow port** submenu. After a refresh, the Followed view shows whichever process or project is currently listening on that port.
- **Follow from a row (Windows)**: Right-click a project row and choose **Follow this directory** or **Unfollow this directory**.
- **Manage followed items (Mac)**: Select **Followed** in the main window toolbar. Type a port number and press Enter to follow it even while it is idle. Click **Add directory…** to pick a folder, or click **×** next to an entry to remove it. Ports and directories are saved separately—a listener appears if it matches either one.
- To **follow a parent folder** such as `work/studio`, open the **Followed** tab on Mac. On Windows, click **Follow directory…** in the main window. Once you have added a folder, the button reads **Followed directories**. Projects in that folder or its descendants appear first in the main window and menu bar or tray preview, even if their ports change. You can follow a parent folder and an individual subproject independently. Removing the child keeps the parent active. PortPeek saves your selections across launches.
- **Refresh & search behavior**: Followed status updates whenever the port list refreshes. Searching still covers projects outside followed folders, applications, and forwarders—so if a different project takes port `3000`, you can still find it. If a followed folder shows no visible listeners, a service may still be running inside a container without a host listener.

---

## Mac Desktop App

### Install & Launch

1. Download `PortPeek_<version>_macOS_universal.zip` from [GitHub Releases](https://github.com/gosple/portpeek/releases).
2. Extract the archive, drag **PortPeek.app** into **Applications**, and double-click to launch.
3. A monochrome icon with a colon between two brackets appears in the macOS menu bar.
4. If PortPeek is already running, opening the app again brings back its main window. Each Mac user has one running copy of the desktop app.

The app bundle includes the query helper and runs natively on Apple silicon and Intel Macs with **macOS 13 or later**. To check your installed version, click the gear in the main window or menu bar preview. The version appears at the bottom of settings.

### Features & Controls

- **Menu bar preview**: Click the menu bar icon and type a port, project name, path, or process name to filter the preview. The footer shows how many listeners match. Followed matches appear first. Click a row to inspect its full path and evidence, copy the path, or reveal it in Finder when a file location is available. Click the icon again, press `Esc`, or click outside to dismiss.
- **App & category icons**: Both lists show the Finder icon of the Mac app that owns a listening process. Port forwarders show the forwarding tool’s icon with the backend project marked as unknown. When no app bundle applies, PortPeek displays a project, forwarder, or process icon.
- **Filter tabs & search**: The main window toolbar lets you choose **All**, **Followed**, **Projects & directories**, **Mac apps**, or **Other processes**. In narrow windows these filters appear in a menu beside the search field. Press `⌘F` to search across all listeners. Port numbers line up in their own column on the right.
- **App grouping**: Listeners belonging to the same Mac app are grouped in both the main window and menu bar preview. Select a group and click a listening address at the bottom of the window to inspect that specific listener’s port, process, PID, and evidence. Projects with identical names in different paths stay separate.
- **Refresh**: Click the refresh button in the top-right corner or press `⌘R`.
- **Appearance**: The main window and menu bar preview share one theme setting (System by default). Click the gear icon in either window or press `⌘,` to switch between **System**, **Light**, and **Dark**. Your choice is saved.
- **Dock and windows** — PortPeek runs with its Dock icon hidden by default. After closing the main window, click the menu bar icon and choose **Open main window** or **Quit PortPeek**. To show the Dock icon, turn on **Show in Dock** in settings. This takes effect immediately and is saved for the next launch. Clicking the Dock icon brings the main window forward. Clicking it again while the window is frontmost hides it.

---

## Windows Desktop App

### Install & Launch

1. Download `PortPeek_<version>_windows_desktop_amd64.zip` (64-bit Intel/AMD) or `PortPeek_<version>_windows_desktop_arm64.zip` (Windows ARM) from [GitHub Releases](https://github.com/gosple/portpeek/releases).
2. Extract the ZIP into a folder and double-click **PortPeek.exe**.
   The main window title bar shows the installed version.
3. The main window lists each project or source alongside its ports; select a row to check the listening address, process, and PID.

### Features & Controls

- **System tray preview**: Click the icon with the ice-blue colon in the taskbar notification area (check the **^** overflow menu next to the clock if hidden) to preview up to 10 listeners. Starred (`★`) followed items appear first, followed by other entries with project directory clues. Click the icon again, click outside, or press `Esc` to close.
- **Inspect & copy**: Click any entry in the tray preview to open its full path and evidence in the main window, and click **Copy path** if needed. Click **Open full port list** to view, search, or refresh all listeners.
- **Hide & quit**: Clicking the window’s **×** button hides the window while keeping the tray icon running. To quit completely, right-click the tray icon and select **Quit PortPeek**.
- **How Windows detection works**: The desktop app queries the local machine via built-in Windows PowerShell. When only the binary location can be confirmed, details label it **Executable file**. A relative script name or application install directory alone is never treated as proof of a source project.

---

## Terminal TUI, CLI & Exit Codes

### Interactive TUI (`portpeek`)

Running `portpeek` in an interactive terminal launches a full-screen Bubble Tea list sorted by port number.

| Key | Action |
| --- | --- |
| `↑` / `↓` or `j` / `k` | Move selection / scroll details |
| `PgUp` / `PgDn` | Page up / page down |
| `Home` / `End` | Jump to top / bottom |
| `Enter` | Open full path & evidence details |
| `Esc` | Return to list (or quit from list) |
| `r` | Refresh listeners |
| `q` or `Ctrl+C` | Quit |

### Non-Interactive CLI & Scripts

- `portpeek` piped or redirected to a file: prints one full snapshot of all visible listeners and exits.
- `portpeek <port>`: queries a single TCP port (`1`–`65535`), e.g. `portpeek 3000`. Multiple listeners on the same port are printed sequentially.
- `portpeek --version`: prints the installed version.
- `portpeek -h` / `portpeek --help`: prints usage help.

### Exit Codes

| Code | Meaning |
| --- | --- |
| `0` | Query succeeded (including empty results: no visible listeners found at that moment) |
| `1` | Failed to read the system listener table or render output |
| `2` | Invalid arguments (for example, a port outside `1`–`65535`) |

---

## Evidence Boundaries & Known Limitations

PortPeek never guesses when evidence is ambiguous:

- **macOS (`lsof`)**: Enumerates listeners via built-in `lsof`, checking working directories, absolute launch paths for Node/Python scripts or Java JARs, and system-reported `.app` bundles or executables. Standard users may not see services owned by other users.
- **Linux (`/proc/net/tcp` & `tcp6`)**: Reads sockets in the current network namespace and resolves the owning process and working directory. When the process shares the same mount view and root directory, PortPeek also verifies absolute launch paths. Cross-user permission limits may expose only addresses and ports.
- **Windows (PowerShell)**: Queries listening sockets and process metadata via built-in Windows PowerShell. For Node or Python scripts, PortPeek reports the script directory only when an absolute local path can be verified; relative script names leave the project unknown. Verified executable paths appear in details.
- **Shared monorepos**: When evidence only reaches a repository root shared by multiple apps, PortPeek explicitly marks the specific subproject as unknown.
- **Containers & port forwarders**: When only a host port-forwarding process is visible, the backend project inside the container stays unknown. Port forwarding handled purely by OS networking rules may leave no host listener at all.
