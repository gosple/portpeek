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
        let groups = ListenerGroup.grouped(store.rows, matching: term)
        VStack(alignment: .leading, spacing: 0) {
            HStack(spacing: 8) {
                Image(nsImage: NSApp.applicationIconImage)
                    .renderingMode(.original)
                    .resizable()
                    .frame(width: 24, height: 24)
                    .help("PortPeek")
                    .accessibilityHidden(true)
                PortSearchField(prompt: String(localized: "Port, project or process"), text: $search, focus: $searching)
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
                        if groups.isEmpty {
                            VStack(spacing: 8) {
                                Text("No matching listeners").foregroundStyle(PortTheme.muted)
                                Button("Clear search") { search = ""; searching = true }
                                    .buttonStyle(.borderless)
                            }
                            .frame(maxWidth: .infinity, minHeight: geometry.size.height)
                        } else {
                            sections(for: groups, isSearching: !term.isEmpty)
                        }
                    }
                }
            }
            .portPanel()
            .padding(.horizontal, 8)

            HStack {
                Button { openWindow(nil) } label: {
                    Label("Open main window", systemImage: "macwindow")
                }
                .foregroundStyle(PortTheme.accent)
                if !store.rows.isEmpty {
                    Text(verbatim: term.isEmpty ? AppText.listeners(store.rows.count) :
                        AppText.matches(groups.reduce(0) { $0 + $1.matchCount }))
                        .monospacedDigit().font(.caption).foregroundStyle(PortTheme.muted)
                }
                Spacer()
                Button("Quit PortPeek", action: quit)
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

    private func sections(for groups: [ListenerGroup], isSearching: Bool) -> some View {
        let followed = groups.filter { $0.rows.contains(where: store.isFollowed) }
        let followedIDs = Set(followed.map(\.id))
        return LazyVStack(alignment: .leading, spacing: 0) {
            if store.hasFollows {
                if followed.isEmpty && !isSearching && !store.loading && store.errorMessage == nil {
                    Text(verbatim: noFollowedPortsMessage)
                        .font(.caption).foregroundStyle(PortTheme.muted)
                        .padding(10)
                } else {
                    section(String(localized: "Followed"), groups: followed)
                }
            }
            ForEach(RowGroup.allCases, id: \.self) { category in
                section(category.title, groups: groups.filter {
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
            ForEach(ListenerGroup.parentsBeforeChildren(groups)) { group in
                PreviewPortRow(group: group, icon: store.icon(for: group)) { openWindow(group.preferred) }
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
            return String(localized: "\(row.endpoint), \(row.title), \(row.processLabel), PID \(row.pidLabel)")
        }
        let ports = group.ports.map(String.init).joined(separator: AppText.listSeparator)
        return String(localized: "\(group.title), \(AppText.listeners(group.rows.count)), ports \(ports)")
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
                        Text(verbatim: AppText.listeners(group.rows.count))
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
        .accessibilityLabel(String(localized: "\(summary), \(group.location)"))
        .accessibilityHint("Show listener details in the main window")
    }
}
