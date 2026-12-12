<div align="center">

<img src="docs/icon.png" width="96" alt="PortPeek icon" />

<h1>PortPeek</h1>

<p><strong>Port 3000 is taken — trace local listening TCP ports back to the exact project directory.</strong></p>

<p>
  <strong>English</strong> ·
  <a href="README.zh-CN.md">简体中文</a> ·
  <a href="docs/guide.md">User Guide</a>
</p>

<p>
  <a href="https://github.com/gosple/portpeek/releases"><img src="https://img.shields.io/github/v/release/gosple/portpeek?display_name=tag&label=release" alt="GitHub Release" /></a>
  <img src="https://img.shields.io/badge/Go-1.26%2B-00ADD8?logo=go&logoColor=white" alt="Go 1.26+" />
  <img src="https://img.shields.io/badge/platforms-macOS%20%7C%20Windows%20%7C%20Linux-555" alt="Platforms: macOS, Windows, Linux" />
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue.svg" alt="MIT License" /></a>
</p>

</div>

---

<p align="center">
  <img src="docs/portpeek-demo.gif" alt="PortPeek on Mac lists studio/shop (ports 3000 and 5173) and agency/shop (port 3001) separately. Searching for 3000 finds studio/shop in both the main window and the menu bar." width="760" />
  <br />
  <sub>Two project folders are named <code>shop</code>. Searching for <code>3000</code> shows that <code>studio/shop</code> is using the port. Select <code>5173</code> to inspect the other process in that folder.</sub>
</p>

## Why PortPeek?

When you run `agency/shop` and `studio/shop` at the same time, standard port tools only tell you `node` (PID `8421`) is listening on `:3000`. PortPeek bridges the gap between raw sockets and your source tree—without touching or killing anything automatically.

| | `lsof` / `netstat` | **PortPeek** |
| --- | --- | --- |
| **What you see** | `node`, `PID`, raw address | **Project folder** + port + process + PID |
| **Same-named repos** | Indistinguishable `node` processes | Disambiguates with parent folder (e.g. `studio/shop` vs `agency/shop`) |
| **Why it matched** | None | **Verifiable evidence** (working directory, `package.json`, verified script or JAR path) |
| **Safety** | Manual inspection | **100% read-only** — inspects sockets without modifying or killing processes |
| **Form factor** | Platform-specific CLI flags | **macOS Menu Bar App**, **Windows Tray App**, **Cross-platform TUI & CLI** |

### Highlights

- **Ranked desktop search and shortcuts**: Search for `80` to see port `80` before `8080`. Right-click to copy an address, port or PID, or open a project in a terminal or editor.
- **Project-aware resolution**: Maps listening TCP sockets to working directories, absolute Node/Python script paths, Java JARs, or `.app` bundles.
- **Launcher attribution (Windows)**: Walks back to the immediate parent that started the listener and shows its name, PID, command line (such as `powershell -File start-backend.ps1`) and start time—so "who launched this?" no longer needs manual digging.
- **Evidence-first & honest boundaries**: Every match explains *why* it matched. When clues stop at a shared monorepo root or a container forwarder, PortPeek explicitly marks the subproject or backend as unknown instead of guessing.
- **Read-only by design**: Safe to run anytime—queries never terminate processes or alter network state.
- **Follow ports & directories**: Pin frequently used ports or parent folders (like `work/studio`) so active services stay at the top of your Mac menu bar or Windows tray preview.
- **Native desktop + TUI + CLI**: Native Swift/AppKit app on macOS, native Win32 desktop/tray app on Windows, and a Bubble Tea TUI + script-friendly CLI across macOS, Windows, and Linux.

---

## Installation

### Desktop Apps & Prebuilt Binaries

**[Download the latest build from GitHub Releases →](https://github.com/gosple/portpeek/releases)**

All release archives are self-contained—no Go, Python, or Node runtime required.

| Platform | Variant | Archive |
| --- | --- | --- |
| **macOS** (13+, Apple silicon & Intel) | Desktop App (Menu Bar + Main Window) | `PortPeek_<version>_macOS_universal.zip` |
| **Windows** (64-bit Intel / AMD) | Desktop App (Tray + Main Window) | `PortPeek_<version>_windows_desktop_amd64.zip` |
| **Windows** (ARM64) | Desktop App (Tray + Main Window) | `PortPeek_<version>_windows_desktop_arm64.zip` |
| **macOS** (`arm64` / `amd64`) | Terminal TUI & CLI | `portpeek_<version>_macos_<arch>.tar.gz` |
| **Windows** (`amd64` / `arm64`) | Terminal TUI & CLI | `portpeek_<version>_windows_<arch>.zip` |
| **Linux** (`amd64` / `arm64`) | Terminal TUI & CLI | `portpeek_<version>_linux_<arch>.tar.gz` |

> Tip: Place the `portpeek` binary in a directory on your `PATH` to run it from any workspace.

### Install CLI with Go

Requires **Go 1.26 or later**:

```bash
go install github.com/gosple/portpeek@latest
```

---

## Quick Start

### 1. Desktop (Mac Menu Bar & Windows Tray)

- **macOS**: Drag `PortPeek.app` into **Applications**, launch it, and click the menu bar icon to preview listeners or press `⌘R` to refresh. Right-click any row to follow its directory or port.
- **Windows**: Run `PortPeek.exe` and add a TCP port or project folder to **Watchlist**. Click the tray icon to see which targets have listeners and who owns them. Double-click to open the main window, or search **All listeners** for another port.

PortPeek supports English and Simplified Chinese. The desktop apps follow your display language by default. On Mac, click the gear icon or press `⌘,`, choose **English** or **简体中文** under **Language / 语言**, and restart PortPeek to apply your choice.

### 2. Terminal TUI (`portpeek`)

Run `portpeek` in an interactive terminal to open the sorted Bubble Tea list:

| Key | Action |
| --- | --- |
| `↑` / `↓` or `j` / `k` | Navigate list or scroll details |
| `PgUp` / `PgDn` | Page up / down |
| `Enter` | Inspect full path & evidence |
| `r` | Refresh listeners |
| `Esc` / `q` | Back / Quit |

### 3. Single-Port Lookup & Scripts (`portpeek 3000`)

```bash
portpeek 3000
```

```text
127.0.0.1:3000   TCP listening   node (PID 8421)
  Likely project directory  /Users/me/work/studio/shop
  Working directory  /Users/me/work/studio/shop
  Evidence  /Users/me/work/studio/shop: contains package.json.
  If several apps share this directory, the specific subproject is unknown.
```

When piped or redirected, `portpeek` prints a single snapshot and exits (`0` on success including empty results, `1` on lookup failure, `2` on invalid arguments).

Set `PORTPEEK_LANG` to `en` or `zh-CN` to choose a language for the terminal. For example, run `PORTPEEK_LANG=en portpeek 3000` on macOS or Linux.

For complete desktop workflows, theme settings, following parent folders, and keybindings, see the **[User Guide](docs/guide.md)**.

---

## How It Works

| Platform | Inspection Mechanism |
| --- | --- |
| **macOS** | Uses the built-in `lsof` to list listeners and checks working directories, absolute Node/Python script paths, Java JARs, app bundles and executables. Relative JAR paths resolve against the Java process's working directory. |
| **Linux** | `/proc/net/tcp` & `tcp6` — resolves socket-holding PIDs and working directories in the current network namespace, verifying absolute launch files when mount views match. |
| **Windows** | Reads listeners and owners through native Windows APIs without starting PowerShell. PortPeek checks executables, absolute local Node/Python script paths and Java JARs. For a relative path such as `java -jar target\app.jar`, it checks the process identity before reading that process's working directory. It also reads the owner's immediate parent so the detail shows who launched it (parent name, PID and command line) plus the process start time. |

<details>
<summary><strong>Honest boundaries &amp; known limitations</strong></summary>

- **Shared monorepos**: If evidence only identifies a repository root shared by multiple apps, PortPeek explicitly marks the specific subproject as unknown.
- **Containers & port forwarders**: If only a host forwarder is visible, the backend project inside the container stays unknown. Forwarding handled purely by OS network rules may have no host listener.
- **Cross-user permissions**: Standard user accounts may not see full process details (or services on macOS) owned by other users.

</details>

---

## Build from Source

Requires **Go 1.26+** (and Xcode Command Line Tools on macOS to build `PortPeek.app`).

```bash
# Run tests and build the CLI/TUI binary for your current platform
go test ./...
go build .

# Package CLI archives + SHA256SUMS for macOS, Linux, and Windows (dist/)
./scripts/package.sh

# Build universal PortPeek.app and macOS distribution ZIP (run on macOS)
./scripts/package-macos-app.sh

# Cross-compile Windows desktop ZIPs with native icons (run on macOS or Linux)
./scripts/package-windows-app.sh
```

---

## Roadmap

- [ ] Package manager distribution via Homebrew, Scoop, and Winget
- [ ] GitHub Actions CI & automated multi-platform releases
- [ ] Additional runtime & framework project heuristics

---

## Contributing & License

Issues, bug reports, and pull requests are welcome at [github.com/gosple/portpeek/issues](https://github.com/gosple/portpeek/issues).

PortPeek is open-source software licensed under the [MIT License](LICENSE).
