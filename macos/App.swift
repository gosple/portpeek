import AppKit
import SwiftUI

@main
@MainActor
enum PortPeekApp {
    static let showInDockKey = "showInDock"

    static func main() {
        let instance: DesktopInstance
        do {
            guard let acquired = try DesktopInstance.acquire() else {
                DistributedNotificationCenter.default().postNotificationName(DesktopInstance.reopenNotification,
                    object: nil, userInfo: ["showFollowed": CommandLine.arguments.contains("--show-followed")],
                    deliverImmediately: true)
                return
            }
            instance = acquired
        } catch {
            NSAlert(error: error).runModal()
            return
        }
        let app = NSApplication.shared
        let delegate = PortPeekDelegate(instance: instance)
        setDockVisible(UserDefaults.standard.bool(forKey: showInDockKey))
        app.delegate = delegate
        withExtendedLifetime(delegate) { app.run() }
    }

    static func setDockVisible(_ visible: Bool) {
        NSApp.setActivationPolicy(visible ? .regular : .accessory)
    }
}

@MainActor
final class PortPeekDelegate: NSObject, NSApplicationDelegate, NSPopoverDelegate {
    private let instance: DesktopInstance
    private let store = PortStore()
    private let popover = NSPopover()
    private var statusItem: NSStatusItem?
    private var mainWindow: NSWindow?
    private var settingsWindow: NSWindow?
    private var aboutWindow: NSWindow?
    private var appearanceObservation: NSKeyValueObservation?
    private var localClickMonitor: Any?
    private var outsideClickMonitor: Any?
    private var becameActiveAt = ProcessInfo.processInfo.systemUptime
    private var raisedByReopen = false

    init(instance: DesktopInstance) { self.instance = instance }

    func applicationDidFinishLaunching(_ notification: Notification) {
        DistributedNotificationCenter.default().addObserver(self, selector: #selector(anotherInstanceOpened(_:)),
            name: DesktopInstance.reopenNotification, object: nil, suspensionBehavior: .deliverImmediately)
        if CommandLine.arguments.contains("--show-followed") { store.scope = .followed }
        applyAppearance(.saved)
        // A popover anchored to the menu bar can inherit its vibrant appearance.
        // Keep it in step with the app even when macOS changes modes mid-session.
        appearanceObservation = NSApp.observe(\.effectiveAppearance) { [weak self] _, _ in
            DispatchQueue.main.async {
                self?.popover.appearance = NSApp.effectiveAppearance
            }
        }
        installMenus()
        let item = NSStatusBar.system.statusItem(withLength: NSStatusItem.squareLength)
        statusItem = item
        if let button = item.button {
            if let image = PortMark.template {
                button.image = image
            } else {
                button.title = "[:]"
            }
            button.toolTip = "PortPeek"
            button.setAccessibilityLabel("PortPeek")
            button.target = self
            button.action = #selector(togglePopover)
            button.sendAction(on: .leftMouseDown)
        }
        // AppKit's transient dismissal can run before the status item's action
        // and reopen a popover the user just clicked to close.
        popover.behavior = .applicationDefined
        popover.animates = false
        popover.delegate = self
        openWindow(selecting: nil)
    }

    func applicationDidBecomeActive(_ notification: Notification) {
        becameActiveAt = ProcessInfo.processInfo.systemUptime
    }

    func applicationDidResignActive(_ notification: Notification) {
        raisedByReopen = false
    }

    func applicationShouldHandleReopen(_ sender: NSApplication, hasVisibleWindows: Bool) -> Bool {
        // Opening the app again from Finder should always reveal its window in menu bar mode.
        guard sender.activationPolicy() == .regular else {
            openWindow(selecting: nil)
            return false
        }
        // A Dock click can activate the app before delivering the reopen event.
        // Compare its mouse-down time to the activation, so that the first click
        // from another app raises this window and a second click hides it.
        let clickAge = CGEventSource.secondsSinceLastEventType(.combinedSessionState, eventType: .leftMouseDown)
        let activeAge = ProcessInfo.processInfo.systemUptime - becameActiveAt
        // Keyboard and accessibility activation can issue two reopen requests
        // without creating a new mouse-down event.
        if let window = mainWindow, window.isVisible, !window.isMiniaturized,
           window.isKeyWindow, sender.isActive, clickAge < activeAge || raisedByReopen {
            popover.close()
            window.orderOut(nil)
            sender.hide(nil)
            return false
        }
        openWindow(selecting: nil)
        raisedByReopen = true
        return false
    }

    func applicationShouldTerminateAfterLastWindowClosed(_ sender: NSApplication) -> Bool { false }

    func applicationWillTerminate(_ notification: Notification) {
        DistributedNotificationCenter.default().removeObserver(self)
        popover.close()
        removeDismissMonitors()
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
        // A reused hosting controller retains the previous search after the popover closes.
        popover.contentViewController = NSHostingController(rootView: StatusContent(
            store: store,
            openWindow: { [weak self] row in self?.openWindow(selecting: row) },
            quit: { NSApp.terminate(nil) },
            openSettings: { [weak self] in self?.showSettings() }
        ))
        // AppKit positions the popover before SwiftUI lays out its content.
        popover.contentSize = StatusContent.size
        popover.appearance = NSApp.effectiveAppearance
        store.refresh()
        popover.show(relativeTo: button.bounds, of: button, preferredEdge: .minY)
        popover.contentViewController?.view.window?.makeKey()
        if !NSApp.isActive {
            if #available(macOS 14.0, *) { NSApp.activate() }
            else { NSApp.activate(ignoringOtherApps: true) }
        }
        installDismissMonitors()
    }

    private var pointerIsOnStatusItem: Bool {
        guard let button = statusItem?.button, let window = button.window else { return false }
        return window.convertToScreen(button.convert(button.bounds, to: nil)).contains(NSEvent.mouseLocation)
    }

    private func installDismissMonitors() {
        removeDismissMonitors()
        let clicks: NSEvent.EventTypeMask = [.leftMouseDown, .rightMouseDown, .otherMouseDown]
        localClickMonitor = NSEvent.addLocalMonitorForEvents(matching: clicks.union(.keyDown)) { [weak self] event in
            guard let self else { return event }
            if event.type == .keyDown {
                if event.keyCode == 53 { self.popover.close(); return nil }
            } else if event.window !== self.popover.contentViewController?.view.window {
                let button = self.statusItem?.button
                let onButton = button.map { event.window === $0.window && $0.bounds.contains($0.convert(event.locationInWindow, from: nil)) } ?? false
                if !onButton { self.popover.close() }
            }
            return event
        }
        outsideClickMonitor = NSEvent.addGlobalMonitorForEvents(matching: clicks) { [weak self] _ in
            guard let self, !self.pointerIsOnStatusItem else { return }
            self.popover.close()
        }
    }

    func popoverDidClose(_ notification: Notification) { removeDismissMonitors() }

    private func removeDismissMonitors() {
        if let localClickMonitor { NSEvent.removeMonitor(localClickMonitor); self.localClickMonitor = nil }
        if let outsideClickMonitor { NSEvent.removeMonitor(outsideClickMonitor); self.outsideClickMonitor = nil }
    }

    private func openWindow(selecting row: PortRow?) {
        popover.performClose(nil)
        if let row { store.showInWindow(row) }
        let window = mainWindow ?? makeMainWindow()
        mainWindow = window
        bringToFront(window)
        store.refresh()
    }

    private func bringToFront(_ window: NSWindow) {
        if window.isMiniaturized { window.deminiaturize(nil) }
        window.makeKeyAndOrderFront(nil)
        if #available(macOS 14.0, *) {
            NSApp.activate()
        } else {
            NSApp.activate(ignoringOtherApps: true)
        }
    }

    private func makeMainWindow() -> NSWindow {
        let frame = NSRect(x: 0, y: 0, width: 880, height: 560)
        let window = NSWindow(contentRect: frame,
                              styleMask: [.titled, .closable, .miniaturizable, .resizable, .fullSizeContentView],
                              backing: .buffered, defer: false)
        window.title = "PortPeek"
        window.titleVisibility = .hidden
        window.titlebarAppearsTransparent = true
        window.isReleasedWhenClosed = false
        let content = NSHostingController(rootView: WindowContent(store: store, openSettings: { [weak self] in
            self?.showSettings()
        }))
        content.sizingOptions = [.minSize]
        window.contentViewController = content
        window.setContentSize(frame.size)
        window.center()
        window.setFrameAutosaveName("PortPeek.MainWindow")
        return window
    }

    @objc private func showMainWindow() { openWindow(selecting: nil) }
    @objc private func anotherInstanceOpened(_ notification: Notification) {
        if notification.userInfo?["showFollowed"] as? Bool == true { store.scope = .followed }
        showMainWindow()
    }
    @objc private func refresh() { store.refresh() }

    private func applyAppearance(_ mode: PortAppearance) {
        NSApp.appearance = mode.appearance
        popover.appearance = NSApp.effectiveAppearance
    }

    @objc private func showSettings() {
        popover.performClose(nil)
        if let settingsWindow {
            bringToFront(settingsWindow)
            return
        }
        let view = AppearanceSettingsView(apply: { [weak self] mode in
            self?.applyAppearance(mode)
        }, setDockVisible: { [weak self] visible in
            PortPeekApp.setDockVisible(visible)
            if let self, let window = self.settingsWindow { self.bringToFront(window) }
        }, restart: { [weak self] language, onFailure in self?.restartForLanguage(language, onFailure: onFailure) },
           showAbout: { [weak self] in self?.showAbout() })
        let controller = NSHostingController(rootView: view)
        let window = NSWindow(contentViewController: controller)
        window.styleMask = [.titled, .closable]
        window.title = String(localized: "PortPeek Settings")
        window.isReleasedWhenClosed = false
        window.center()
        settingsWindow = window
        bringToFront(window)
    }

    @objc private func showAbout() {
        popover.performClose(nil)
        if let aboutWindow {
            bringToFront(aboutWindow)
            return
        }
        let controller = NSHostingController(rootView: AboutView())
        let window = NSWindow(contentViewController: controller)
        window.styleMask = [.titled, .closable]
        window.title = String(localized: "About PortPeek")
        window.isReleasedWhenClosed = false
        window.center()
        aboutWindow = window
        bringToFront(window)
    }

    private func restartForLanguage(_ language: PortLanguage, onFailure: @escaping () -> Void) {
        language.save()
        do {
            try instance.startReplacement()
            NSApp.terminate(nil)
        } catch {
            onFailure()
            let alert = NSAlert()
            alert.messageText = String(localized: "Quit and reopen PortPeek to apply the language.")
            alert.runModal()
        }
    }

    private func installMenus() {
        let menuBar = NSMenu()
        let app = NSMenu(title: "PortPeek")
        app.addItem(withTitle: String(localized: "About PortPeek"), action: #selector(showAbout), keyEquivalent: "").target = self
        app.addItem(.separator())
        app.addItem(withTitle: String(localized: "Settings…"), action: #selector(showSettings), keyEquivalent: ",").target = self
        app.addItem(.separator())
        app.addItem(withTitle: String(localized: "Hide PortPeek"), action: #selector(NSApplication.hide(_:)), keyEquivalent: "h")
        app.addItem(withTitle: String(localized: "Quit PortPeek"), action: #selector(NSApplication.terminate(_:)), keyEquivalent: "q")
        menuBar.addItem(withTitle: "PortPeek", action: nil, keyEquivalent: "").submenu = app

        let edit = NSMenu(title: String(localized: "Edit"))
        edit.addItem(withTitle: String(localized: "Cut"), action: #selector(NSText.cut(_:)), keyEquivalent: "x")
        edit.addItem(withTitle: String(localized: "Copy"), action: #selector(NSText.copy(_:)), keyEquivalent: "c")
        edit.addItem(withTitle: String(localized: "Paste"), action: #selector(NSText.paste(_:)), keyEquivalent: "v")
        edit.addItem(withTitle: String(localized: "Select All"), action: #selector(NSText.selectAll(_:)), keyEquivalent: "a")
        menuBar.addItem(withTitle: String(localized: "Edit"), action: nil, keyEquivalent: "").submenu = edit

        let window = NSMenu(title: String(localized: "Window"))
        window.addItem(withTitle: String(localized: "Show Port List"), action: #selector(showMainWindow), keyEquivalent: "0").target = self
        window.addItem(withTitle: String(localized: "Refresh"), action: #selector(refresh), keyEquivalent: "r").target = self
        window.addItem(.separator())
        window.addItem(withTitle: String(localized: "Minimize"), action: #selector(NSWindow.performMiniaturize(_:)), keyEquivalent: "m")
        window.addItem(withTitle: String(localized: "Close Window"), action: #selector(NSWindow.performClose(_:)), keyEquivalent: "w")
        menuBar.addItem(withTitle: String(localized: "Window"), action: nil, keyEquivalent: "").submenu = window

        NSApp.mainMenu = menuBar
        NSApp.windowsMenu = window
    }
}
