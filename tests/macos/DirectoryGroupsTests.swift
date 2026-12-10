import Foundation

private struct Failure: Error, CustomStringConvertible {
    let description: String
    init(_ message: String) { description = message }
}

private func check(_ condition: @autoclosure () -> Bool, _ message: String) throws {
    if !condition() { throw Failure(message) }
}

@main
private enum DirectoryGroupsTests {
    // PortStore launches the test executable in helper mode to read a controlled
    // snapshot. This exercises its production decoding, sorting and selection.
    private static let helper = URL(fileURLWithPath: CommandLine.arguments[0]).standardizedFileURL
    private static var fixture: URL {
        helper.deletingLastPathComponent().appendingPathComponent("snapshot.json")
    }

    private static func row(_ id: String, _ port: Int, _ pid: Int, _ name: String,
                            _ kind: String, _ path: String, _ address: String = "127.0.0.1") -> [String: Any] {
        ["id": id, "port": port, "pid": pid, "name": name, "address": address,
         "projectKind": kind, "projectLabel": (path as NSString).lastPathComponent,
         "projectPath": path, "projectHint": path, "evidence": ["evidence-\(id)"]]
    }

    @MainActor private static func load(_ snapshot: [[String: Any]], into store: PortStore) async throws {
        try JSONSerialization.data(withJSONObject: snapshot).write(to: fixture, options: .atomic)
        store.refresh()
        for _ in 0..<500 {
            if !store.loading { break }
            try await Task.sleep(nanoseconds: 20_000_000)
        }
        try check(!store.loading, "Timed out waiting for snapshot")
        if let message = store.errorMessage { throw Failure(message) }
        try check(store.rows.count == snapshot.count, "Lost records during snapshot refresh")
    }

    @MainActor static func main() async throws {
        if CommandLine.arguments.dropFirst().first == "--snapshot-json" {
            FileHandle.standardOutput.write(try Data(contentsOf: fixture))
            return
        }
        let suite = "PortPeek.DirectoryGroupsTests.\(UUID().uuidString)"
        guard let defaults = UserDefaults(suiteName: suite) else { throw Failure("Cannot isolate preferences") }
        let store = PortStore(helperURL: helper, defaults: defaults)
        defer {
            store.shutdown()
            defaults.removePersistentDomain(forName: suite)
        }

        let directory = "/fixtures/work/service"
        let child = directory + "/ui"
        let namesake = "/fixtures/other/service"
        var frontend = row("web", 8899, 101, "node", "workspace", directory)
        frontend["applicationPath"] = "/Applications/Test Editor.app"
        var backend = row("api", 19989, 102, "java", "workspace", directory, "::1")
        let other = [row("ui", 9001, 103, "node", "project", child),
                     row("other", 9002, 104, "java", "directory", namesake)]
        try await load([frontend, backend] + other, into: store)
        store.scope = .group(.projects)
        let initial = store.visibleGroups
        guard let group = initial.first(where: { $0.id == .directory(directory) }) else {
            throw Failure("Missing directory group for shared workspace")
        }
        try check(Set(initial.map(\.id)) == [.directory(directory), .directory(child), .directory(namesake)],
                  "Parent, child and unrelated namesake should each occupy one row")
        try check(initial.count == 3 && group.rows.count == 2 && Set(group.ports) == [8899, 19989],
                  "Directory count or its direct listener count is incorrect")
        try check(group.rows.map(\.id) == ["web", "api"], "Different runtimes or app bundles split the group")
        try check(group.rows.map(\.endpoint) == ["127.0.0.1:8899", "[::1]:19989"] &&
                  group.rows.map(\.processLabel) == ["node", "java"] && group.rows.map(\.pid) == [101, 102] &&
                  group.rows.map(\.evidence) == [["evidence-web"], ["evidence-api"]],
                  "Missing per-listener address, PID, process or evidence")

        store.search = "19989"
        guard let hit = store.visibleGroups.first else { throw Failure("No port search result") }
        try check(store.visibleGroups.count == 1 && hit.id == group.id && hit.matchCount == 1 &&
                  hit.preferred.id == "api" && store.selectedID == "api" && Set(hit.ports) == [8899, 19989],
                  "Port search must select its match and retain the other directory listener")
        let menu = ListenerGroup.grouped(store.rows, matching: "19989")
        try check(menu.count == 1 && menu[0].id == hit.id && menu[0].preferred.id == "api" &&
                  menu[0].rows.map(\.id) == hit.rows.map(\.id), "Menu and main window disagree on port search")
        try check(hit.portSummary(limit: 1).hasPrefix("19989"), "A narrow column hid the matching port")
        store.selectedID = "web"
        try await load([frontend, backend] + other, into: store)
        try check(store.selectedID == "web", "Refresh lost a manually selected sibling while searching")
        store.showInWindow(hit.preferred)
        try check(store.search.isEmpty && store.selectedID == "api", "Opening a menu match lost the selected endpoint")

        store.setPort(8899, followed: true)
        store.scope = .followed
        try check(store.visibleGroups.count == 1 && store.visibleGroups[0].rows.map(\.id) == ["web"],
                  "Following one port must not follow its sibling")
        store.scope = .group(.projects)
        store.setPort(8899, followed: false)

        // Both listeners disappear and come back with different PIDs and evidence.
        // Another directory sorts first so a fallback to the first row would fail.
        store.selectedID = "api"
        frontend = row("web-new", 28899, 201, "node", "project", directory)
        backend = row("api-new", 29989, 202, "java", "script", directory)
        try await load(other + [frontend, backend], into: store)
        guard let selected = store.rows.first(where: { $0.id == store.selectedID }) else {
            throw Failure("Lost selection on process restart")
        }
        try check(ListenerGroup.ID(selected) == group.id, "Restart changed selected directory")
        try check(store.visibleGroups.first(where: { $0.id == group.id })?.rows.count == 2,
                  "Different directory evidence kinds split the restarted group")
        print("PASS: macOS directory groups, per-listener details, search, follows and refresh")
    }
}
