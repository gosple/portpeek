import AppKit
import SwiftUI

// Use the back-deployed property wrapper when building with Command Line
// Tools, which can ship the SwiftUI SDK without its newer State macro plugin.
typealias ViewState<Value> = SwiftUI.State<Value>

let noFollowedPortsMessage = "这次没查到与所关注的端口或目录匹配的监听"

enum RowGroup: String, CaseIterable {
    case projects = "项目与目录"
    case applications = "Mac 应用"
    case processes = "其他进程"
}

extension PortRow {
    var processLabel: String { name.isEmpty ? "进程名未知" : name }
    var pidLabel: String { pid < 0 ? "未知" : String(pid) }
    var endpoint: String {
        let host = address.contains(":") && !address.hasPrefix("[") ? "[\(address)]" : address
        return "\(host):\(port)"
    }
    var group: RowGroup {
        switch projectKind {
        case "project", "workspace", "script", "directory": return .projects
        case "application": return .applications
        case "executable" where iconPath != nil: return .applications
        default: return .processes
        }
    }
    var symbol: String {
        switch group {
        case .projects: return "folder"
        case .applications: return "macwindow"
        case .processes: return projectKind == "forwarder" ? "arrow.triangle.branch" : "gearshape"
        }
    }
    var sourceLabel: String {
        switch projectKind {
        case "project": return "项目线索"
        case "workspace": return "共用仓库，子项目未知"
        case "script": return "启动文件目录"
        case "directory": return "工作目录"
        case "application": return "Mac 应用"
        case "executable": return "程序文件，项目未知"
        case "forwarder": return "转发进程"
        default: return "进程"
        }
    }
    var title: String {
        if projectKind == "executable", let path = iconPath {
            return (path as NSString).lastPathComponent
        }
        return projectLabel.isEmpty || (group == .processes && projectKind != "executable") ? processLabel : projectLabel
    }
    var location: String {
        if group == .applications {
            return ((iconPath ?? projectHint) as NSString).abbreviatingWithTildeInPath
        }
        guard group != .processes || projectKind == "executable" else { return projectHint }
        let shortPath = (projectHint as NSString).abbreviatingWithTildeInPath
        return "\(sourceLabel) · \(shortPath)"
    }
    var revealURL: URL? {
        guard group != .processes || projectKind == "executable",
              let path = projectPath, path.hasPrefix("/"), path != "/" else { return nil }
        var isDirectory: ObjCBool = false
        guard FileManager.default.fileExists(atPath: path, isDirectory: &isDirectory),
              isDirectory.boolValue == (projectKind != "executable") else { return nil }
        return URL(fileURLWithPath: path, isDirectory: isDirectory.boolValue)
    }

    func matches(_ term: String) -> Bool {
        term.isEmpty || [endpoint, name, pidLabel, projectHint, projectPath ?? "", projectLabel, sourceLabel, location, iconPath ?? ""].contains {
            $0.localizedCaseInsensitiveContains(term)
        }
    }
}

enum PortTheme {
    static let canvas = adaptive(0xf4f4f6, 0x1a1a1e)
    static let panel = adaptive(0xffffff, 0x232327)
    static let ink = adaptive(0x1c1c21, 0xf2f2f5)
    static let muted = adaptive(0x606069, 0xb7b7c1)
    static let line = adaptive(0xe3e3e8, 0x3b3b42)
    static let accent = adaptive(0x4f46e5, 0xb3abff)
    static let selection = adaptive(0xecebfb, 0x353247)

    private static func adaptive(_ light: Int, _ dark: Int) -> Color {
        Color(nsColor: NSColor(name: nil) { appearance in
            let value = appearance.bestMatch(from: [.darkAqua, .aqua]) == .darkAqua ? dark : light
            return NSColor(srgbRed: CGFloat(value >> 16) / 255,
                           green: CGFloat((value >> 8) & 255) / 255,
                           blue: CGFloat(value & 255) / 255, alpha: 1)
        })
    }
}

extension View {
    func portPanel() -> some View {
        let shape = RoundedRectangle(cornerRadius: 12)
        return background(PortTheme.panel)
            .clipShape(shape)
            .overlay(shape.strokeBorder(PortTheme.line).allowsHitTesting(false))
    }

    @MainActor
    func listenerFollowMenu(for row: PortRow, ports: [Int], store: PortStore) -> some View {
        contextMenu {
            if let target = store.followTarget(for: row) {
                if let path = target.directlyFollowedPath {
                    Button("取消关注此目录") { store.removeFollowedDirectory(path) }
                } else {
                    Button("关注此目录") { store.addFollowedDirectory(target.url) }
                }
                if target.hasFollowedParent {
                    Text(target.directlyFollowedPath == nil
                         ? "上级目录已关注，也可单独关注此目录"
                         : "取消后仍会匹配已关注的上级目录")
                }
                Divider()
            }
            if ports.count > 1 {
                Menu("关注端口") {
                    ForEach(ports.sorted(), id: \.self) { port in
                        PortFollowMenuItem(port: port, store: store)
                    }
                }
            } else {
                PortFollowMenuItem(port: row.port, store: store)
            }
        }
    }
}

@MainActor
private struct PortFollowMenuItem: View {
    let port: Int
    @ObservedObject var store: PortStore

    var body: some View {
        let followed = store.followedPorts.contains(port)
        let title = followed ? "取消关注端口 \(port)" : "关注端口 \(port)"
        Button(title) { store.setPort(port, followed: !followed) }
    }
}

struct PortSearchField: View {
    let prompt: String
    @Binding var text: String
    let focus: FocusState<Bool>.Binding

    var body: some View {
        HStack(spacing: 6) {
            Image(systemName: "magnifyingglass").accessibilityHidden(true)
            TextField(prompt, text: $text)
                .textFieldStyle(.plain)
                .foregroundStyle(PortTheme.ink)
                .focused(focus)
            if !text.isEmpty {
                Button {
                    text = ""
                    focus.wrappedValue = true
                } label: {
                    Image(systemName: "xmark.circle.fill")
                }
                .buttonStyle(.plain).accessibilityLabel("清空搜索")
            }
        }
        .font(.callout).foregroundStyle(PortTheme.muted)
        .padding(.horizontal, 9).frame(height: 28)
        .background(PortTheme.panel, in: RoundedRectangle(cornerRadius: 7))
        .overlay {
            RoundedRectangle(cornerRadius: 7)
                .strokeBorder(focus.wrappedValue ? PortTheme.accent : PortTheme.line)
                .allowsHitTesting(false)
        }
    }
}

@MainActor
struct WindowContent: View {
    private struct ListFilter: Hashable {
        let scope: ListScope
        let search: String
    }

    @ObservedObject var store: PortStore
    let openSettings: () -> Void
    @FocusState private var searching: Bool

    var body: some View {
        let rows = store.visibleRows
        let showingFollowed = store.activeScope == .followed
        VStack(spacing: 0) {
            HStack(spacing: 10) {
                HStack(spacing: 4) {
                    if let image = PortMark.template {
                        Image(nsImage: image).renderingMode(.template).accessibilityHidden(true)
                    }
                    Text(verbatim: "PortPeek").font(.system(size: 14, weight: .semibold))
                }
                .fixedSize()
                ViewThatFits(in: .horizontal) {
                    scopePicker.pickerStyle(.segmented).fixedSize()
                    scopePicker.pickerStyle(.menu).fixedSize()
                }
                .frame(maxWidth: .infinity, alignment: .leading)
                PortSearchField(prompt: "搜索端口、项目或进程", text: $store.search, focus: $searching)
                    .frame(width: 180)
                HStack(spacing: 2) {
                    RefreshControl(store: store)
                    PortSettingsButton(action: openSettings)
                }
            }
            .padding(.leading, 82).padding(.trailing, 16).frame(height: 44)

            VStack(alignment: .leading, spacing: 10) {
                if showingFollowed {
                    FollowManager(store: store)
                }
                if !store.rows.isEmpty, let message = store.errorMessage { StaleNotice(message: message) }

                GeometryReader { geometry in
                    let wide = geometry.size.width >= 700
                    VStack(spacing: 0) {
                        if showingFollowed && !store.hasFollows {
                            VStack(spacing: 9) {
                                Image(systemName: "star").font(.title2).foregroundStyle(PortTheme.muted)
                                Text("还没有关注端口或目录")
                                if store.rows.isEmpty, let message = store.errorMessage {
                                    Text(verbatim: message).font(.caption).foregroundStyle(PortTheme.muted)
                                }
                            }
                            .frame(maxWidth: .infinity, maxHeight: .infinity)
                        } else if (rows.isEmpty && store.loading) ||
                                    (store.rows.isEmpty && (!showingFollowed || store.errorMessage != nil)) {
                            SnapshotState(store: store)
                                .frame(maxWidth: .infinity, maxHeight: .infinity)
                        } else if showingFollowed && rows.isEmpty {
                            Label(store.errorMessage == nil ? noFollowedPortsMessage : "上次结果中没有与关注项匹配的监听",
                                  systemImage: "star")
                                .foregroundStyle(PortTheme.muted)
                                .frame(maxWidth: .infinity, maxHeight: .infinity)
                        } else if rows.isEmpty {
                            VStack(spacing: 9) {
                                Image(systemName: "magnifyingglass").font(.title2).accessibilityHidden(true)
                                Text(store.search.isEmpty ? "这个分类没有监听记录" : "没有匹配的监听记录")
                                if !store.search.isEmpty {
                                    Button("清空搜索") { store.search = ""; searching = true }
                                }
                            }
                            .foregroundStyle(PortTheme.muted)
                            .frame(maxWidth: .infinity, maxHeight: .infinity)
                        } else {
                            ListenerResults(store: store, rows: rows, wide: wide)
                                // Recreate the native table when its filter and selection change together.
                                .id(ListFilter(scope: store.activeScope, search: store.search))
                        }
                    }
                    .portPanel()
                }
            }
            .padding(.horizontal, 16).padding(.top, 6).padding(.bottom, 16)
        }
        .background(PortTheme.canvas)
        .ignoresSafeArea(.container, edges: .top)
        .frame(minWidth: 610, minHeight: 375)
        .background {
            Button("搜索") { searching = true }.keyboardShortcut("f").hidden()
        }
    }

    private var scopePicker: some View {
        Picker("分类", selection: Binding(get: { store.activeScope }, set: { scope in
            store.scope = scope
            store.search = ""
        })) {
            Text("全部").tag(ListScope.all)
            Text("关注").tag(ListScope.followed)
            ForEach(RowGroup.allCases, id: \.self) { group in
                Text(verbatim: group.rawValue).tag(ListScope.group(group))
            }
        }
        .labelsHidden()
        .controlSize(.small)
    }
}

@MainActor
private struct FollowManager: View {
    @ObservedObject var store: PortStore
    @ViewState private var portText = ""

    var body: some View {
        let port = PortStore.validPort(portText)
        let alreadyFollowed = port.map(store.followedPorts.contains) ?? false
        VStack(alignment: .leading, spacing: 2) {
            HStack(spacing: 8) {
                Text("端口").font(.callout.weight(.medium))
                ScrollView(.horizontal) {
                    LazyHStack(spacing: 4) {
                        ForEach(store.followedPorts.sorted(), id: \.self) { number in
                            followedItem(String(number), description: "端口 \(number)") {
                                store.setPort(number, followed: false)
                            }
                        }
                    }
                }
                TextField("1–65535", text: $portText)
                    .accessibilityLabel("端口号")
                    .frame(width: 72).onSubmit(addPort)
                Button(alreadyFollowed ? "已关注" : "添加端口", action: addPort)
                    .disabled(port == nil || alreadyFollowed)
            }
            .frame(height: 30)
            if !portText.isEmpty && port == nil {
                Text("请输入 1 到 65535 的整数")
                    .font(.caption).foregroundStyle(PortTheme.muted)
                    .frame(maxWidth: .infinity, alignment: .trailing)
            }
            HStack(spacing: 8) {
                Text("目录").font(.callout.weight(.medium))
                ScrollView(.horizontal) {
                    LazyHStack(spacing: 4) {
                        ForEach(store.followedDirectories, id: \.self) { path in
                            followedItem((path as NSString).abbreviatingWithTildeInPath, description: "目录 \(path)") {
                                store.removeFollowedDirectory(path)
                            }
                        }
                    }
                }
                AddDirectoryButton(store: store)
            }
            .frame(height: 30)
        }
        .controlSize(.small)
        .padding(.horizontal, 10).padding(.vertical, 4).portPanel()
    }

    private func followedItem(_ title: String, description: String, remove: @escaping () -> Void) -> some View {
        HStack(spacing: 4) {
            Text(verbatim: title).font(.callout).lineLimit(1).truncationMode(.middle)
            Button(action: remove) {
                Image(systemName: "xmark.circle.fill").foregroundStyle(PortTheme.muted)
            }
            .buttonStyle(.borderless).accessibilityLabel("移除关注\(description)")
        }
        .frame(maxWidth: 260)
        .padding(.horizontal, 6).padding(.vertical, 2)
        .background(PortTheme.canvas, in: RoundedRectangle(cornerRadius: 5))
        .help(description)
    }

    private func addPort() {
        guard let port = PortStore.validPort(portText), !store.followedPorts.contains(port) else { return }
        store.setPort(port, followed: true)
        portText = ""
    }
}

@MainActor
private struct AddDirectoryButton: View {
    let store: PortStore

    var body: some View {
        Button("添加目录…", action: chooseDirectory)
    }

    private func chooseDirectory() {
        let panel = NSOpenPanel()
        panel.title = "选择关注目录"
        panel.prompt = "关注"
        panel.canChooseDirectories = true
        panel.canChooseFiles = false
        panel.allowsMultipleSelection = true
        if panel.runModal() == .OK {
            for url in panel.urls { store.addFollowedDirectory(url) }
        }
    }
}

struct ListenerIcon: View {
    let row: PortRow
    let icon: NSImage?

    var body: some View {
        Group {
            if let icon {
                Image(nsImage: icon)
                    .renderingMode(.original)
                    .resizable().scaledToFit()
                    .help(row.iconPath ?? "")
            } else {
                Image(systemName: row.symbol)
                    .font(.system(size: 13, weight: .medium))
                    .foregroundStyle(PortTheme.muted)
            }
        }
        .frame(width: 22, height: 22)
        .accessibilityHidden(true)
    }
}

private enum ListenerColumns {
    static let spacing: CGFloat = 10
    static let processWidth: CGFloat = 96

    static func portWidth(wide: Bool) -> CGFloat { wide ? 212 : 134 }
}

@MainActor
private struct ListenerResults: View {
    @ObservedObject var store: PortStore
    let rows: [PortRow]
    let wide: Bool

    var body: some View {
        let groups = ListenerGroup.grouped(rows)
        let selected = rows.first { $0.id == store.selectedID }
        let selectedGroupID = selected.map { ListenerGroup.ID($0) }
        let selection = Binding<ListenerGroup.ID?>(
            get: { selectedGroupID },
            set: { id in
                guard id != selectedGroupID, let group = groups.first(where: { $0.id == id }) else { return }
                store.selectedID = group.first.id
            }
        )

        VStack(spacing: 0) {
            HStack(spacing: ListenerColumns.spacing) {
                Text("项目或来源").frame(maxWidth: .infinity, alignment: .leading)
                if wide {
                    Text("进程").frame(width: ListenerColumns.processWidth, alignment: .leading)
                }
                Text("端口").frame(width: ListenerColumns.portWidth(wide: wide), alignment: .trailing)
            }
            .font(.caption.weight(.medium)).foregroundStyle(PortTheme.muted)
            .padding(.horizontal, 22).frame(height: 29)
            Rectangle().fill(PortTheme.line).frame(height: 1)

            ScrollViewReader { proxy in
                let scrollToSelection = {
                    guard let id = selectedGroupID else { return }
                    DispatchQueue.main.async {
                        if store.selectedID == selected?.id { proxy.scrollTo(id) }
                    }
                }
                List(selection: selection) {
                    ForEach(groups) { group in
                        ListenerSummary(group: group, icon: store.icon(for: group.first),
                                        followedCount: group.rows.filter(store.isFollowed).count, wide: wide)
                            .padding(.horizontal, 14).padding(.vertical, 4)
                            .frame(maxWidth: .infinity, minHeight: 39)
                            .background {
                                // The native table insets its hosted cell from the selection on both sides.
                                (group.id == selectedGroupID ? PortTheme.selection : PortTheme.panel)
                                    .padding(.horizontal, -8)
                            }
                            .listRowInsets(EdgeInsets())
                            .listenerFollowMenu(for: group.first, ports: group.ports, store: store)
                            .tag(group.id).id(group.id)
                    }
                }
                .listStyle(.plain).scrollContentBackground(.hidden)
                .tint(PortTheme.accent)
                .environment(\.defaultMinListRowHeight, 39)
                .onAppear(perform: scrollToSelection)
                .onChange(of: selectedGroupID) { _ in scrollToSelection() }
            }
            if let selected, let group = groups.first(where: { $0.id == selectedGroupID }) {
                Rectangle().fill(PortTheme.line).frame(height: 1)
                if group.rows.count > 1 {
                    ListenerSelector(group: group, store: store)
                }
                ListenerDetail(row: selected, store: store).id(selected.id)
            }
        }
    }
}

private struct ListenerSummary: View {
    let group: ListenerGroup
    let icon: NSImage?
    let followedCount: Int
    let wide: Bool

    var body: some View {
        let row = group.first
        let ports = group.portSummary(limit: wide ? 4 : 2)
        let allPorts = group.ports.map(String.init).joined(separator: "、")
        HStack(spacing: ListenerColumns.spacing) {
            ListenerIcon(row: row, icon: icon)
            VStack(alignment: .leading, spacing: 2) {
                HStack(spacing: 5) {
                    Text(verbatim: group.title).font(.headline)
                    if followedCount > 0 {
                        let allFollowed = followedCount == group.rows.count
                        let label = allFollowed ? "已关注" : "组内 \(followedCount) 条监听已关注"
                        Image(systemName: allFollowed ? "star.fill" : "star.leadinghalf.filled")
                            .font(.caption2).foregroundStyle(PortTheme.accent)
                            .accessibilityLabel(label).help(label)
                    }
                }
                HStack(spacing: 6) {
                    if group.rows.count > 1 {
                        Text("\(group.rows.count) 条监听").fixedSize()
                    }
                    Text(verbatim: group.location)
                }
                .font(.caption).foregroundStyle(PortTheme.muted)
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            if wide {
                Text(verbatim: Set(group.rows.map(\.processLabel)).sorted().joined(separator: "、"))
                    .font(.callout).foregroundStyle(PortTheme.muted)
                    .frame(width: ListenerColumns.processWidth, alignment: .leading)
            }
            Text(verbatim: ports)
                .font(.system(.callout, design: .monospaced).weight(.semibold))
                .minimumScaleFactor(0.88)
                .foregroundStyle(PortTheme.accent)
                .padding(.horizontal, 7).padding(.vertical, 2)
                .background(PortTheme.accent.opacity(0.08), in: Capsule())
                .frame(width: ListenerColumns.portWidth(wide: wide), alignment: .trailing)
                .accessibilityLabel("端口 \(allPorts)")
                .help(allPorts)
        }
        .lineLimit(1).truncationMode(.middle)
        .foregroundStyle(PortTheme.ink).contentShape(Rectangle())
    }
}

private struct ListenerSelector: View {
    let group: ListenerGroup
    @ObservedObject var store: PortStore

    var body: some View {
        let showPID = Set(group.rows.map(\.pid)).count > 1
        let selectedID = store.selectedID
        HStack(spacing: 8) {
            Text("监听地址").font(.caption).foregroundStyle(PortTheme.muted)
            ScrollViewReader { proxy in
                ScrollView(.horizontal) {
                    HStack(spacing: 5) {
                        ForEach(group.rows) { row in
                            Button { store.selectedID = row.id } label: {
                                Text(verbatim: showPID ? "\(row.endpoint) · PID \(row.pidLabel)" : row.endpoint)
                                    .font(.system(.caption, design: .monospaced))
                                    .fixedSize()
                                    .padding(.horizontal, 7).padding(.vertical, 4)
                                    .foregroundStyle(row.id == selectedID ? PortTheme.accent : PortTheme.muted)
                                    .background(row.id == selectedID ? PortTheme.selection : PortTheme.panel,
                                                in: RoundedRectangle(cornerRadius: 5))
                            }
                            .buttonStyle(.plain)
                            .accessibilityAddTraits(row.id == selectedID ? .isSelected : [])
                            .help("\(row.endpoint) · \(row.processLabel) · PID \(row.pidLabel)")
                            .listenerFollowMenu(for: row, ports: [row.port], store: store)
                            .id(row.id)
                        }
                    }
                }
                .onAppear { if let id = selectedID { proxy.scrollTo(id) } }
                .onChange(of: selectedID) { if let id = $0 { proxy.scrollTo(id) } }
            }
            .fixedSize(horizontal: false, vertical: true)
        }
        .padding(.horizontal, 14).padding(.top, 6)
        .background(PortTheme.canvas)
    }
}

private struct ListenerDetail: View {
    let row: PortRow
    @ObservedObject var store: PortStore
    @ViewState private var showingEvidence = false

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            HStack(spacing: 8) {
                Text(verbatim: row.endpoint)
                    .font(.system(.headline, design: .monospaced)).lineLimit(1).truncationMode(.middle)
                    .listenerFollowMenu(for: row, ports: [row.port], store: store)
                Text(verbatim: "\(row.processLabel) · PID \(row.pidLabel)")
                    .font(.callout).foregroundStyle(PortTheme.muted).lineLimit(1)
                Spacer(minLength: 4)
                Button("判断依据") { showingEvidence.toggle() }
                    .popover(isPresented: $showingEvidence) {
                        ScrollView {
                            VStack(alignment: .leading, spacing: 9) {
                                Text("判断依据").font(.headline)
                                ForEach(row.evidence.indices, id: \.self) { i in
                                    Text(verbatim: row.evidence[i]).fixedSize(horizontal: false, vertical: true)
                                }
                            }
                            .frame(maxWidth: .infinity, alignment: .leading)
                            .textSelection(.enabled).padding(16)
                        }
                        .frame(width: 350).frame(maxHeight: 240).fixedSize(horizontal: false, vertical: true)
                        .foregroundStyle(PortTheme.ink)
                        .background(PortTheme.panel)
                    }
                if let path = row.projectPath, !path.isEmpty {
                    Button {
                        NSPasteboard.general.clearContents()
                        NSPasteboard.general.setString(path, forType: .string)
                    } label: { Image(systemName: "doc.on.doc") }
                    .accessibilityLabel("复制完整路径").help("复制完整路径")
                }
                if let url = row.revealURL {
                    Button { NSWorkspace.shared.activateFileViewerSelecting([url]) } label: {
                        Image(systemName: "folder")
                    }
                    .accessibilityLabel("在访达中显示").help("在访达中显示")
                }
            }
            HStack(alignment: .firstTextBaseline, spacing: 8) {
                Text(verbatim: row.sourceLabel).font(.caption.weight(.medium))
                Text(verbatim: row.projectHint)
                    .font(.system(.callout, design: .monospaced)).lineLimit(2).truncationMode(.middle)
                    .textSelection(.enabled).help(row.projectHint)
            }
            .foregroundStyle(PortTheme.muted)
        }
        .controlSize(.small)
        .padding(.horizontal, 14).padding(.vertical, 10)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(PortTheme.canvas)
    }
}

struct PortSettingsButton: View {
    let action: () -> Void

    var body: some View {
        Button(action: action) {
            Image(systemName: "gearshape")
                .frame(width: 26, height: 26).contentShape(Rectangle())
        }
        .buttonStyle(.plain).foregroundStyle(PortTheme.muted)
        .help("打开设置").accessibilityLabel("设置")
    }
}

@MainActor
struct RefreshControl: View {
    @ObservedObject var store: PortStore

    var body: some View {
        Button { store.refresh() } label: {
            ZStack {
                if store.loading { ProgressView().controlSize(.small) }
                else { Image(systemName: "arrow.clockwise") }
            }
            .frame(width: 26, height: 26).contentShape(Rectangle())
        }
        .buttonStyle(.plain).foregroundStyle(PortTheme.muted)
        .disabled(store.loading).help("刷新监听列表")
        .accessibilityLabel(store.loading ? "正在读取监听" : "刷新")
    }
}

@MainActor
struct SnapshotState: View {
    @ObservedObject var store: PortStore

    var body: some View {
        VStack(spacing: 9) {
            if store.loading {
                ProgressView().controlSize(.small)
                Text("正在读取本机监听…")
            } else if let message = store.errorMessage {
                Image(systemName: "exclamationmark.triangle").foregroundStyle(.orange)
                Text(verbatim: message).textSelection(.enabled)
            } else {
                Image(systemName: "network").font(.title2)
                Text("当前用户没有可见的 TCP 监听")
            }
        }
        .foregroundStyle(PortTheme.muted).multilineTextAlignment(.center).padding(14)
    }
}

struct StaleNotice: View {
    let message: String

    var body: some View {
        Label {
            Text(verbatim: "刷新失败，以下为上次结果。\(message)").textSelection(.enabled)
        } icon: {
            Image(systemName: "exclamationmark.triangle").foregroundStyle(.orange)
        }
        .font(.callout).padding(.horizontal, 8).padding(.vertical, 4)
    }
}
