import AppKit
import Darwin

/// The open file owns the lock. A crash releases it, so the file can stay in place.
final class DesktopInstance {
    private static let bundleID = Bundle.main.bundleIdentifier ?? "io.github.gosple.portpeek"
    static let reopenNotification = Notification.Name(bundleID + ".showMainWindow")
    private static let inheritedLockArgument = "--portpeek-instance-fd="
    private let lock: FileHandle

    private init(lock: FileHandle) { self.lock = lock }

    static func acquire() throws -> DesktopInstance? {
        let support = try FileManager.default.url(for: .applicationSupportDirectory, in: .userDomainMask,
                                                  appropriateFor: nil, create: true)
        let folder = support.appendingPathComponent(bundleID, isDirectory: true)
        try FileManager.default.createDirectory(at: folder, withIntermediateDirectories: true)
        let path = folder.appendingPathComponent("desktop.lock").path
        let fd = inheritedLock(at: path) ?? open(path, O_CREAT | O_RDWR | O_NOFOLLOW | O_CLOEXEC, 0o600)
        guard fd >= 0 else { throw POSIXError(.init(rawValue: errno) ?? .EIO) }
        let file = FileHandle(fileDescriptor: fd, closeOnDealloc: true)
        guard flock(fd, LOCK_EX | LOCK_NB) == 0 else {
            if errno == EWOULDBLOCK { return nil }
            throw POSIXError(.init(rawValue: errno) ?? .EIO)
        }
        // Query helpers must never prolong the lock after the desktop app quits.
        guard fcntl(fd, F_SETFD, FD_CLOEXEC) == 0 else { throw POSIXError(.init(rawValue: errno) ?? .EIO) }
        return DesktopInstance(lock: file)
    }

    private static func inheritedLock(at path: String) -> Int32? {
        guard let arg = CommandLine.arguments.dropFirst().first(where: { $0.hasPrefix(inheritedLockArgument) }),
              let fd = Int32(arg.dropFirst(inheritedLockArgument.count)), fd > STDERR_FILENO else { return nil }
        var inherited = stat(), expected = stat()
        guard fstat(fd, &inherited) == 0, lstat(path, &expected) == 0,
              inherited.st_dev == expected.st_dev, inherited.st_ino == expected.st_ino else { return nil }
        return fd
    }

    /// A language change needs fresh bundles and SwiftUI state. Replace this process
    /// so its PID and exclusive lock survive. A failed exec leaves the current UI running.
    func restart() {
        let fd = lock.fileDescriptor
        guard let path = Bundle.main.executablePath, fcntl(fd, F_SETFD, 0) == 0 else { return }
        defer { _ = fcntl(fd, F_SETFD, FD_CLOEXEC) }
        let argument = Self.inheritedLockArgument + String(fd)
        path.withCString { executable in
            argument.withCString { option in
                var argv = [UnsafeMutablePointer(mutating: executable), UnsafeMutablePointer(mutating: option), nil]
                _ = execv(executable, &argv)
            }
        }
    }
}
