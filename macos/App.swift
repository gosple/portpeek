import AppKit
import SwiftUI

@main
@MainActor
enum PortPeekApp {
    static func main() {
        let app = NSApplication.shared
        let delegate = PortPeekDelegate()
        app.setActivationPolicy(.regular)
        app.delegate = delegate
        withExtendedLifetime(delegate) { app.run() }
    }
}

@MainActor
final class PortPeekDelegate: NSObject, NSApplicationDelegate {
    private let store = PortStore()
    private let popover = NSPopover()
    private var statusItem: NSStatusItem?
    private var mainWindow: NSWindow?

    func applicationDidFinishLaunching(_ notification: Notification) {
        installMenus()
        let item = NSStatusBar.system.statusItem(withLength: NSStatusItem.squareLength)
        statusItem = item
        if let button = item.button {
            button.image = Self.portIcon()
            button.toolTip = "PortPeek"
            button.setAccessibilityLabel("PortPeek")
            button.target = self
            button.action = #selector(togglePopover)
        }
        popover.behavior = .transient
        popover.contentViewController = NSHostingController(rootView: StatusContent(
            store: store,
            openWindow: { [weak self] row in self?.openWindow(selecting: row) },
            quit: { NSApp.terminate(nil) }
        ))
        openWindow(selecting: nil)
    }

    private static func portIcon() -> NSImage {
        let image = NSImage(size: NSSize(width: 18, height: 18), flipped: false) { _ in
            let socket = NSBezierPath()
            socket.lineWidth = 1.6
            socket.lineJoinStyle = .round
            socket.lineCapStyle = .round
            socket.move(to: NSPoint(x: 1.5, y: 14.5))
            for point in [NSPoint(x: 16.5, y: 14.5), NSPoint(x: 16.5, y: 6.5),
                          NSPoint(x: 12.5, y: 6.5), NSPoint(x: 12.5, y: 3.5),
                          NSPoint(x: 5.5, y: 3.5), NSPoint(x: 5.5, y: 6.5),
                          NSPoint(x: 1.5, y: 6.5)] {
                socket.line(to: point)
            }
            socket.close()
            for x in [6, 9, 12] {
                socket.move(to: NSPoint(x: CGFloat(x), y: 14.5))
                socket.line(to: NSPoint(x: CGFloat(x), y: 11))
            }
            NSColor.black.setStroke()
            socket.stroke()
            return true
        }
        image.isTemplate = true
        return image
    }

    func applicationShouldHandleReopen(_ sender: NSApplication, hasVisibleWindows: Bool) -> Bool {
        openWindow(selecting: nil)
        return false
    }

    func applicationShouldTerminateAfterLastWindowClosed(_ sender: NSApplication) -> Bool { false }

    func applicationWillTerminate(_ notification: Notification) {
        popover.close()
        if let statusItem {
            NSStatusBar.system.removeStatusItem(statusItem)
        }
        store.shutdown()
    }

    @objc private func togglePopover() {
        if popover.isShown {
            popover.performClose(nil)
            return
        }
        guard let button = statusItem?.button else { return }
        store.refresh()
        popover.show(relativeTo: button.bounds, of: button, preferredEdge: .minY)
    }

    private func openWindow(selecting row: PortRow?) {
        popover.performClose(nil)
        if let row { store.selectedID = row.id }
        let window = mainWindow ?? makeMainWindow()
        mainWindow = window
        if window.isMiniaturized { window.deminiaturize(nil) }
        window.makeKeyAndOrderFront(nil)
        if #available(macOS 14.0, *) {
            NSApp.activate()
        } else {
            NSApp.activate(ignoringOtherApps: true)
        }
        store.refresh()
    }

    private func makeMainWindow() -> NSWindow {
        let frame = NSRect(x: 0, y: 0, width: 860, height: 550)
        let window = NSWindow(contentRect: frame,
                              styleMask: [.titled, .closable, .miniaturizable, .resizable],
                              backing: .buffered, defer: false)
        window.title = "PortPeek"
        window.isReleasedWhenClosed = false
        let content = NSHostingController(rootView: WindowContent(store: store))
        content.sizingOptions = []
        window.contentViewController = content
        window.contentMinSize = NSSize(width: 610, height: 375)
        window.setContentSize(frame.size)
        window.center()
        window.setFrameAutosaveName("PortPeek.MainWindow")
        return window
    }

    @objc private func showMainWindow() { openWindow(selecting: nil) }
    @objc private func refresh() { store.refresh() }

    private func installMenus() {
        let menuBar = NSMenu()
        let app = NSMenu(title: "PortPeek")
        app.addItem(withTitle: "关于 PortPeek", action: #selector(NSApplication.orderFrontStandardAboutPanel(_:)), keyEquivalent: "")
        app.addItem(.separator())
        app.addItem(withTitle: "隐藏 PortPeek", action: #selector(NSApplication.hide(_:)), keyEquivalent: "h")
        app.addItem(withTitle: "退出 PortPeek", action: #selector(NSApplication.terminate(_:)), keyEquivalent: "q")
        menuBar.addItem(withTitle: "PortPeek", action: nil, keyEquivalent: "").submenu = app

        let edit = NSMenu(title: "编辑")
        edit.addItem(withTitle: "剪切", action: #selector(NSText.cut(_:)), keyEquivalent: "x")
        edit.addItem(withTitle: "复制", action: #selector(NSText.copy(_:)), keyEquivalent: "c")
        edit.addItem(withTitle: "粘贴", action: #selector(NSText.paste(_:)), keyEquivalent: "v")
        edit.addItem(withTitle: "全选", action: #selector(NSText.selectAll(_:)), keyEquivalent: "a")
        menuBar.addItem(withTitle: "编辑", action: nil, keyEquivalent: "").submenu = edit

        let window = NSMenu(title: "窗口")
        window.addItem(withTitle: "显示端口列表", action: #selector(showMainWindow), keyEquivalent: "0").target = self
        window.addItem(withTitle: "刷新", action: #selector(refresh), keyEquivalent: "r").target = self
        window.addItem(.separator())
        window.addItem(withTitle: "最小化", action: #selector(NSWindow.performMiniaturize(_:)), keyEquivalent: "m")
        window.addItem(withTitle: "关闭窗口", action: #selector(NSWindow.performClose(_:)), keyEquivalent: "w")
        menuBar.addItem(withTitle: "窗口", action: nil, keyEquivalent: "").submenu = window

        NSApp.mainMenu = menuBar
        NSApp.windowsMenu = window
    }
}
