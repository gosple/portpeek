import SwiftUI

// Use the back-deployed property wrapper when building with Command Line
// Tools, which can ship the SwiftUI SDK without its newer State macro plugin.
private typealias ViewState<Value> = SwiftUI.State<Value>

private extension PortRow {
    var processLabel: String { name.isEmpty ? "进程名未知" : name }
    var pidLabel: String { pid < 0 ? "未知" : String(pid) }
    var endpoint: String {
        let host = address.contains(":") && !address.hasPrefix("[") ? "[\(address)]" : address
        return "\(host):\(port)"
    }
}

@MainActor
struct WindowContent: View {
    @ObservedObject var store: PortStore
    @ViewState private var search = ""

    private var visibleRows: [PortRow] {
        let term = search.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !term.isEmpty else { return store.rows }
        return store.rows.filter { row in
            [row.endpoint, row.name, row.pidLabel, row.projectHint].contains {
                $0.localizedCaseInsensitiveContains(term)
            }
        }
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            HStack {
                Text("TCP 监听").font(.title2.weight(.semibold))
                if !store.rows.isEmpty {
                    Text("\(store.rows.count) 条").foregroundStyle(.secondary)
                }
                Spacer()
                RefreshControl(store: store)
            }
            .padding(.horizontal, 20).padding(.top, 14)
            HStack(spacing: 7) {
                Image(systemName: "magnifyingglass").foregroundStyle(.secondary)
                TextField("搜索端口、进程或项目目录", text: $search)
                    .textFieldStyle(.plain)
                if !search.isEmpty {
                    Button { search = "" } label: { Image(systemName: "xmark.circle.fill") }
                        .buttonStyle(.plain).foregroundStyle(.secondary)
                        .accessibilityLabel("清空搜索")
                }
            }
            .padding(7).background(.quaternary, in: RoundedRectangle(cornerRadius: 7))
            .padding(.horizontal, 20).padding(.vertical, 12)

            if store.rows.isEmpty {
                SnapshotState(store: store)
                    .frame(maxWidth: .infinity, maxHeight: .infinity)
            } else {
                if let error = store.errorMessage { StaleNotice(message: error) }
                let rows = visibleRows
                if rows.isEmpty {
                    Text("没有匹配的监听记录")
                        .foregroundStyle(.secondary)
                        .frame(maxWidth: .infinity, maxHeight: .infinity)
                } else {
                    HStack(spacing: 12) {
                        Text("端口").frame(width: 64, alignment: .leading)
                        Text("进程").frame(width: 126, alignment: .leading)
                        Text("项目目录线索")
                        Spacer()
                    }
                    .font(.caption.weight(.medium)).foregroundStyle(.secondary)
                    .padding(.horizontal, 23).padding(.vertical, 5)
                    Divider()
                    ScrollViewReader { proxy in
                        List(selection: $store.selectedID) {
                            ForEach(rows) { row in
                                HStack(spacing: 12) {
                                    Text(String(row.port))
                                        .font(.system(.body, design: .monospaced).weight(.semibold))
                                        .frame(width: 64, alignment: .leading)
                                    Text(verbatim: row.processLabel)
                                        .lineLimit(1).frame(width: 126, alignment: .leading)
                                    Text(verbatim: row.projectHint)
                                        .lineLimit(1).truncationMode(.middle)
                                        .help(row.projectHint)
                                    Spacer(minLength: 0)
                                }
                                .padding(.vertical, 3)
                                .contentShape(Rectangle()).tag(row.id).id(row.id)
                            }
                        }
                        .listStyle(.inset)
                        .onChange(of: store.selectedID) { id in
                            guard let id else { return }
                            DispatchQueue.main.async { proxy.scrollTo(id) }
                        }
                        .onAppear {
                            if let id = store.selectedID {
                                DispatchQueue.main.async { proxy.scrollTo(id) }
                            }
                        }
                    }
                }
            }

            if let selected = store.rows.first(where: { $0.id == store.selectedID }) {
                Divider()
                ScrollView {
                    VStack(alignment: .leading, spacing: 6) {
                        HStack(spacing: 12) {
                            Text(verbatim: selected.endpoint)
                                .font(.system(.headline, design: .monospaced))
                            Text(verbatim: "\(selected.processLabel) · PID \(selected.pidLabel)")
                                .foregroundStyle(.secondary)
                        }
                        ForEach(selected.evidence.indices, id: \.self) { index in
                            Text(verbatim: selected.evidence[index])
                                .fixedSize(horizontal: false, vertical: true)
                        }
                    }
                    .textSelection(.enabled)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .padding(.horizontal, 20).padding(.vertical, 12)
                }
                .frame(height: 120)
            }
        }
        .frame(minWidth: 540, minHeight: 360)
        .onChange(of: search) { _ in
            if let id = store.selectedID, !visibleRows.contains(where: { $0.id == id }) {
                store.selectedID = nil
            }
        }
        .onChange(of: store.selectedID) { id in
            if let id, !visibleRows.contains(where: { $0.id == id }) { search = "" }
        }
    }
}

@MainActor
struct StatusContent: View {
    @ObservedObject var store: PortStore
    let openWindow: (PortRow?) -> Void
    let quit: () -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            HStack {
                Text("TCP 监听").font(.headline)
                if !store.rows.isEmpty {
                    Text("\(store.rows.count) 条").font(.callout).foregroundStyle(.secondary)
                }
                Spacer()
                RefreshControl(store: store)
            }
            .padding(.horizontal, 14).padding(.vertical, 10)
            Divider()
            if store.rows.isEmpty {
                SnapshotState(store: store)
                    .frame(maxWidth: .infinity, maxHeight: .infinity)
            } else {
                if let error = store.errorMessage { StaleNotice(message: error) }
                ScrollView {
                    LazyVStack(spacing: 1) {
                        ForEach(store.rows) { row in
                            StatusRow(row: row) { openWindow(row) }
                        }
                    }
                    .padding(6)
                }
            }
            Divider()
            HStack {
                Button { openWindow(nil) } label: {
                    Label("打开主窗口", systemImage: "macwindow")
                }
                Spacer()
                Button("退出 PortPeek", action: quit)
            }
            .padding(.horizontal, 14).padding(.vertical, 9)
        }
        .frame(width: 400, height: 360)
    }
}

private struct StatusRow: View {
    let row: PortRow
    let action: () -> Void
    @ViewState private var hovered = false

    var body: some View {
        Button(action: action) {
            HStack(alignment: .firstTextBaseline, spacing: 9) {
                Text(String(row.port))
                    .font(.system(.body, design: .monospaced).weight(.semibold))
                    .frame(width: 52, alignment: .leading)
                VStack(alignment: .leading, spacing: 2) {
                    Text(verbatim: row.processLabel).lineLimit(1)
                    Text(verbatim: row.projectHint)
                        .font(.caption).foregroundStyle(.secondary)
                        .lineLimit(1).truncationMode(.middle)
                }
                Spacer(minLength: 0)
                Image(systemName: "chevron.right").font(.caption2).foregroundStyle(.tertiary)
            }
            .padding(.horizontal, 8).padding(.vertical, 5)
            .background(hovered ? Color.accentColor.opacity(0.12) : .clear,
                        in: RoundedRectangle(cornerRadius: 5))
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .onHover { hovered = $0 }
        .help("\(row.endpoint) · PID \(row.pidLabel)\n\(row.projectHint)")
        .accessibilityLabel("\(row.endpoint)，\(row.processLabel)，PID \(row.pidLabel)，\(row.projectHint)")
    }
}

@MainActor
private struct RefreshControl: View {
    @ObservedObject var store: PortStore

    var body: some View {
        HStack(spacing: 8) {
            if store.loading {
                ProgressView().controlSize(.small).accessibilityLabel("正在读取监听")
            }
            Button { store.refresh() } label: {
                Label("刷新", systemImage: "arrow.clockwise")
            }
            .disabled(store.loading)
        }
    }
}

@MainActor
private struct SnapshotState: View {
    @ObservedObject var store: PortStore

    var body: some View {
        VStack(spacing: 8) {
            if store.loading {
                Text("正在读取本机监听…")
            } else if let message = store.errorMessage {
                Image(systemName: "exclamationmark.triangle").foregroundStyle(.orange)
                Text(verbatim: message).textSelection(.enabled)
            } else {
                Image(systemName: "network")
                Text("当前用户没有可见的 TCP 监听")
            }
        }
        .foregroundStyle(.secondary).multilineTextAlignment(.center).padding(14)
    }
}

private struct StaleNotice: View {
    let message: String

    var body: some View {
        Label {
            Text(verbatim: "刷新失败，以下为上次结果。\(message)").textSelection(.enabled)
        } icon: {
            Image(systemName: "exclamationmark.triangle").foregroundStyle(.orange)
        }
        .font(.callout).padding(.horizontal, 14).padding(.vertical, 6)
    }
}
