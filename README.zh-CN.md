<div align="center">

<img src="docs/icon.png" width="96" alt="PortPeek 图标" />

<h1>PortPeek</h1>

<p><strong>端口被占了？一眼看出是哪份代码在跑。</strong></p>

<p>输入端口号，查看本机正在监听的进程、它所在的项目目录，以及判断依据。</p>

<p>
  <a href="README.md">English</a> ·
  <strong>简体中文</strong> ·
  <a href="https://github.com/gosple/portpeek/releases">下载</a> ·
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
  <sub>两个项目都叫 <code>shop</code>，跑的都是 <code>node</code>。搜 <code>3000</code>，就能看到占用端口的是 <code>studio/shop</code>，同一目录还有一个服务在监听 <code>5173</code>。</sub>
</p>

## 从端口找到项目

在 Mac 菜单栏或 Windows「全部监听」里搜端口号。习惯用终端的话，直接运行 `portpeek 3000`。

- **区分同名项目。** 桌面版按完整目录路径分组，`studio/shop` 和 `agency/shop` 各占一行。同一目录下的多个端口放在一起，选中后能逐个查看进程和 PID。
- **核对项目归属。** 打开「判断依据」，查看工作目录、`package.json` 或核实过的启动文件。如果只能定位到共用仓库或容器转发进程，PortPeek 会标明具体子项目或后端未知。
- **关注常用服务。** 想知道谁占着 `3000`，就关注端口。想在服务换端口后还能找到它，就关注项目目录。

PortPeek 只查询本机 TCP 监听情况，不会结束进程或修改网络配置。

### 0.7.1 有哪些变化？

- **关于 PortPeek。** 在 Mac 的应用菜单或 Windows 的托盘菜单中打开「关于 PortPeek」（设置底部也有入口），可以查看版本、项目链接和 MIT 许可信息。
- **精确端口优先。** 在桌面版搜 `80`，端口 `80` 会排在 `8080` 和 `18080` 前面。
- **从结果打开项目。** 右键复制监听地址、端口号或 PID，也可以在终端或编辑器中打开项目目录。
- **查看关注状态。** Mac 菜单栏会列出未监听的关注端口。刷新失败时，仍能看到上次成功查询的时间。
- **Windows 原生查询。** 桌面版和命令行版都直接调用系统接口，不再启动 PowerShell。详情里仍可查看系统提供的进程启动时间和直接父进程信息。

---

## 安装方式

### 下载桌面版或终端版

**[前往 GitHub Releases 下载最新版本 →](https://github.com/gosple/portpeek/releases)**

Mac 和 Windows 都有桌面版。macOS、Windows 和 Linux 都有终端版。下载后解压即可使用，无需安装 Go、Python 或 Node。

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

在 Mac 的应用菜单或 Windows 的托盘菜单中打开「关于 PortPeek」（设置底部也有入口），可以查看版本、项目链接和 MIT 许可信息。

### 2. 终端交互界面（`portpeek`）

在终端输入 `portpeek`，即可浏览按端口号排序的监听列表。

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

[使用 GitHub Actions 构建和发布](docs/release.md)

## 后续规划（Roadmap）

- [ ] 上架 Homebrew、Scoop 与 Winget 包管理器
- [ ] 配置 GitHub Actions 自动化 CI 测试与多平台发版流水线
- [ ] 扩展更多主流开发框架与运行时的项目目录识别规则

---

## 参与贡献与开源协议

欢迎在 [github.com/gosple/portpeek/issues](https://github.com/gosple/portpeek/issues) 提交 Issue 反馈问题或发起 Pull Request。

PortPeek 基于 [MIT 协议](LICENSE) 开源。
