<div align="center">

<img src="docs/icon.png" width="96" alt="PortPeek 图标" />

<h1>PortPeek</h1>

<p><strong>3000 端口被占了，是哪份代码在跑？从本机 TCP 监听端口反查到具体项目目录。</strong></p>

<p>
  <a href="README.md">English</a> ·
  <strong>简体中文</strong> ·
  <a href="docs/guide.zh-CN.md">详细使用指南</a>
</p>

<p>
  <a href="https://github.com/gosple/portpeek/releases"><img src="https://img.shields.io/github/v/release/gosple/portpeek?display_name=tag&label=release" alt="GitHub Release" /></a>
  <img src="https://img.shields.io/badge/Go-1.26%2B-00ADD8?logo=go&logoColor=white" alt="Go 1.26+" />
  <img src="https://img.shields.io/badge/platforms-macOS%20%7C%20Windows%20%7C%20Linux-555" alt="支持平台：macOS、Windows、Linux" />
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue.svg" alt="MIT 协议" /></a>
</p>

</div>

---

<p align="center">
  <img src="docs/portpeek-demo.zh-CN.gif" alt="Mac 版 PortPeek 将 studio/shop（端口 3000、5173）和 agency/shop（端口 3001）分成两行。主窗口和菜单栏搜索 3000 都能找到 studio/shop。" width="760" />
  <br />
  <sub>两个项目文件夹都叫 <code>shop</code>。搜 <code>3000</code> 就能看出占用端口的是 <code>studio/shop</code>。点 <code>5173</code> 还能查看同一目录下的另一个进程。</sub>
</p>

## 为什么做 PortPeek？

同时开着 `agency/shop` 和 `studio/shop` 时，传统工具只会告诉你有个 `node`（PID `8421`）占用了 `3000` 端口。PortPeek 直接帮你把监听端口对应到具体的项目目录——全程只读，不会擅自结束任何进程。

| | `lsof` / `netstat` | **PortPeek** |
| --- | --- | --- |
| **展示信息** | `node`、PID、监听地址 | **项目目录** + 端口 + 进程 + PID |
| **同名仓库区分** | 一堆无法区分的 `node` 进程 | 同名时自动补全上级目录（如 `studio/shop` vs `agency/shop`） |
| **可信依据** | 无 | **明确给出判断依据**（工作目录、`package.json`、核实后的脚本或 JAR 路径） |
| **安全性** | 需人工核对后手动操作 | **100% 只读查询**，不修改系统状态、不自动杀进程 |
| **使用形态** | 各平台参数不统一的命令行 | **Mac 菜单栏应用**、**Windows 托盘应用**、**全平台终端 TUI 与 CLI** |

### 核心特性

- **精准搜索和快捷操作**：搜 `80`，端口 `80` 排在 `8080` 前面。右键可复制监听地址、端口或 PID，也可用终端或编辑器打开项目目录。
- **直达代码项目目录**：自动关联进程工作目录、Node/Python 绝对脚本路径、Java JAR 包与 `.app` 应用包。
- **谁启动了这个进程（Windows）**：追溯到占用端口的直接父进程，显示其程序名、PID 与命令行（例如 `powershell -File start-backend.ps1`），并附上进程启动时间；系统不提供时会如实留空，不臆测。
- **依据可核验、不乱猜**：每条结果都会展示“为什么归属到这里”。线索只够到共用仓库或容器转发进程时，会坦诚标明「具体子项目未知」或「后端未知」。
- **纯只读设计**：随时打开或融入脚本运行，绝不修改网络配置或终止业务进程。
- **关注常用端口与目录**：支持收藏高频端口或上级目录（如 `work/studio`），服务重启或换端口后依然在 Mac 菜单栏或 Windows 托盘里置顶展示。
- **原生桌面端 + 终端双覆盖**：macOS 原生 Swift/AppKit、Windows 原生 Win32 桌面与托盘、macOS/Windows/Linux 全平台 Bubble Tea TUI 与脚本友好的 CLI。

---

## 安装方式

### 桌面版与预编译二进制包

**[前往 GitHub Releases 下载最新版本 →](https://github.com/gosple/portpeek/releases)**

所有发行包均为独立可执行程序，无需在本机预先安装 Go、Python 或 Node。

| 平台 | 版本类型 | 下载包名 |
| --- | --- | --- |
| **macOS**（13+，Apple 芯片与 Intel） | 桌面应用（菜单栏 + 主窗口） | `PortPeek_<version>_macOS_universal.zip` |
| **Windows**（64 位 Intel / AMD） | 桌面应用（托盘 + 主窗口） | `PortPeek_<version>_windows_desktop_amd64.zip` |
| **Windows**（ARM64） | 桌面应用（托盘 + 主窗口） | `PortPeek_<version>_windows_desktop_arm64.zip` |
| **macOS**（`arm64` / `amd64`） | 终端 TUI & CLI | `portpeek_<version>_macos_<arch>.tar.gz` |
| **Windows**（`amd64` / `arm64`） | 终端 TUI & CLI | `portpeek_<version>_windows_<arch>.zip` |
| **Linux**（`amd64` / `arm64`） | 终端 TUI & CLI | `portpeek_<version>_linux_<arch>.tar.gz` |

> 提示：将终端版 `portpeek` 放到 `PATH` 目录中，即可在任意项目里直接运行。

### 通过 Go 安装终端版

需要 **Go 1.26 或更高版本**：

```bash
go install github.com/gosple/portpeek@latest
```

---

## 快速上手

### 1. 桌面版（Mac 菜单栏 & Windows 托盘）

- **macOS**：将 `PortPeek.app` 拖入「应用程序」并启动，点击顶部菜单栏的单色括号冒号图标即可预览端口，按 `⌘R` 刷新；右键项目行即可关注目录或端口。
- **Windows**：运行 `PortPeek.exe`，在「关注监控」添加 TCP 端口或项目目录。单击右下角托盘图标即可查看关注项当前的监听状态及占用进程，双击打开主窗口。需要排查其他端口时，切到「全部监听」搜索。

桌面版支持简体中文和英文，默认跟随系统显示语言。在 Mac 上点击齿轮或按 `⌘,`，在「Language / 语言」里选择 English 或简体中文，然后重新启动 PortPeek 即可生效。

### 2. 终端交互界面（`portpeek`）

在终端直接输入 `portpeek`，打开按端口号排序的 Bubble Tea 列表：

| 快捷键 | 操作 |
| --- | --- |
| `↑` / `↓` 或 `j` / `k` | 选择记录 / 滚动详情 |
| `PgUp` / `PgDn` | 上下翻页 |
| `Enter` | 查看完整路径与判断依据 |
| `r` | 重新读取监听情况 |
| `Esc` / `q` | 返回 / 退出 |

### 3. 单端口查询与脚本调用（`portpeek 3000`）

```bash
portpeek 3000
```

```text
127.0.0.1:3000   TCP 正在监听   node（PID 8421）
  可能的项目目录  /Users/me/work/studio/shop
  进程工作目录  /Users/me/work/studio/shop
  依据  /Users/me/work/studio/shop：目录中有 package.json。
  如果多个应用共用这个目录，具体子项目未知。
```

当输出被管道或重定向到文件时，`portpeek` 会打印一次完整监听列表后直接退出（查询成功含空结果退出码为 `0`，读取失败为 `1`，参数错误为 `2`）。

终端可通过 `PORTPEEK_LANG` 指定 `en` 或 `zh-CN`。例如在 macOS 或 Linux 上，运行 `PORTPEEK_LANG=en portpeek 3000` 即可用英文查看该端口。

完整的关注规则、主题切换、快捷键与各平台交互细节，请参阅 **[详细使用指南](docs/guide.zh-CN.md)**。

---

## 工作原理

| 系统 | 底层机制与核查方式 |
| --- | --- |
| **macOS** | 用系统自带的 `lsof` 枚举监听，核对工作目录、Node/Python 脚本的绝对路径、Java JAR 和应用程序。可按 Java 进程的工作目录解析相对 JAR 路径。 |
| **Linux** | 读取当前网络命名空间的 `/proc/net/tcp` 与 `tcp6`，核对持有套接字的进程与工作目录；挂载视图和根目录一致时进一步核实绝对启动文件。 |
| **Windows** | 直接调用 Windows 系统接口查询监听表和进程，无需启动 PowerShell，核实程序文件、Node/Python 脚本的本地绝对路径及 Java JAR。遇到 `java -jar target\app.jar` 这类相对路径时，先核对进程身份，再读取该进程的工作目录。还会读取占用进程的直接父进程，在详情中显示“谁启动的”（父进程名、PID 与命令行）以及进程启动时间。 |

<details>
<summary><strong>判断依据边界与已知限制</strong></summary>

- **多应用共用仓库**：线索只够定位到共用仓库根目录时，会明确标明「具体子项目未知」。
- **容器与端口转发**：只查到宿主机上的容器转发进程时，容器内部项目标为未知；由系统网络规则直接完成的转发可能没有对应的宿主机监听记录。
- **跨用户权限限制**：普通用户权限下可能无法查看其他用户的服务进程（或仅能看到地址与端口）。

</details>

---

## 从源码构建

开发需要 **Go 1.26+**（构建 Mac 桌面版还需安装 Apple 开发者命令行工具）。

```bash
# 运行测试并编译当前系统的 CLI / TUI 可执行文件
go test ./...
go build .

# 打包 macOS / Linux / Windows 六个终端版压缩包及 SHA256SUMS（输出到 dist/）
./scripts/package.sh

# 构建通用架构 PortPeek.app 与 Mac 分发压缩包（在 macOS 上运行）
./scripts/package-macos-app.sh

# 交叉构建带原生图标的 Windows 桌面版压缩包（在 macOS 或 Linux 上运行）
./scripts/package-windows-app.sh
```

---

## 后续规划（Roadmap）

- [ ] 上架 Homebrew、Scoop 与 Winget 包管理器
- [ ] 配置 GitHub Actions 自动化 CI 测试与多平台发版流水线
- [ ] 扩展更多主流开发框架与运行时的项目目录识别规则

---

## 参与贡献与开源协议

欢迎在 [github.com/gosple/portpeek/issues](https://github.com/gosple/portpeek/issues) 提交 Issue 反馈问题或发起 Pull Request。

PortPeek 基于 [MIT 协议](LICENSE) 开源。
