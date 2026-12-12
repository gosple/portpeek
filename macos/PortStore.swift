import AppKit
import Combine
import Darwin
import Foundation

private enum ListenerIconSource: Equatable {
    case application(String)
    case runtime(String)
}

struct PortRow: Identifiable, Decodable {
    let id: String
    let address: String
    let port: Int
    let pid: Int
    let name: String
    let projectKind: String
    let projectPath: String?
    let projectLabel: String
    let projectHint: String
    let evidence: [String]
    let applicationPath: String?
    let runtimeIcon: String?

    var iconPath: String? {
        // Older helpers only included the bundle path for application rows.
        guard let path = applicationPath ?? (projectKind == "application" ? projectPath : nil),
              path.hasPrefix("/"), (path as NSString).pathExtension.lowercased() == "app" else { return nil }
        return path
    }

    fileprivate var iconSource: ListenerIconSource? {
        if let iconPath { return .application(iconPath) }
        return runtimeIcon.map(ListenerIconSource.runtime)
    }

    var displayOrder: Int {
        switch projectKind {
        case "project", "workspace": return 0
        case "script": return 1
        case "directory": return 2
        case "application": return 3
        case "executable" where group == .applications: return 3
        default: return 4
        }
    }
}

struct ListenerGroup: Identifiable {
    enum ID: Hashable {
        case directory(String)
        case bundle(kind: String, path: String)
        case process(group: RowGroup, pid: Int)
        case listener(String)

        init(_ row: PortRow) {
            let bundle = row.iconPath
            if row.group == .projects {
                if let path = row.projectPath, path.hasPrefix("/"), path != "/" {
                    // Group the reported full path, keeping the evidence and owner on each endpoint.
                    self = .directory(path)
                    return
                }
            } else if let bundle {
                self = .bundle(kind: row.group == .applications ? "application" : row.projectKind, path: bundle)
                return
            }
            self = row.pid > 0 ? .process(group: row.group, pid: row.pid) : .listener(row.id)
        }
    }

    let id: ID
    private(set) var rows: [PortRow]
    private(set) var matchCount = 0
    private var firstMatch: PortRow?
    private var rank = Int.max
    var first: PortRow { rows[0] }
    var preferred: PortRow { firstMatch ?? first }

    var ports: [Int] {
        var seen = Set<Int>()
        return rows.compactMap { seen.insert($0.port).inserted ? $0.port : nil }
    }

    func portSummary(limit: Int) -> String {
        var ports = ports
        if let firstMatch, let index = ports.firstIndex(of: firstMatch.port), index > 0 {
            ports.remove(at: index)
            ports.insert(firstMatch.port, at: 0)
        }
        let shown = ports.prefix(limit).map(String.init).joined(separator: AppText.listSeparator)
        return ports.count > limit ? "\(shown) +\(ports.count - limit)" : shown
    }

    var title: String {
        if first.group == .applications, first.projectKind == "executable",
           let application = rows.first(where: { $0.projectKind == "application" }) {
            return application.title
        }
        if rows.count > 1, first.group == .processes, case let .bundle(_, path) = id {
            return (path as NSString).lastPathComponent
        }
        return first.title
    }

    var location: String {
        if case let .directory(path) = id, rows.count > 1 || first.projectKind == "project" {
            return (path as NSString).abbreviatingWithTildeInPath
        }
        if rows.count > 1, first.group == .processes, first.projectKind != "forwarder",
           case let .bundle(_, path) = id {
            return (path as NSString).abbreviatingWithTildeInPath
        }
        return first.location
    }

    static func grouped(_ rows: [PortRow], matching term: String = "") -> [ListenerGroup] {
        var groups = [ListenerGroup]()
        var indices = [ID: Int]()
        for row in rows {
            let id = ID(row)
            let rank = row.searchRank(term)
            // Searching a directory finds the group and opens the matching endpoint,
            // while leaving its other listeners available in the selector.
            if rank == nil {
                guard case .directory = id else { continue }
            }
            let index: Int
            if let existing = indices[id] {
                index = existing
            } else {
                index = groups.count
                indices[id] = index
                groups.append(ListenerGroup(id: id, rows: []))
            }
            groups[index].rows.append(row)
            if let rank {
                groups[index].matchCount += 1
                if !term.isEmpty && rank < groups[index].rank {
                    groups[index].rank = rank
                    groups[index].firstMatch = row
                }
            }
        }
        return term.isEmpty ? groups : groups.filter { $0.matchCount > 0 }.sorted { $0.rank < $1.rank }
    }

    // Only visible directories participate, so a search or section never gains extra rows.
    static func parentsBeforeChildren(_ groups: [ListenerGroup]) -> [ListenerGroup] {
        var directories = [String: Int]()
        for (i, group) in groups.enumerated() {
            if case let .directory(path) = group.id { directories[path] = i }
        }
        guard directories.count > 1 else { return groups }

        var parents = [Int: Int]()
        for (path, i) in directories {
            var ancestor = (path as NSString).deletingLastPathComponent
            while !ancestor.isEmpty && ancestor != "/" {
                if let parent = directories[ancestor] {
                    parents[i] = parent
                    break
                }
                ancestor = (ancestor as NSString).deletingLastPathComponent
            }
        }
        guard !parents.isEmpty else { return groups }

        // The earliest member in the original order sets the position of its whole branch.
        var seen = Set<Int>(), roots = [Int](), children = [Int: [Int]]()
        for i in groups.indices {
            var node = i
            while seen.insert(node).inserted {
                guard let parent = parents[node] else { roots.append(node); break }
                children[parent, default: []].append(node)
                node = parent
            }
        }
        var ordered = [ListenerGroup](), pending = Array(roots.reversed())
        ordered.reserveCapacity(groups.count)
        while let node = pending.popLast() {
            ordered.append(groups[node])
            if let branch = children[node] { pending.append(contentsOf: branch.reversed()) }
        }
        return ordered
    }
}

// Comparing directory identities also handles case-sensitive volumes and symlink aliases.
private struct DirectoryIdentity: Hashable {
    let device: dev_t
    let inode: ino_t

    init?(_ path: String) {
        var info = stat()
        guard fstatat(AT_FDCWD, path, &info, 0) == 0, info.st_mode & S_IFMT == S_IFDIR else { return nil }
        device = info.st_dev
        inode = info.st_ino
    }
}

private struct ProjectDirectory {
    let identity: DirectoryIdentity
    let ancestors: Set<DirectoryIdentity>
}

private func projectDirectories(for rows: [PortRow]) -> [String: ProjectDirectory] {
    var result: [String: ProjectDirectory] = [:]
    var cache: [String: ProjectDirectory] = [:]
    func directory(_ path: String) -> ProjectDirectory? {
        if let known = cache[path] { return known }
        guard let identity = DirectoryIdentity(path) else { return nil }
        let parent = (path as NSString).deletingLastPathComponent
        var ancestors: Set<DirectoryIdentity> = []
        if parent != path, let parentDirectory = directory(parent) {
            ancestors = parentDirectory.ancestors
            ancestors.insert(parentDirectory.identity)
        }
        let location = ProjectDirectory(identity: identity, ancestors: ancestors)
        cache[path] = location
        return location
    }
    let paths = Set(rows.lazy.filter { $0.group == .projects }.compactMap(\.projectPath))
    for path in paths where path.hasPrefix("/") {
        let url = URL(fileURLWithPath: path, isDirectory: true).resolvingSymlinksInPath()
        result[path] = directory(url.path)
    }
    return result
}

enum ListScope: Hashable {
    case all
    case followed
    case group(RowGroup)
}

struct RowFollowTarget {
    let url: URL
    let directlyFollowedPath: String?
    let hasFollowedParent: Bool
}

@MainActor
final class PortStore: ObservableObject {
    @Published private(set) var rows: [PortRow] = []
    @Published private(set) var followedDirectories: [String]
    @Published private(set) var followedPorts: Set<Int>
    @Published private var icons: [String: NSImage] = [:]
    @Published var selectedID: String?
    @Published var search = "" { didSet { selectVisibleRow(requireMatch: true) } }
    @Published var scope: ListScope = .all { didSet { selectVisibleRow() } }
    @Published private(set) var lastRead: Date?
    @Published private(set) var loading = false
    @Published private(set) var errorMessage: String?

    private let helperURL: URL
    private let defaults: UserDefaults
    private static let directoriesKey = "followedDirectories"
    private static let portsKey = "followedPorts"
    private var directoryIDs: [String: DirectoryIdentity] = [:]
    private var directoriesByPath: [String: ProjectDirectory] = [:]
    private var followedDirectoryRowIDs: Set<String> = []
    private var active: Process?
    private var deadline: Task<Void, Never>?
    private var iconTask: Task<Void, Never>?

    init(helperURL: URL = Bundle.main.bundleURL.appendingPathComponent("Contents/Helpers/portpeek"),
         defaults: UserDefaults = .standard) {
        self.helperURL = helperURL
        self.defaults = defaults
        self.followedDirectories = defaults.stringArray(forKey: Self.directoriesKey) ?? []
        let savedPorts = defaults.array(forKey: Self.portsKey) ?? []
        self.followedPorts = Set(savedPorts.compactMap { $0 as? Int }.filter { (1...65535).contains($0) })
    }

    var listeningPorts: Set<Int> { Set(rows.map(\.port)) }

    var idleFollowedPorts: [Int] {
        guard lastRead != nil, errorMessage == nil, !loading else { return [] }
        return followedPorts.subtracting(listeningPorts).sorted()
    }

    func directoryHasListener(_ path: String) -> Bool? {
        guard let id = directoryIDs[path] else { return nil }
        return directoriesByPath.values.contains { $0.identity == id || $0.ancestors.contains(id) }
    }

    var hasFollows: Bool { !followedDirectories.isEmpty || !followedPorts.isEmpty }

    nonisolated static func validPort(_ text: String) -> Int? {
        let digits = text.trimmingCharacters(in: .whitespacesAndNewlines)
        guard digits.utf8.allSatisfy({ (48...57).contains($0) }),
              let port = UInt16(digits), port > 0 else { return nil }
        return Int(port)
    }

    func setPort(_ port: Int, followed: Bool) {
        guard (1...65535).contains(port), followedPorts.contains(port) != followed else { return }
        if followed { followedPorts.insert(port) }
        else { followedPorts.remove(port) }
        defaults.set(followedPorts.sorted(), forKey: Self.portsKey)
        applyRows(rows)
    }

    func addFollowedDirectory(_ url: URL) {
        guard url.isFileURL else { return }
        let path = url.standardizedFileURL.path
        guard !followedDirectories.contains(path), let id = DirectoryIdentity(path) else { return }
        for existing in followedDirectories where (directoryIDs[existing] ?? DirectoryIdentity(existing)) == id { return }
        directoryIDs[path] = id
        followedDirectories.append(path)
        persistFollowedDirectories()
    }

    func removeFollowedDirectory(_ path: String) {
        guard followedDirectories.contains(path) else { return }
        directoryIDs.removeValue(forKey: path)
        followedDirectories.removeAll { $0 == path }
        persistFollowedDirectories()
    }

    private func persistFollowedDirectories() {
        defaults.set(followedDirectories, forKey: Self.directoriesKey)
        applyRows(rows)
    }

    func isFollowed(_ row: PortRow) -> Bool {
        followedPorts.contains(row.port) || followedDirectoryRowIDs.contains(row.id)
    }

    func followTarget(for row: PortRow) -> RowFollowTarget? {
        guard row.group == .projects, let path = row.projectPath, path != "/",
              let directory = directoriesByPath[path] else { return nil }
        let direct = followedDirectories.first { directoryIDs[$0] == directory.identity }
        let parent = directoryIDs.values.contains(where: directory.ancestors.contains)
        return RowFollowTarget(url: URL(fileURLWithPath: path, isDirectory: true),
                               directlyFollowedPath: direct, hasFollowedParent: parent)
    }

    private func applyRows(_ snapshot: [PortRow]) {
        let previousGroup = rows.first { $0.id == selectedID }.map { ListenerGroup.ID($0) }
        let watched = Set(directoryIDs.values)
        followedDirectoryRowIDs = Set(snapshot.compactMap { row in
            guard row.group == .projects, let path = row.projectPath, let directory = directoriesByPath[path],
                  watched.contains(directory.identity) || !directory.ancestors.isDisjoint(with: watched) else { return nil }
            return row.id
        })
        rows = snapshot.sorted { a, b in
            let aFollowed = isFollowed(a), bFollowed = isFollowed(b)
            if aFollowed != bFollowed { return aFollowed }
            return (a.displayOrder, a.port, a.address, a.pid, a.id) < (b.displayOrder, b.port, b.address, b.pid, b.id)
        }
        selectVisibleRow(preferredGroup: previousGroup)
    }

    private var searchTerm: String {
        search.trimmingCharacters(in: .whitespacesAndNewlines)
    }

    var isSearching: Bool { !searchTerm.isEmpty }
    var activeScope: ListScope { searchTerm.isEmpty ? scope : .all }

    private func scopeIncludes(_ row: PortRow) -> Bool {
        switch scope {
        case .all: return true
        case .followed: return isFollowed(row)
        case .group(let group): return row.group == group
        }
    }

    var visibleGroups: [ListenerGroup] {
        let candidates = activeScope == .all ? rows : rows.filter(scopeIncludes)
        let groups = ListenerGroup.grouped(candidates, matching: searchTerm)
        return searchTerm.isEmpty ? ListenerGroup.parentsBeforeChildren(groups) : groups
    }

    private func selectVisibleRow(preferredGroup: ListenerGroup.ID? = nil, requireMatch: Bool = false) {
        let groups = visibleGroups
        if requireMatch && isSearching {
            selectedID = groups.first?.preferred.id
            return
        }
        if groups.contains(where: { $0.rows.contains(where: { $0.id == selectedID }) }) { return }
        let siblingGroup = preferredGroup.flatMap { id in groups.first { $0.id == id } }
        selectedID = (siblingGroup ?? groups.first)?.preferred.id
    }

    func showInWindow(_ row: PortRow) {
        let groupID = ListenerGroup.ID(row)
        let hidesGroupMembers = scope == .followed && rows.contains {
            !isFollowed($0) && ListenerGroup.ID($0) == groupID
        }
        if !scopeIncludes(row) || hidesGroupMembers { scope = .all }
        // The menu bar opens the whole group, even when only one endpoint matched a search.
        if !search.isEmpty { search = "" }
        selectedID = row.id
    }

    func icon(for row: PortRow) -> NSImage? {
        switch row.iconSource {
        case let .application(path): return icons[path]
        case let .runtime(name): return Self.runtimeIcons[name]
        case nil: return nil
        }
    }

    func icon(for group: ListenerGroup) -> NSImage? {
        let first = group.first
        guard let source = first.iconSource,
              group.rows.dropFirst().allSatisfy({ $0.iconSource == source }) else { return nil }
        return icon(for: first)
    }

    private static let runtimeIcons: [String: NSImage] = {
        var images: [String: NSImage] = [:]
        for name in ["node", "java", "python"] {
            if let url = Bundle.main.url(forResource: name, withExtension: "png", subdirectory: "runtime-icons") {
                images[name] = NSImage(contentsOf: url)
            }
        }
        return images
    }()

    private func refreshIcons(for rows: [PortRow]) {
        iconTask?.cancel()
        let paths = Set(rows.compactMap(\.iconPath))
        if icons.keys.contains(where: { !paths.contains($0) }) {
            icons = icons.filter { paths.contains($0.key) }
        }
        let missing = paths.subtracting(icons.keys)
        guard !missing.isEmpty else { return }
        // Publish listeners immediately. Finder may take longer to read a bundle on another volume.
        iconTask = Task.detached(priority: .utility) { [weak self] in
            var result: [String: NSImage] = [:]
            for path in missing {
                guard !Task.isCancelled else { return }
                guard path.hasPrefix("/") else { continue }
                let url = URL(fileURLWithPath: path, isDirectory: true)
                guard url.pathExtension.lowercased() == "app",
                      let info = try? url.resourceValues(forKeys: [.isApplicationKey, .isDirectoryKey]),
                      info.isApplication == true, info.isDirectory == true else { continue }
                result[path] = NSWorkspace.shared.icon(forFile: path)
            }
            await self?.applyIcons(result)
        }
    }

    private func applyIcons(_ result: [String: NSImage]) {
        guard !Task.isCancelled, !result.isEmpty else { return }
        icons.merge(result) { _, new in new }
    }

    // Both windows share a single snapshot, including the last good one
    // when a refresh fails. Only execute the helper shipped in this bundle.
    func refresh() {
        guard active == nil else { return }
        let child = Process()
        let pipe = Pipe()
        child.executableURL = helperURL
        child.arguments = ["--snapshot-json"]
        var environment = ProcessInfo.processInfo.environment
        environment["PORTPEEK_LANG"] = AppText.helperLanguage
        child.environment = environment
        child.standardInput = FileHandle.nullDevice
        child.standardOutput = pipe
        child.standardError = pipe
        do {
            try child.run()
        } catch {
            errorMessage = String(localized: "Could not start the query helper. Reopen the complete PortPeek.app bundle.")
            return
        }
        active = child
        loading = true
        errorMessage = nil
        deadline = Task { [weak self] in
            do { try await Task.sleep(nanoseconds: 25_000_000_000) } catch { return }
            guard let self, self.active === child, child.isRunning else { return }
            self.shutdown()
            self.errorMessage = String(localized: "The query timed out. Refresh to try again.")
        }
        let watchedPaths = followedDirectories
        DispatchQueue.global(qos: .userInitiated).async { [weak self] in
            // Drain while the child runs, even for snapshots larger than the pipe buffer.
            let data = pipe.fileHandleForReading.readDataToEndOfFile()
            child.waitUntilExit()
            let snapshot = child.terminationStatus == 0
                ? try? JSONDecoder().decode([PortRow].self, from: data) : nil
            let directories = projectDirectories(for: snapshot ?? [])
            let watchedIDs = watchedPaths.map { DirectoryIdentity($0) }
            DispatchQueue.main.async { [weak self] in
                guard let self, self.active === child else { return }
                self.active = nil
                self.loading = false
                self.deadline?.cancel()
                self.deadline = nil
                if let snapshot {
                    self.directoriesByPath = directories
                    for (path, identity) in zip(watchedPaths, watchedIDs) where self.followedDirectories.contains(path) {
                        self.directoryIDs[path] = identity
                    }
                    self.lastRead = Date()
                    self.applyRows(snapshot)
                    self.refreshIcons(for: snapshot)
                } else if child.terminationStatus == 0 {
                    self.errorMessage = String(localized: "The query helper returned an unreadable listener list.")
                } else {
                    let detail = String(decoding: data.prefix(512), as: UTF8.self)
                        .trimmingCharacters(in: .whitespacesAndNewlines)
                    self.errorMessage = child.terminationReason == .exit && child.terminationStatus == 1 && !detail.isEmpty
                        ? detail : String(localized: "The query did not finish. Refresh to try again.")
                }
            }
        }
    }

    func shutdown() {
        iconTask?.cancel()
        deadline?.cancel()
        deadline = nil
        if let active, active.isRunning { active.terminate() }
        active = nil
        loading = false
    }
}
