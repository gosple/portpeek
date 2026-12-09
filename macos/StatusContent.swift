import SwiftUI

@MainActor
struct StatusContent: View {
    static let size = CGSize(width: 380, height: 390)
    @ObservedObject var store: PortStore
    let openWindow: (PortRow?) -> Void
    let quit: () -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            HStack(spacing: 8) {
                Text("TCP 监听")
                    .font(.system(size: 16, weight: .semibold))
                    .accessibilityAddTraits(.isHeader)
                if !store.rows.isEmpty {
                    Text("\(store.rows.count) 条")
                        .font(.callout.monospacedDigit())
                        .foregroundStyle(PortTheme.muted)
                }
                Spacer()
                RefreshControl(store: store)
            }
            .padding(.horizontal, 16)
            .frame(height: 50)

            if store.rows.isEmpty {
                GeometryReader { geometry in
                    ScrollView {
                        SnapshotState(store: store)
                            .frame(maxWidth: .infinity, minHeight: geometry.size.height)
                    }
                }
            } else {
                ScrollView {
                    LazyVStack(alignment: .leading, spacing: 0) {
                        if let error = store.errorMessage {
                            StaleNotice(message: error)
                        }
                        ForEach(RowGroup.allCases, id: \.self) { group in
                            let matches = store.rows.filter { $0.group == group }
                            if !matches.isEmpty {
                                Text(group.rawValue)
                                    .font(.caption.weight(.semibold))
                                    .foregroundStyle(PortTheme.muted)
                                    .accessibilityAddTraits(.isHeader)
                                    .padding(.leading, 10)
                                    .padding(.top, 11)
                                    .padding(.bottom, 3)
                                ForEach(matches) { row in
                                    PreviewPortRow(row: row) { openWindow(row) }
                                }
                            }
                        }
                    }
                    .padding(.horizontal, 3)
                    .padding(.bottom, 6)
                }
                .background(PortTheme.panel, in: RoundedRectangle(cornerRadius: 12))
                .overlay {
                    RoundedRectangle(cornerRadius: 12)
                        .strokeBorder(PortTheme.line, lineWidth: 1)
                        .allowsHitTesting(false)
                }
                .clipShape(RoundedRectangle(cornerRadius: 12))
                .padding(.horizontal, 8)
            }

            HStack {
                Button { openWindow(nil) } label: {
                    Label("打开主窗口", systemImage: "macwindow")
                }
                .foregroundStyle(PortTheme.accent)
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
    }
}

private struct PreviewPortRow: View {
    let row: PortRow
    let action: () -> Void
    @ViewState private var hovered = false

    var body: some View {
        Button(action: action) {
            HStack(spacing: 9) {
                Image(systemName: row.symbol)
                    .font(.system(size: 13, weight: .medium))
                    .foregroundStyle(PortTheme.muted)
                    .frame(width: 20)
                    .accessibilityHidden(true)
                VStack(alignment: .leading, spacing: 2) {
                    Text(verbatim: row.title)
                        .font(.system(size: 13, weight: .medium))
                    Text(verbatim: row.location)
                        .font(.caption)
                        .foregroundStyle(PortTheme.muted)
                }
                .lineLimit(1)
                .truncationMode(.middle)
                .frame(maxWidth: .infinity, alignment: .leading)

                VStack(alignment: .trailing, spacing: 2) {
                    Text(String(row.port))
                        .font(.system(.body, design: .monospaced).weight(.semibold))
                    if row.group != .processes {
                        Text(verbatim: row.processLabel)
                            .font(.caption)
                            .foregroundStyle(PortTheme.muted)
                            .lineLimit(1)
                    }
                }
                .frame(width: 66, alignment: .trailing)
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
        .help("\(row.endpoint) · \(row.processLabel) · PID \(row.pidLabel)\n\(row.projectHint)")
        .accessibilityLabel("\(row.endpoint)，\(row.title)，\(row.processLabel)，PID \(row.pidLabel)，\(row.projectHint)")
        .accessibilityHint("在主窗口查看监听详情")
    }
}
