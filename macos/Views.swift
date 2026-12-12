import AppKit
import SwiftUI

// Use the back-deployed property wrapper when building with Command Line
// Tools, which can ship the SwiftUI SDK without its newer State macro plugin.
typealias ViewState<Value> = SwiftUI.State<Value>

let noFollowedPortsMessage = String(localized: "No listeners matched your followed ports or directories")

enum RowGroup: CaseIterable {
    case projects, applications, processes

    var title: String {
        switch self {
        case .projects: return String(localized: "Projects & directories")
        case .applications: return String(localized: "Mac apps")
        case .processes: return String(localized: "Other processes")
        }
    }
}

extension PortRow {
    var processLabel: String { name.isEmpty ? String(localized: "Unknown process") : name }
    var pidLabel: String { pid < 0 ? String(localized: "Unknown") : String(pid) }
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
        case "project": return String(localized: "Project clue")
        case "workspace": return String(localized: "Shared repository, subproject unknown")
        case "script": return String(localized: "Launch file directory")
        case "directory": return String(localized: "Working directory")
        case "application": return String(localized: "Mac app")
        case "executable": return String(localized: "Executable file, project unknown")
        case "forwarder": return String(localized: "Port forwarder")
        default: return String(localized: "Process")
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

    // Only offer a browser action for local listeners. TCP does not imply HTTP.
    var localHTTPURL: URL? {
        let host: String
        switch address {
        case "*", "0.0.0.0": host = "127.0.0.1"
        case "::", "::1", "[::]", "[::1]": host = "[::1]"
        default:
            var ip = in_addr()
            guard address.hasPrefix("127."), inet_pton(AF_INET, address, &ip) == 1 else { return nil }
            host = address
        }
        return URL(string: "http://\(host):\(port)/")
    }

    func searchRank(_ term: String) -> Int? {
        if term.isEmpty || String(port) == term { return 0 }
        if String(port).contains(term) { return 1 }
        if group == .projects && projectLabel.localizedCaseInsensitiveContains(term) { return 2 }
        return [endpoint, name, pidLabel, projectHint, projectPath ?? "", projectLabel, sourceLabel, location, iconPath ?? ""]
            .contains { $0.localizedCaseInsensitiveContains(term) } ? 3 : nil
    }
}

enum PortTheme {
    static let canvas = adaptive(0xf4f4f6, 0x1a1a1e)
    static let panel = adaptive(0xffffff, 0x232327)
    static let ink = adaptive(0x1c1c21, 0xf2f2f5)
    static let muted = adaptive(0x606069, 0xb7b7c1)
    static let line = adaptive(0xe3e3e8, 0x3b3b42)
    static let accent = adaptive(0x4f46e5, 0xb3abff)
    static let active = adaptive(0x16734f, 0x7de0b6)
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
    func listenerMenu(for row: PortRow, ports: [Int], store: PortStore, listeners: [PortRow] = []) -> some View {
        contextMenu {
            if listeners.count > 1 {
                ForEach([row] + listeners.filter { $0.id != row.id }) { entry in
                    Menu {
                        EndpointActions(row: entry)
                    } label: {
                        Text(verbatim: "\(entry.endpoint) · \(entry.processLabel) · PID \(entry.pidLabel)")
                    }
                }
            } else {
                EndpointActions(row: row)
            }
            if row.group == .projects, let directory = row.revealURL {
                DirectoryActions(directory: directory)
            }
            Divider()
            if let target = store.followTarget(for: row) {
                if let path = target.directlyFollowedPath {
                    Button("Unfollow this directory") { store.removeFollowedDirectory(path) }
                } else {
                    Button("Follow this directory") { store.addFollowedDirectory(target.url) }
                }
                if target.hasFollowedParent {
                    Text(target.directlyFollowedPath == nil
                         ? String(localized: "A parent directory is followed. You can also follow this directory.")
                         : String(localized: "A followed parent directory will still match."))
                }
                Divider()
            }
            if ports.count > 1 {
                Menu("Follow port") {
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
private struct EndpointActions: View {
    let row: PortRow

    var body: some View {
        Button("Copy address") { copy(row.endpoint) }
        Button("Copy port") { copy(String(row.port)) }
        if row.pid > 0 { Button("Copy PID") { copy(String(row.pid)) } }
        if let url = row.localHTTPURL {
            Button("Open in browser (HTTP)") { NSWorkspace.shared.open(url) }
        }
    }

    private func copy(_ value: String) {
        NSPasteboard.general.clearContents()
        NSPasteboard.general.setString(value, forType: .string)
    }
}

@MainActor
private struct DirectoryActions: View {
    let directory: URL

    var body: some View {
        Divider()
        launch("Open in Terminal", "com.apple.Terminal")
        launch("Open in VS Code", "com.microsoft.VSCode")
        launch("Open in Cursor", "com.todesktop.230313mzl4w4u92")
        launch("Open in IntelliJ IDEA", "com.jetbrains.intellij", "com.jetbrains.intellij.ce")
    }

    @ViewBuilder private func launch(_ title: LocalizedStringKey, _ ids: String...) -> some View {
        if let app = ids.lazy.compactMap({ NSWorkspace.shared.urlForApplication(withBundleIdentifier: $0) }).first {
            Button(title) {
                NSWorkspace.shared.open([directory], withApplicationAt: app, configuration: .init()) { _, error in
                    if let error { DispatchQueue.main.async { NSApp.presentError(error) } }
                }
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
        let title = followed ? String(localized: "Unfollow port \(String(port))") : String(localized: "Follow port \(String(port))")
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
                .buttonStyle(.plain).accessibilityLabel("Clear search")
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
        let groups = store.visibleGroups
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
                PortSearchField(prompt: String(localized: "Port, project or process"), text: $store.search, focus: $searching)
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
                                Text("No followed ports or directories yet")
                                if store.rows.isEmpty, let message = store.errorMessage {
                                    Text(verbatim: message).font(.caption).foregroundStyle(PortTheme.muted)
                                }
                            }
                            .frame(maxWidth: .infinity, maxHeight: .infinity)
                        } else if (groups.isEmpty && store.loading) ||
                                    (store.rows.isEmpty && (!showingFollowed || store.errorMessage != nil)) {
                            SnapshotState(store: store)
                                .frame(maxWidth: .infinity, maxHeight: .infinity)
                        } else if showingFollowed && groups.isEmpty {
                            Label(store.errorMessage == nil ? noFollowedPortsMessage : String(localized: "No followed listeners in the last results"),
                                  systemImage: "star")
                                .foregroundStyle(PortTheme.muted)
                                .frame(maxWidth: .infinity, maxHeight: .infinity)
                        } else if groups.isEmpty {
                            VStack(spacing: 9) {
                                Image(systemName: "magnifyingglass").font(.title2).accessibilityHidden(true)
                                Text(store.search.isEmpty ? String(localized: "No listeners in this category") : String(localized: "No matching listeners"))
                                if !store.search.isEmpty {
                                    Button("Clear search") { store.search = ""; searching = true }
                                }
                            }
                            .foregroundStyle(PortTheme.muted)
                            .frame(maxWidth: .infinity, maxHeight: .infinity)
                        } else {
                            ListenerResults(store: store, groups: groups, wide: wide)
                                // Recreate the native table when its filter and selection change together.
                                .id(ListFilter(scope: store.activeScope, search: store.search))
                        }
                    }
                    .portPanel()
                }
                HStack(spacing: 6) {
                    if store.lastRead != nil {
                        let count = groups.reduce(0) { $0 + $1.matchCount }
                        Text(verbatim: store.isSearching ? AppText.matches(count) : AppText.listeners(count))
                            .font(.caption).foregroundStyle(PortTheme.muted).monospacedDigit()
                    }
                    Spacer()
                    LastReadLabel(store: store)
                }
                .padding(.horizontal, 4)
            }
            .padding(.horizontal, 16).padding(.top, 6).padding(.bottom, 10)
        }
        .background(PortTheme.canvas)
        .ignoresSafeArea(.container, edges: .top)
        .frame(minWidth: 610, minHeight: 375)
        .background {
            Button("Search") { searching = true }.keyboardShortcut("f").hidden()
        }
    }

    private var scopePicker: some View {
        Picker("Category", selection: Binding(get: { store.activeScope }, set: { scope in
            store.scope = scope
            store.search = ""
        })) {
            Text("All").tag(ListScope.all)
            Text(String(localized: "scope.followed", defaultValue: "Followed")).tag(ListScope.followed)
            ForEach(RowGroup.allCases, id: \.self) { group in
                Text(verbatim: group.title).tag(ListScope.group(group))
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
        let activePorts = store.listeningPorts
        let port = PortStore.validPort(portText)
        let alreadyFollowed = port.map(store.followedPorts.contains) ?? false
        VStack(alignment: .leading, spacing: 2) {
            HStack(spacing: 8) {
                Text("Port").font(.callout.weight(.medium))
                ScrollView(.horizontal) {
                    LazyHStack(spacing: 4) {
                        ForEach(store.followedPorts.sorted(), id: \.self) { number in
                            followedItem(String(number), active: activePorts.contains(number), description: String(localized: "port \(String(number))")) {
                                store.setPort(number, followed: false)
                            }
                        }
                    }
                }
                TextField("1–65535", text: $portText)
                    .accessibilityLabel("Port number")
                    .frame(width: 72).onSubmit(addPort)
                Button(alreadyFollowed ? String(localized: "Followed") : String(localized: "Add port"), action: addPort)
                    .disabled(port == nil || alreadyFollowed)
            }
            .frame(height: 30)
            if !portText.isEmpty && port == nil {
                Text("Enter a whole number from 1 to 65535")
                    .font(.caption).foregroundStyle(PortTheme.muted)
                    .frame(maxWidth: .infinity, alignment: .trailing)
            }
            HStack(spacing: 8) {
                Text("Directory").font(.callout.weight(.medium))
                ScrollView(.horizontal) {
                    LazyHStack(spacing: 4) {
                        ForEach(store.followedDirectories, id: \.self) { path in
                            followedItem((path as NSString).abbreviatingWithTildeInPath, active: store.directoryHasListener(path), directory: true, description: String(localized: "directory \(path)")) {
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

    private func followedItem(_ title: String, active: Bool?, directory: Bool = false,
                              description: String, remove: @escaping () -> Void) -> some View {
        let known = store.errorMessage == nil && store.lastRead != nil && !store.loading && active != nil
        let status = !known ? String(localized: "Unknown status") : active == true ? String(localized: "Listening")
            : directory ? String(localized: "No match") : String(localized: "No listener")
        return HStack(spacing: 4) {
            Image(systemName: !known ? "questionmark.circle" : active == true ? "checkmark.circle.fill" : "minus.circle")
                .foregroundStyle(known && active == true ? PortTheme.active : PortTheme.muted)
                .accessibilityLabel(status)
            Text(verbatim: title).font(.callout).lineLimit(1).truncationMode(.middle)
            Button(action: remove) {
                Image(systemName: "xmark.circle.fill").foregroundStyle(PortTheme.muted)
            }
            .buttonStyle(.borderless).accessibilityLabel(String(localized: "Stop following \(description)"))
        }
        .frame(maxWidth: 260)
        .padding(.horizontal, 6).padding(.vertical, 2)
        .background(PortTheme.canvas, in: RoundedRectangle(cornerRadius: 5))
        .help(description + " · " + status)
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
        Button("Add directory…", action: chooseDirectory)
    }

    private func chooseDirectory() {
        let panel = NSOpenPanel()
        panel.title = String(localized: "Choose a directory to follow")
        panel.prompt = String(localized: "Follow")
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
                    .help(row.iconPath ?? row.processLabel)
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
    let groups: [ListenerGroup]
    let wide: Bool

    var body: some View {
        let selectedGroup = groups.first { group in group.rows.contains { $0.id == store.selectedID } }
        let selected = selectedGroup?.rows.first { $0.id == store.selectedID }
        let selectedGroupID = selectedGroup?.id
        let selection = Binding<ListenerGroup.ID?>(
            get: { selectedGroupID },
            set: { id in
                guard id != selectedGroupID, let group = groups.first(where: { $0.id == id }) else { return }
                store.selectedID = group.preferred.id
            }
        )

        VStack(spacing: 0) {
            HStack(spacing: ListenerColumns.spacing) {
                Text("Project or source").frame(maxWidth: .infinity, alignment: .leading)
                if wide {
                    Text("Process").frame(width: ListenerColumns.processWidth, alignment: .leading)
                }
                Text("Port").frame(width: ListenerColumns.portWidth(wide: wide), alignment: .trailing)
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
                    if store.isSearching {
                        groupRows(groups, selectedID: selectedGroupID)
                    } else if case .group = store.activeScope {
                        groupRows(groups, selectedID: selectedGroupID)
                    } else {
                        ForEach(RowGroup.allCases, id: \.self) { category in
                            let members = groups.filter { $0.first.group == category }
                            if !members.isEmpty {
                                Section {
                                    groupRows(members, selectedID: selectedGroupID)
                                } header: {
                                    Text(verbatim: category.title)
                                        .font(.caption.weight(.semibold))
                                        .foregroundStyle(PortTheme.muted)
                                }
                            }
                        }
                    }
                }
                .listStyle(.plain).scrollContentBackground(.hidden)
                .tint(PortTheme.accent)
                .environment(\.defaultMinListRowHeight, 39)
                .onAppear(perform: scrollToSelection)
                .onChange(of: selectedGroupID) { _ in scrollToSelection() }
            }
            if let selected, let group = selectedGroup {
                Rectangle().fill(PortTheme.line).frame(height: 1)
                if group.rows.count > 1 {
                    ListenerSelector(group: group, store: store)
                }
                ListenerDetail(row: selected, store: store).id(selected.id)
            }
        }
    }

    private func groupRows(_ groups: [ListenerGroup], selectedID: ListenerGroup.ID?) -> some View {
        ForEach(groups) { group in
            ListenerSummary(group: group, icon: store.icon(for: group),
                            followedCount: group.rows.filter(store.isFollowed).count, wide: wide)
                .padding(.horizontal, 14).padding(.vertical, 4)
                .frame(maxWidth: .infinity, minHeight: 39)
                .background {
                    // The native table insets its hosted cell from the selection on both sides.
                    (group.id == selectedID ? PortTheme.selection : PortTheme.panel)
                        .padding(.horizontal, -8)
                }
                .listRowInsets(EdgeInsets())
                .listenerMenu(for: group.preferred, ports: group.ports, store: store, listeners: group.rows)
                .tag(group.id).id(group.id)
        }
    }
}

struct PortBadge: View {
    let group: ListenerGroup
    let limit: Int

    var body: some View {
        ViewThatFits(in: .horizontal) {
            ForEach((1...limit).reversed(), id: \.self) { count in
                Text(verbatim: group.portSummary(limit: count)).fixedSize()
            }
        }
        .font(.system(size: 12, weight: .semibold, design: .monospaced))
        .foregroundStyle(PortTheme.accent)
        .padding(.horizontal, 7).padding(.vertical, 3)
        .background(PortTheme.accent.opacity(0.10), in: RoundedRectangle(cornerRadius: 6))
    }
}

private struct ListenerSummary: View {
    let group: ListenerGroup
    let icon: NSImage?
    let followedCount: Int
    let wide: Bool

    var body: some View {
        let row = group.preferred
        let allPorts = group.ports.map(String.init).joined(separator: AppText.listSeparator)
        HStack(spacing: ListenerColumns.spacing) {
            ListenerIcon(row: row, icon: icon)
            VStack(alignment: .leading, spacing: 2) {
                HStack(spacing: 5) {
                    Text(verbatim: group.title).font(.system(size: 13, weight: .semibold))
                    if followedCount > 0 {
                        let allFollowed = followedCount == group.rows.count
                        let label = allFollowed ? String(localized: "Followed") : String(localized: "Followed in this group: \(followedCount)")
                        Image(systemName: allFollowed ? "star.fill" : "star.leadinghalf.filled")
                            .font(.caption2).foregroundStyle(PortTheme.accent)
                            .accessibilityLabel(label).help(label)
                    }
                }
                HStack(spacing: 6) {
                    if group.rows.count > 1 {
                        Text(verbatim: AppText.listeners(group.rows.count)).fixedSize()
                    }
                    Text(verbatim: group.location).help(group.location)
                }
                .font(.caption).foregroundStyle(PortTheme.muted)
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            if wide {
                Text(verbatim: Set(group.rows.map(\.processLabel)).sorted().joined(separator: AppText.listSeparator))
                    .font(.callout).foregroundStyle(PortTheme.muted)
                    .frame(width: ListenerColumns.processWidth, alignment: .leading)
            }
            PortBadge(group: group, limit: wide ? 4 : 2)
                .frame(width: ListenerColumns.portWidth(wide: wide), alignment: .trailing)
                .accessibilityLabel(String(localized: "Ports: \(allPorts)"))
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
            Text("Listening address").font(.caption).foregroundStyle(PortTheme.muted)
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
                            .listenerMenu(for: row, ports: [row.port], store: store)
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
                ListenerIcon(row: row, icon: store.icon(for: row))
                Text(verbatim: row.endpoint)
                    .font(.system(.headline, design: .monospaced)).lineLimit(1).truncationMode(.middle)
                    .listenerMenu(for: row, ports: [row.port], store: store)
                Text(verbatim: "\(row.processLabel) · PID \(row.pidLabel)")
                    .font(.callout).foregroundStyle(PortTheme.muted).lineLimit(1)
                Spacer(minLength: 4)
                Button("Evidence") { showingEvidence.toggle() }
                    .popover(isPresented: $showingEvidence) {
                        ScrollView {
                            VStack(alignment: .leading, spacing: 9) {
                                Text("Evidence").font(.headline)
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
                    .accessibilityLabel("Copy full path").help("Copy full path")
                }
                if let url = row.revealURL {
                    Button { NSWorkspace.shared.activateFileViewerSelecting([url]) } label: {
                        Image(systemName: "folder")
                    }
                    .accessibilityLabel("Show in Finder").help("Show in Finder")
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
        .help("Open settings").accessibilityLabel("Settings")
    }
}

@MainActor
struct LastReadLabel: View {
    @ObservedObject var store: PortStore
    var body: some View {
        if let date = store.lastRead {
            let stamp = date.formatted(date: Calendar.current.isDateInToday(date) ? .omitted : .numeric, time: .standard)
            Label {
                Text("Updated \(stamp)")
            } icon: {
                Image(systemName: store.errorMessage == nil ? "clock" : "exclamationmark.triangle")
            }.monospacedDigit().font(.caption).foregroundStyle(PortTheme.muted)
                .lineLimit(1).help(date.formatted(date: .complete, time: .standard))
        }
    }
}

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
        .disabled(store.loading).help("Refresh listeners")
        .accessibilityLabel(store.loading ? String(localized: "Reading listeners") : String(localized: "Refresh"))
    }
}

@MainActor
struct SnapshotState: View {
    @ObservedObject var store: PortStore

    var body: some View {
        VStack(spacing: 9) {
            if store.loading {
                ProgressView().controlSize(.small)
                Text("Reading local listeners…")
            } else if let message = store.errorMessage {
                Image(systemName: "exclamationmark.triangle").foregroundStyle(.orange)
                Text(verbatim: message).textSelection(.enabled)
            } else {
                Image(systemName: "network").font(.title2)
                Text("No TCP listeners visible to the current user")
            }
        }
        .foregroundStyle(PortTheme.muted).multilineTextAlignment(.center).padding(14)
    }
}

struct StaleNotice: View {
    let message: String

    var body: some View {
        Label {
            Text(String(localized: "Refresh failed. Showing previous results. \(message)")).textSelection(.enabled)
        } icon: {
            Image(systemName: "exclamationmark.triangle").foregroundStyle(.orange)
        }
        .font(.callout).padding(.horizontal, 8).padding(.vertical, 4)
    }
}
