import AppKit
import SwiftUI

@MainActor
struct StatusContent: View {
    static let size = CGSize(width: 380, height: 390)
    @ObservedObject var store: PortStore
    let openWindow: (PortRow?) -> Void
    let quit: () -> Void
    let openSettings: () -> Void
    @ViewState private var search = ""
    @FocusState private var searching: Bool

    var body: some View {
        let term = search.trimmingCharacters(in: .whitespacesAndNewlines)
        let matches = store.rows(matching: term)
        VStack(alignment: .leading, spacing: 0) {
            HStack(spacing: 8) {
                Image(nsImage: NSApp.applicationIconImage)
                    .renderingMode(.original)
                    .resizable()
                    .frame(width: 24, height: 24)
                    .help("PortPeek")
                    .accessibilityHidden(true)
                PortSearchField(prompt: "搜索端口、项目或进程", text: $search, focus: $searching)
                RefreshControl(store: store)
                PortSettingsButton(action: openSettings)
            }
            .padding(.horizontal, 12)
            .frame(height: 44)

            GeometryReader { geometry in
                ScrollView {
                    if store.rows.isEmpty {
                        SnapshotState(store: store)
                            .frame(maxWidth: .infinity, minHeight: geometry.size.height)
                    } else {
                        if let error = store.errorMessage { StaleNotice(message: error) }
                        if matches.isEmpty {
                            VStack(spacing: 8) {
                                Text("没有匹配的监听记录").foregroundStyle(PortTheme.muted)
                                Button("清空搜索") { search = ""; searching = true }
                                    .buttonStyle(.borderless)
                            }
                            .frame(maxWidth: .infinity, minHeight: geometry.size.height)
                        } else {
                            sections(for: matches, isSearching: !term.isEmpty)
                        }
                    }
                }
            }
            .portPanel()
            .padding(.horizontal, 8)

            HStack {
                Button { openWindow(nil) } label: {
                    Label("打开主窗口", systemImage: "macwindow")
                }
                .foregroundStyle(PortTheme.accent)
                if !store.rows.isEmpty {
                    Text(term.isEmpty ? "\(matches.count) 条监听" : "\(matches.count) 条匹配")
                        .monospacedDigit().font(.caption).foregroundStyle(PortTheme.muted)
                }
                Spacer()
                Button("退出 PortPeek", action: quit)
                    .foregroundStyle(PortTheme.muted)
            }
            .buttonStyle(.borderless)
            .font(.callout)
            .padding(.horizontal, 16)
            .frame(height: 40)
        }
        .frame(width: Self.size.width, height: Self.size.height)
        .foregroundStyle(PortTheme.ink)
        .background(PortTheme.canvas)
        .onAppear { searching = true }
        .onDisappear {
            search = ""
            searching = false
        }
    }

    private func sections(for rows: [PortRow], isSearching: Bool) -> some View {
        let groups = ListenerGroup.grouped(rows)
        let followed = groups.filter { $0.rows.contains(where: store.isFollowed) }
        let followedIDs = Set(followed.map(\.id))
        return LazyVStack(alignment: .leading, spacing: 0) {
            if store.hasFollows {
                if followed.isEmpty && !isSearching && !store.loading && store.errorMessage == nil {
                    Text(verbatim: noFollowedPortsMessage)
                        .font(.caption).foregroundStyle(PortTheme.muted)
                        .padding(10)
                } else {
                    section("已关注", groups: followed)
                }
            }
            ForEach(RowGroup.allCases, id: \.self) { category in
                section(category.rawValue, groups: groups.filter {
                    $0.first.group == category && !followedIDs.contains($0.id)
                })
            }
        }
        .padding(.horizontal, 3)
        .padding(.bottom, 6)
    }

    @ViewBuilder
    private func section(_ title: String, groups: [ListenerGroup]) -> some View {
        if !groups.isEmpty {
            Text(verbatim: title)
                .font(.caption.weight(.semibold))
                .foregroundStyle(PortTheme.muted)
                .accessibilityAddTraits(.isHeader)
                .padding(.leading, 10)
                .padding(.top, 11)
                .padding(.bottom, 3)
            ForEach(groups) { group in
                PreviewPortRow(group: group, icon: store.icon(for: group.first)) { openWindow(group.first) }
                    .listenerFollowMenu(for: group.first, ports: group.ports, store: store)
            }
        }
    }
}

private struct PreviewPortRow: View {
    let group: ListenerGroup
    let icon: NSImage?
    let action: () -> Void
    @ViewState private var hovered = false

    private var row: PortRow { group.first }
    private var summary: String {
        if group.rows.count == 1 {
            return "\(row.endpoint)，\(row.title)，\(row.processLabel)，PID \(row.pidLabel)"
        }
        let ports = group.ports.map(String.init).joined(separator: "、")
        return "\(group.title)，\(group.rows.count) 条监听，端口 \(ports)"
    }

    var body: some View {
        Button(action: action) {
            HStack(spacing: 9) {
                ListenerIcon(row: row, icon: icon)
                VStack(alignment: .leading, spacing: 2) {
                    Text(verbatim: group.title)
                        .font(.system(size: 13, weight: .medium))
                    Text(verbatim: group.location)
                        .font(.caption)
                        .foregroundStyle(PortTheme.muted)
                }
                .lineLimit(1)
                .truncationMode(.middle)
                .frame(maxWidth: .infinity, alignment: .leading)

                VStack(alignment: .trailing, spacing: 2) {
                    ViewThatFits(in: .horizontal) {
                        Text(verbatim: group.portSummary(limit: 2)).fixedSize()
                        Text(verbatim: group.portSummary(limit: 1)).lineLimit(1)
                    }
                    .font(.system(.body, design: .monospaced).weight(.semibold))
                    if group.rows.count > 1 {
                        Text("\(group.rows.count) 条监听")
                            .font(.caption)
                            .foregroundStyle(PortTheme.muted)
                    } else if row.group != .processes {
                        Text(verbatim: row.processLabel)
                            .font(.caption)
                            .foregroundStyle(PortTheme.muted)
                            .lineLimit(1)
                    }
                }
                .frame(width: 112, alignment: .trailing)
                Image(systemName: "chevron.right")
                    .font(.system(size: 9, weight: .semibold))
                    .foregroundStyle(PortTheme.muted)
                    .accessibilityHidden(true)
            }
            .padding(.horizontal, 10)
            .padding(.vertical, 5)
            .background(hovered ? PortTheme.selection : Color.clear, in: RoundedRectangle(cornerRadius: 6))
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .onHover { hovered = $0 }
        .help("\(summary)\n\(group.location)")
        .accessibilityLabel("\(summary)，\(group.location)")
        .accessibilityHint("在主窗口查看监听详情")
    }
}
