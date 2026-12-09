import AppKit
import SwiftUI

// Use the back-deployed property wrapper when building with Command Line
// Tools, which can ship the SwiftUI SDK without its newer State macro plugin.
typealias ViewState<Value> = SwiftUI.State<Value>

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
        case "workspace": return "共用仓库"
        case "script": return "启动脚本"
        case "directory": return "工作目录"
        case "application": return "Mac 应用"
        case "executable": return "程序文件"
        case "forwarder": return "转发进程"
        default: return "进程"
        }
    }
    var title: String {
        projectLabel.isEmpty || (group == .processes && projectKind != "executable") ? processLabel : projectLabel
    }
    var location: String {
        guard group != .processes || projectKind == "executable" else { return projectHint }
        let shortPath = (projectHint as NSString).abbreviatingWithTildeInPath
        return group == .applications ? shortPath : "\(sourceLabel) · \(shortPath)"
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
        term.isEmpty || [endpoint, name, pidLabel, projectHint, projectLabel, sourceLabel].contains {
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

@MainActor
struct WindowContent: View {
    private struct ListFilter: Hashable {
        let group: RowGroup?
        let search: String
    }

    @ObservedObject var store: PortStore
    @FocusState private var searching: Bool

    var body: some View {
        let rows = store.visibleRows
        VStack(spacing: 0) {
            HStack(spacing: 4) {
                HStack(spacing: 4) {
                    Image(nsImage: PortPeekDelegate.portIcon).accessibilityHidden(true)
                    Text(verbatim: "PortPeek").font(.system(size: 14, weight: .semibold))
                }
                Spacer(minLength: 8)
                scopeButton("全部", nil)
                ForEach(RowGroup.allCases, id: \.self) { group in
                    scopeButton(group.rawValue, group)
                }
                Spacer(minLength: 8)
                RefreshControl(store: store)
            }
            .padding(.leading, 82).padding(.trailing, 16).frame(height: 44)

            VStack(alignment: .leading, spacing: 10) {
                HStack(spacing: 8) {
                    Text("监听端口").font(.system(size: 18, weight: .semibold))
                    if !store.rows.isEmpty {
                        Text("\(rows.count) 条")
                            .font(.callout.monospacedDigit()).foregroundStyle(PortTheme.muted)
                    }
                    Spacer(minLength: 12)
                    HStack(spacing: 6) {
                        Image(systemName: "magnifyingglass").accessibilityHidden(true)
                        TextField("搜索端口、进程或路径", text: $store.search)
                            .textFieldStyle(.plain).foregroundStyle(PortTheme.ink).focused($searching)
                        if !store.search.isEmpty {
                            Button { store.search = ""; searching = true } label: {
                                Image(systemName: "xmark.circle.fill")
                            }
                            .buttonStyle(.plain).accessibilityLabel("清空搜索")
                        }
                    }
                    .font(.callout).foregroundStyle(PortTheme.muted)
                    .padding(.horizontal, 9).frame(width: 200, height: 28)
                    .background(PortTheme.panel, in: RoundedRectangle(cornerRadius: 7))
                    .overlay(RoundedRectangle(cornerRadius: 7).strokeBorder(searching ? PortTheme.accent : PortTheme.line))
                }
                if !store.rows.isEmpty, let message = store.errorMessage { StaleNotice(message: message) }

                GeometryReader { geometry in
                    let wide = geometry.size.width >= 700
                    VStack(spacing: 0) {
                        if store.rows.isEmpty {
                            SnapshotState(store: store)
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
                            ListenerColumns(wide: wide, row: nil)
                                .padding(.horizontal, 22).frame(height: 29)
                            Rectangle().fill(PortTheme.line).frame(height: 1)
                            ScrollViewReader { proxy in
                                List(selection: $store.selectedID) {
                                    ForEach(rows) { row in
                                        ListenerColumns(wide: wide, row: row)
                                            .padding(.vertical, 4)
                                            .listRowInsets(EdgeInsets(top: 1, leading: 14, bottom: 1, trailing: 14))
                                            .tag(row.id).id(row.id)
                                    }
                                }
                                // A new filter can replace both the rows and the selection.
                                // Give AppKit a new table rather than reselecting during its delegate update.
                                .id(ListFilter(group: store.group, search: store.search))
                                .listStyle(.plain).scrollContentBackground(.hidden)
                                .tint(PortTheme.accent)
                                .environment(\.defaultMinListRowHeight, 39)
                                .onChange(of: store.selectedID) { id in
                                    scrollToSelection(id, in: proxy)
                                }
                                .onAppear { scrollToSelection(store.selectedID, in: proxy) }
                            }
                            if let row = rows.first(where: { $0.id == store.selectedID }) {
                                Rectangle().fill(PortTheme.line).frame(height: 1)
                                ListenerDetail(row: row).id(row.id)
                            }
                        }
                    }
                    .background(PortTheme.panel)
                    .clipShape(RoundedRectangle(cornerRadius: 12))
                    .overlay(RoundedRectangle(cornerRadius: 12).strokeBorder(PortTheme.line))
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

    private func scrollToSelection(_ id: String?, in proxy: ScrollViewProxy) {
        guard let id else { return }
        // AppKit must finish updating table selection before it can scroll the row.
        DispatchQueue.main.async {
            if store.selectedID == id { proxy.scrollTo(id) }
        }
    }

    private func scopeButton(_ title: String, _ group: RowGroup?) -> some View {
        let selected = store.group == group
        return Button { store.group = group } label: {
            Text(verbatim: title).lineLimit(1)
                .font(.system(size: 12, weight: selected ? .semibold : .regular))
                .foregroundStyle(selected ? PortTheme.ink : PortTheme.muted)
                .padding(.horizontal, 10).frame(height: 26)
                .background(selected ? PortTheme.panel : .clear, in: RoundedRectangle(cornerRadius: 6))
                .overlay(RoundedRectangle(cornerRadius: 6).strokeBorder(selected ? PortTheme.line : .clear))
                .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .accessibilityAddTraits(selected ? .isSelected : [])
    }
}

private struct ListenerColumns: View {
    let wide: Bool
    let row: PortRow?

    var body: some View {
        HStack(spacing: 12) {
            if let row {
                Text(String(row.port)).font(.system(size: 13, weight: .semibold, design: .monospaced))
                    .frame(width: 55, alignment: .leading)
                HStack(spacing: 9) {
                    Image(systemName: row.symbol).frame(width: 18).foregroundStyle(.secondary)
                    VStack(alignment: .leading, spacing: 2) {
                        Text(verbatim: row.title).fontWeight(.medium)
                        Text(verbatim: row.location).font(.caption).foregroundStyle(.secondary)
                    }
                }
                .frame(maxWidth: .infinity, alignment: .leading)
                .lineLimit(1).truncationMode(.middle)
                if wide {
                    Text(verbatim: row.address).font(.system(.callout, design: .monospaced))
                        .lineLimit(1).truncationMode(.middle).frame(width: 130, alignment: .leading)
                }
                VStack(alignment: .leading, spacing: 2) {
                    Text(verbatim: row.processLabel).lineLimit(1).truncationMode(.middle)
                    Text(verbatim: "PID \(row.pidLabel)").font(.caption.monospacedDigit()).foregroundStyle(.secondary)
                }
                .frame(width: 112, alignment: .leading)
            } else {
                Text("端口").frame(width: 55, alignment: .leading)
                Text("项目或来源").frame(maxWidth: .infinity, alignment: .leading)
                if wide { Text("监听地址").frame(width: 130, alignment: .leading) }
                Text("监听进程").frame(width: 112, alignment: .leading)
            }
        }
        .font(row == nil ? .caption.weight(.medium) : .body)
        .foregroundStyle(row == nil ? AnyShapeStyle(PortTheme.muted) : AnyShapeStyle(.primary))
        .contentShape(Rectangle())
        .help(row.map { "\($0.endpoint) · \($0.processLabel) · PID \($0.pidLabel)\n\($0.projectHint)" } ?? "")
    }
}

private struct ListenerDetail: View {
    let row: PortRow
    @ViewState private var showingEvidence = false

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            HStack(spacing: 8) {
                Text(verbatim: row.endpoint)
                    .font(.system(.headline, design: .monospaced)).lineLimit(1).truncationMode(.middle)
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
