← Back to [README](../README.md) · **English** · [简体中文](guide.zh-CN.md)

# PortPeek User Guide

## Choose a language

PortPeek supports English and Simplified Chinese in the desktop apps, terminal list, and query results.

- **Mac** — Click the gear in the main window or menu bar preview, or press `⌘,`. Under **Language / 语言**, select **English** or **简体中文**, then restart PortPeek from the settings window. To use your Mac’s preferred language again, select the system option and restart.
- **Windows** — Open **Settings** from the main window or tray context menu, choose **Language / 语言**, save, and restart PortPeek. The default follows Windows. Setting `$env:PORTPEEK_LANG = 'en'` in PowerShell overrides your saved choice for that launch.
- **Terminal** — On macOS and Linux the default comes from `LC_ALL`, `LC_MESSAGES`, then `LANG`. Windows uses your display language. Set `PORTPEEK_LANG` to `en` or `zh-CN` to override the default. For example, `PORTPEEK_LANG=en portpeek 3000` runs a single lookup in English on macOS or Linux.

---

## Follow Ports & Project Directories

Pin the ports and folders you work with every day so they stay at the top of your list even when processes restart or switch ports.

- **Follow from a row (Mac)**: Right-click a project in the main window or menu bar preview and choose **Follow this directory** to follow `studio/shop`, or **Follow port 3000**. If a row has multiple ports, pick a specific one from the **Follow port** submenu. After a refresh, the Followed view shows whichever process or project is currently listening on that port.
- **Follow on Windows**: Type a port number in **Watchlist** and click **Follow port**, or choose **Follow directory…** to add a folder. To remove a target, select it and click **Unfollow**. You can also follow directories from the context menu in **All listeners**.
- **Manage followed items (Mac)**: Select **Followed** in the main window toolbar. Type a port number and press Enter to follow it even while it is idle. Click **Add directory…** to pick a folder, or click **×** next to an entry to remove it. Ports and directories are saved separately—a listener appears if it matches either one.
- To **follow a parent folder** such as `work/studio`, open the **Followed** tab on Mac. On Windows, click **Follow directory…** in the main window. Once you have added a folder, the button reads **Followed directories**. Projects in that folder or its descendants appear first in the main window and menu bar or tray preview, even if their ports change. You can follow a parent folder and an individual subproject independently. Removing the child keeps the parent active. PortPeek saves your selections across launches.
- **Refresh & search behavior**: Followed status updates whenever the port list refreshes. Searching still covers projects outside followed folders, applications, and forwarders—so if a different project takes port `3000`, you can still find it. If a followed folder shows no visible listeners, a service may still be running inside a container without a host listener.

---

## Desktop search and shortcuts

- Search for `80` in the Mac window, menu bar or Windows All Listeners view. Port `80` appears first, followed by partial ports such as `8080`, project names, then processes, PIDs, addresses and paths. Clear the search to restore normal grouping. Windows keeps the selected category. Select All to search across categories.
- Right-click to copy an address, port or available PID. For multiple listeners choose the endpoint submenu first. Loopback and wildcard listeners offer an HTTP browser shortcut. Wildcards use the local loopback address. Use this only for known HTTP services. PortPeek does not probe protocols.
- Right-click a project directory to open it in Terminal on Mac or Command Prompt on Windows. Installed VS Code, Cursor and IntelliJ IDEA appear when detected. Windows requires a local drive path and an App Paths registration for editors.
- On Mac, a check indicates a matching listener, a minus indicates no listener or directory match, and a question mark means the status is unknown. The menu bar lists idle followed ports.
- The update time reflects the last successful query. A failed refresh leaves the previous results and their timestamp intact.

---

## Mac Desktop App

### Install & Launch

1. Download `PortPeek_<version>_macOS_universal.zip` from [GitHub Releases](https://github.com/gosple/portpeek/releases).
2. Extract the archive, drag **PortPeek.app** into **Applications**, and double-click to launch.
3. A monochrome icon with a colon between two brackets appears in the macOS menu bar.
4. If PortPeek is already running, opening the app again brings back its main window. Each Mac user has one running copy of the desktop app.

The app bundle includes the query helper and runs natively on Apple silicon and Intel Macs with **macOS 13 or later**. To check your installed version, click the gear in the main window or menu bar preview. The version appears at the bottom of settings; **About PortPeek** there (also in the app menu) opens a small window with the version, project links, and the MIT license.

### Features & Controls

- **Menu bar preview**: Click the menu bar icon and type a port, project name, path, or process name to filter the preview. The footer shows how many listeners match. Followed matches appear first. Click a row to inspect its full path and evidence, copy the path, or reveal it in Finder when a file location is available. Click the icon again, press `Esc`, or click outside to dismiss.
- **App & category icons**: Both lists show the Finder icon of the Mac app that owns a listening process. Port forwarders show the forwarding tool’s icon with the backend project marked as unknown. When no app bundle applies, PortPeek displays a project, forwarder, or process icon.
- **Filter tabs & search**: The main window toolbar lets you choose **All**, **Followed**, **Projects & directories**, **Mac apps**, or **Other processes**. In narrow windows these filters appear in a menu beside the search field. Press `⌘F` to search across all listeners. Port numbers line up in their own column on the right.
- In the main window and menu bar preview, listeners attributed to the same full directory path share one row. When a parent and its descendants appear in the same list or menu section, the parent comes first and its descendants follow together. Each row counts only its own listeners. Searching can show a child by itself. Folders with the same name in different locations also stay separate. The same Mac app still groups its listeners together. Select a group, then choose a listening address at the bottom of the main window to inspect its port, process, PID, and evidence.
- **Refresh**: Click the refresh button in the top-right corner or press `⌘R`.
- **Appearance**: The main window and menu bar preview share one theme setting (System by default). Click the gear icon in either window or press `⌘,` to switch between **System**, **Light**, and **Dark**. Your choice is saved.
- **Dock and windows** — PortPeek runs with its Dock icon hidden by default. After closing the main window, click the menu bar icon and choose **Open main window** or **Quit PortPeek**. To show the Dock icon, turn on **Show in Dock** in settings. This takes effect immediately and is saved for the next launch. Clicking the Dock icon brings the main window forward. Clicking it again while the window is frontmost hides it.

---

## Windows Desktop App

### Install & Launch

1. Download `PortPeek_<version>_windows_desktop_amd64.zip` (64-bit Intel/AMD) or `PortPeek_<version>_windows_desktop_arm64.zip` (Windows ARM) from [GitHub Releases](https://github.com/gosple/portpeek/releases).
2. Extract the ZIP into a folder and double-click **PortPeek.exe**.
   The main window title bar shows the installed version.
3. The main window opens on **Watchlist**. Add a TCP port or project folder. You can follow a port before starting its service.

### Features & Controls

- **Watchlist**: A port stays on the list while idle. When a TCP listener appears, its process and PID are shown. A folder lists the listeners that can be attributed to it. A folder can show **No match** while a service is active inside a container or when project evidence is missing. A failed read shows **Unknown** and the time of the last successful snapshot.
- The **tray panel** opens from the icon next to the clock (or in the **^** overflow menu). Switch between **All watches**, **Watched ports**, and **Watched folders**, or click refresh to check the current state. Select a row to open its details in the main window. The footer and the right-click menu both offer **Open main window**, **Settings**, and **Quit**. Double-clicking the tray icon also opens the main window. Click the icon again, press `Esc`, or click outside to dismiss the panel.
- **All listeners** groups results into **Directories**, **Applications**, and **Other processes**. Directories are grouped by full path. A frontend and a backend attributed to the same folder share one row. Select it to see the address, port, process name and PID for each listener. When both appear in the results, a parent directory is immediately followed by its visible descendants. Each row keeps its own count, and folders with the same name in different locations stay separate. A Java service with only a known runtime appears under Other processes by PID. Applications are grouped by executable path and can include verified bundled helpers. Node.js, Java, and Python have built-in icons. A folder containing different runtimes uses a folder icon. Other applications can show the icon from their local executable. Press `Ctrl+F` to search all categories by port, address, process name, PID, or path. Right-click a group to follow an individual port.
- **Automatic refresh** defaults to once a minute. In **Settings**, choose 5, 10, or 30 seconds, 1 or 5 minutes, or manual refresh only. Saving applies the change immediately. Existing installations keep their saved interval. With automatic refresh enabled, watched targets continue updating while the main window is hidden. The main window and tray both have a refresh button.
- In the **Interface** section of **Settings**, choose system, light, or dark appearance. Language changes take effect at the next launch.
- **About PortPeek**: Choose **About PortPeek** from the tray menu, or click the **About PortPeek** button at the bottom of **Settings**, to see the installed version, project links, and the MIT license.
- **Hide & quit**: Clicking the window’s **×** button hides the window while keeping the tray icon running. To quit completely, right-click the tray icon and select **Quit PortPeek**.
- **How Windows detection works**: The desktop app uses native Windows APIs without starting PowerShell. When only the binary location can be confirmed, details label it **Executable file**. A relative script name or application install directory alone is never treated as proof of a source project.
- **Who launched it**: On Windows, select a row and open **Show evidence** to see the listener's **Started** time and **Launched by** line—the immediate parent's process name, PID and command line (for example `powershell -File start-backend.ps1`). The parent is shown only when its creation time predates the listener, so a reused PID is never mistaken for the launcher; when the command line is unavailable, only the name and PID appear.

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

- **macOS** uses the built-in `lsof` to list listeners. PortPeek checks working directories, absolute Node/Python script paths, Java JARs and system-reported `.app` bundles or executables. Standard users may not see services owned by other users.
- **Linux (`/proc/net/tcp` & `tcp6`)**: Reads sockets in the current network namespace and resolves the owning process and working directory. When the process shares the same mount view and root directory, PortPeek also verifies absolute launch paths. Cross-user permission limits may expose only addresses and ports.
- **Windows** reads the IPv4 and IPv6 listener tables with `GetExtendedTcpTable` and looks up each owning process by PID. If the process exits or access is denied, the port and PID remain visible. PortPeek checks absolute local Node/Python script paths and Java launch files specified with `-jar`. It reads a process's working directory only for a relative JAR path, after checking the PID and creation time. If the JAR cannot be verified, search **All listeners** by port or PID. It also reads the owner's immediate parent and shows **Who launched it** (parent name, PID and command line) plus the process start time under **Show evidence**.
  For a Vite dev server, PortPeek can show the folder containing `package.json` as the likely project when that file declares Vite, the local Vite launcher can be verified, and the command uses the default root. The path identifies where the project installed Vite. If the command specifies a root or config file, or runs Vite from a shared package cache, the project remains unknown from this evidence.
- **Relative Java JARs on Windows and macOS** are resolved using the Java process's current working directory. For example, running `java -jar backend/target/app.jar` from the repository root lets PortPeek find `backend/pom.xml` before the repository's `.git` marker. Paths can include `./` and subdirectories. PortPeek skips relative JAR paths containing `..` and, on Windows, paths through symbolic links or junctions. A process that changes its working directory after launch may report a different directory.
- **Shared monorepos**: When evidence only reaches a repository root shared by multiple apps, PortPeek explicitly marks the specific subproject as unknown.
- **Containers & port forwarders**: When only a host port-forwarding process is visible, the backend project inside the container stays unknown. Port forwarding handled purely by OS networking rules may leave no host listener at all.
