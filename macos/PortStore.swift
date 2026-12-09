import Combine
import Foundation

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

    var displayOrder: Int {
        switch projectKind {
        case "project", "workspace": return 0
        case "script": return 1
        case "directory": return 2
        case "application": return 3
        default: return 4
        }
    }
}

@MainActor
final class PortStore: ObservableObject {
    @Published private(set) var rows: [PortRow] = []
    @Published var selectedID: String?
    @Published var search = "" { didSet { selectVisibleRow() } }
    @Published var group: RowGroup? { didSet { selectVisibleRow() } }
    @Published private(set) var loading = false
    @Published private(set) var errorMessage: String?

    private let helperURL: URL
    private var active: Process?
    private var deadline: Task<Void, Never>?

    init(helperURL: URL = Bundle.main.bundleURL.appendingPathComponent("Contents/Helpers/portpeek")) {
        self.helperURL = helperURL
    }

    var visibleRows: [PortRow] {
        let term = search.trimmingCharacters(in: .whitespacesAndNewlines)
        return rows.filter { (group == nil || $0.group == group) && $0.matches(term) }
    }

    private func selectVisibleRow() {
        let visible = visibleRows
        if !visible.contains(where: { $0.id == selectedID }) {
            selectedID = visible.first?.id
        }
    }

    func showInWindow(_ row: PortRow) {
        if let group, group != row.group { self.group = nil }
        if !row.matches(search.trimmingCharacters(in: .whitespacesAndNewlines)) { search = "" }
        selectedID = row.id
    }

    // Both windows share a single snapshot, including the last good one
    // when a refresh fails. Only execute the helper shipped in this bundle.
    func refresh() {
        guard active == nil else { return }
        let child = Process()
        let pipe = Pipe()
        child.executableURL = helperURL
        child.arguments = ["--snapshot-json"]
        child.standardInput = FileHandle.nullDevice
        child.standardOutput = pipe
        child.standardError = pipe
        do {
            try child.run()
        } catch {
            errorMessage = "无法启动应用内的端口查询程序。请重新打开完整的 PortPeek.app。"
            return
        }
        active = child
        loading = true
        errorMessage = nil
        deadline = Task { [weak self] in
            do { try await Task.sleep(nanoseconds: 25_000_000_000) } catch { return }
            guard let self, self.active === child, child.isRunning else { return }
            self.shutdown()
            self.errorMessage = "等待端口查询超时，可以再刷新一次。"
        }
        DispatchQueue.global(qos: .userInitiated).async { [weak self] in
            // Drain while the child runs, even for snapshots larger than the pipe buffer.
            let data = pipe.fileHandleForReading.readDataToEndOfFile()
            child.waitUntilExit()
            let snapshot = child.terminationStatus == 0
                ? try? JSONDecoder().decode([PortRow].self, from: data).sorted {
                    ($0.displayOrder, $0.port, $0.address, $0.pid, $0.id)
                        < ($1.displayOrder, $1.port, $1.address, $1.pid, $1.id)
                } : nil
            DispatchQueue.main.async { [weak self] in
                guard let self, self.active === child else { return }
                self.active = nil
                self.loading = false
                self.deadline?.cancel()
                self.deadline = nil
                if let snapshot {
                    self.rows = snapshot
                    self.selectVisibleRow()
                } else if child.terminationStatus == 0 {
                    self.errorMessage = "无法识别查询程序返回的监听列表。"
                } else {
                    let detail = String(decoding: data.prefix(512), as: UTF8.self)
                        .trimmingCharacters(in: .whitespacesAndNewlines)
                    self.errorMessage = detail.hasPrefix("读取 TCP 监听列表失败。")
                        ? detail : "端口查询未完成，可以再刷新一次。"
                }
            }
        }
    }

    func shutdown() {
        deadline?.cancel()
        deadline = nil
        if let active, active.isRunning { active.terminate() }
        active = nil
        loading = false
    }
}
