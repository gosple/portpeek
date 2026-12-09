import AppKit
import Darwin

/// The open file owns the lock. A crash releases it, so the file can stay in place.
final class DesktopInstance {
    private static let bundleID = Bundle.main.bundleIdentifier ?? "io.github.gosple.portpeek"
    static let reopenNotification = Notification.Name(bundleID + ".showMainWindow")
    private static let restartArgument = "--portpeek-relaunch-after"
    private let lock: FileHandle

    private init(lock: FileHandle) { self.lock = lock }

    static func acquire() throws -> DesktopInstance? {
        // On a language restart the old process must finish unregistering its menu bar
        // item before its successor starts AppKit. A crash also reparents the child.
        let arguments = CommandLine.arguments
        if arguments.count == 3, arguments[1] == restartArgument,
           let launcher = pid_t(arguments[2]), launcher > 1 {
            while getppid() == launcher { usleep(25_000) }
        }
        let support = try FileManager.default.url(for: .applicationSupportDirectory, in: .userDomainMask,
                                                  appropriateFor: nil, create: true)
        let folder = support.appendingPathComponent(bundleID, isDirectory: true)
        try FileManager.default.createDirectory(at: folder, withIntermediateDirectories: true)
        let path = folder.appendingPathComponent("desktop.lock").path
        let fd = open(path, O_CREAT | O_RDWR | O_NOFOLLOW | O_CLOEXEC, 0o600)
        guard fd >= 0 else { throw POSIXError(.init(rawValue: errno) ?? .EIO) }
        let file = FileHandle(fileDescriptor: fd, closeOnDealloc: true)
        guard flock(fd, LOCK_EX | LOCK_NB) == 0 else {
            if errno == EWOULDBLOCK { return nil }
            throw POSIXError(.init(rawValue: errno) ?? .EIO)
        }
        return DesktopInstance(lock: file)
    }

    func startReplacement() throws {
        guard let executable = Bundle.main.executableURL else { throw CocoaError(.fileNoSuchFile) }
        let replacement = Process()
        replacement.executableURL = executable
        replacement.arguments = [Self.restartArgument, String(getpid())]
        replacement.standardInput = FileHandle.nullDevice
        try replacement.run()
    }
}
