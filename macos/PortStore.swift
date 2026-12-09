import Combine
import Foundation

struct PortRow: Identifiable, Decodable {
    let id: String
    let address: String
    let port: Int
    let pid: Int
    let name: String
    let projectHint: String
    let evidence: [String]
}

@MainActor
final class PortStore: ObservableObject {
    @Published private(set) var rows: [PortRow] = []
    @Published var selectedID: String?
    @Published private(set) var loading = false
    @Published private(set) var errorMessage: String?

    private let helperURL: URL
    private var active: Process?
    private var deadline: Task<Void, Never>?

    init(helperURL: URL = Bundle.main.bundleURL.appendingPathComponent("Contents/Helpers/portpeek")) {
        self.helperURL = helperURL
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
                ? try? JSONDecoder().decode([PortRow].self, from: data) : nil
            DispatchQueue.main.async { [weak self] in
                guard let self, self.active === child else { return }
                self.active = nil
                self.loading = false
                self.deadline?.cancel()
                self.deadline = nil
                if let snapshot {
                    let firstLoad = self.rows.isEmpty
                    self.rows = snapshot
                    if let selected = self.selectedID, !snapshot.contains(where: { $0.id == selected }) {
                        self.selectedID = nil
                    } else if firstLoad && self.selectedID == nil {
                        self.selectedID = snapshot.first?.id
                    }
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
