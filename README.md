# PortPeek

PortPeek 帮你看清哪个本地项目正在监听端口。在 Windows 上点任务栏右下角的托盘图标，在 Mac 上点屏幕顶部的菜单栏图标，就能查看端口和项目目录线索。也可以在终端输入 `portpeek` 浏览。所有查询都只读。

列表用短名称标出项目。同名时会带上足以区分它们的上级目录，例如 `甲/shop` 和 `乙/shop`。选中一行可以看完整路径。只取得工作目录 `/` 时，PortPeek 会继续核对启动文件、Mac 应用包或程序文件；仍然无法定位就标明原因。

## Windows 图形版

普通 Intel 或 AMD 电脑选 `PortPeek_0.4.0_windows_desktop_amd64.zip`，Windows ARM 电脑选 `PortPeek_0.4.0_windows_desktop_arm64.zip`。解压到一个文件夹，双击里面的 **PortPeek.exe**。主窗口会显示监听端口、地址、进程、PID 和项目目录线索。

- 单击任务栏右下角橙色的 **P** 图标，可预览最多十条监听。记录较多时，优先展示有项目路径线索的记录。再点图标、点到菜单外或按 Esc 可以收起。图标可能收在时钟旁的 **^** 里。
- 点预览中的一条记录，可在主窗口查看完整路径和判断依据，也可以点「复制路径」。点「打开完整端口列表」能看到全部记录，也可以搜索或刷新。
- 点窗口右上角的 **×** 会收起窗口，托盘仍可用。要完全退出，右击托盘图标，选择「退出 PortPeek」。

图形版内含查询功能，使用 Windows 自带的 PowerShell 读取本机信息。如果只取得程序的位置，详情会标明「程序文件」。相对脚本名、程序安装目录都不足以推断源码项目。

## Mac 图形版

解压 `PortPeek_0.4.0_macOS_universal.zip`，把 **PortPeek.app** 拖入「应用程序」并双击。应用启动后，屏幕顶部菜单栏会出现一个带探针的 **P**，底部 Dock 也会显示 PortPeek 图标。

- 点顶部的 **P** 看端口预览，再点一次、按 Esc 或点到预览外即可收起。点一条记录查看完整路径和依据，有文件位置时可以复制路径或在 Finder 中显示。
- 主窗口顶部可以切换「全部」「项目与目录」「Mac 应用」和「其他进程」，也可以在当前分类里搜索端口、进程或路径。选中一行后，窗口底部会显示监听地址和目录线索，点「判断依据」能看到识别详情。
- 点右上角的刷新图标或按 `⌘R` 重新查询。
- 点窗口红色关闭按钮后，菜单栏图标继续可用。点 Dock 图标可以找回主窗口，窗口已在最前面时再点可收起，`⌘Q` 退出应用。

图形版同时支持 Apple 芯片和 Intel Mac，从应用包内运行查询。系统要求 macOS 13 或更高版本。

## 终端版

选对应系统和芯片的软件包，解压后在该目录打开终端。每个包都带独立可执行文件，使用时无需安装 Go、Python 或 Node。

| 电脑 | 选择的软件包 | 解压后运行 |
| --- | --- | --- |
| Mac，Apple 芯片 | `portpeek_0.4.0_macos_arm64.tar.gz` | `./portpeek` |
| Mac，Intel 芯片 | `portpeek_0.4.0_macos_amd64.tar.gz` | `./portpeek` |
| Windows，Intel / AMD 64 位 | `portpeek_0.4.0_windows_amd64.zip` | `.\portpeek.exe` |
| Windows，ARM64 | `portpeek_0.4.0_windows_arm64.zip` | `.\portpeek.exe` |
| Linux，Intel / AMD 64 位 | `portpeek_0.4.0_linux_amd64.tar.gz` | `./portpeek` |
| Linux，ARM64 | `portpeek_0.4.0_linux_arm64.tar.gz` | `./portpeek` |

把程序放到 `PATH` 中的目录，即可在任意项目里运行 `portpeek`。用 `portpeek --version` 查看版本。

## 浏览端口

在终端输入 `portpeek` 打开 Bubble Tea 列表。每条监听单独一行，按端口号排序。用 ↑ / ↓ 选择，Enter 查看完整路径和判断依据，Esc 返回列表。按 `r` 重新读取监听情况，按 `q` 退出。

输出重定向到文件或管道时，`portpeek` 打印一次完整查询结果后退出。要直接查一个端口，可以在终端或脚本里运行 `portpeek 3000`。

## 单端口查询示例

```text
127.0.0.1:3000   TCP 正在监听   node（PID 8421）
  可能的项目目录  /Users/me/work/second/shop
  进程工作目录  /Users/me/work/second/shop
  依据  /Users/me/work/second/shop：目录中有 package.json。
  如果多个应用共用这个目录，具体子项目未知。
```

`node` 是监听 3000 的进程名。两份项目都叫 `shop` 时，看完整路径就能认出是哪一份。同一端口有多条监听时会逐条显示。认出项目后，可以保留服务、回到启动它的终端按 `Ctrl+C`，或给新服务换端口。

| 系统 | 可查到的线索 |
| --- | --- |
| macOS | 用系统自带的 `lsof` 枚举监听，核对工作目录、绝对路径启动的 Node/Python 脚本或 Java JAR。系统报告的 .app 或程序文件能单独作为应用线索。普通用户可能看不到其他用户的服务。 |
| Linux | 从当前网络命名空间的 `/proc/net/tcp` 和 `tcp6` 读取监听，核对持有套接字的进程与工作目录。挂载视图和根目录一致时，进一步核实绝对启动文件。跨用户权限受限时可能只有地址和端口。 |
| Windows | 用系统自带的 Windows PowerShell 查询监听表和进程。Node 或 Python 直接启动脚本时，能核实本地绝对路径才显示脚本目录。仅取得相对脚本名时，项目未知。能核实的程序文件可在详情中查看。 |

只定位到共用仓库时，具体子项目未知。只看到容器转发进程时，容器内的项目也未知。某些端口转发由系统网络规则完成，宿主机可能没有对应的监听记录。

“未发现可见的监听记录”表示查询成功，结果只代表当时的可见范围。文本查询成功（含空结果）的退出码为 `0`，监听表读取失败为 `1`，参数错误为 `2`。

## 从源码构建

开发需要 Go 1.26 或更高版本。在仓库目录运行 `go test ./...`，再运行 `go build .` 即可生成当前系统的程序。在 macOS 或 Linux 上运行 `./scripts/package.sh` 可生成上表中的六个软件包，输出在 `dist/`，同目录的 `SHA256SUMS` 用于核验文件。

构建 Mac 图形版还需要 Apple 的开发者命令行工具。在 Mac 上运行 `./scripts/package-macos-app.sh`，即可在 `dist/` 取得双击可用的 `PortPeek.app` 和分发用的 ZIP。

在 macOS 或 Linux 上运行 `./scripts/package-windows-app.sh`，可交叉构建带原生图标的 Windows 桌面版，两种架构的 ZIP 均在 `dist/`。
