import AppKit
import SwiftUI

enum PortAppearance: String, CaseIterable {
    case system, light, dark

    static let defaultsKey = "appearanceMode"

    static var saved: Self {
        UserDefaults.standard.string(forKey: defaultsKey).flatMap(Self.init(rawValue:)) ?? .system
    }

    var title: String {
        switch self {
        case .system: return String(localized: "System")
        case .light: return String(localized: "Light")
        case .dark: return String(localized: "Dark")
        }
    }

    var appearance: NSAppearance? {
        switch self {
        case .system: return nil
        case .light: return NSAppearance(named: .aqua)
        case .dark: return NSAppearance(named: .darkAqua)
        }
    }
}

struct AppearanceSettingsView: View {
    @AppStorage(PortAppearance.defaultsKey) private var mode = PortAppearance.system
    @AppStorage(PortPeekApp.showInDockKey) private var showInDock = false
    @ViewState private var language = PortLanguage.saved
    @ViewState private var restarting = false
    let apply: (PortAppearance) -> Void
    let setDockVisible: (Bool) -> Void
    let restart: (PortLanguage, @escaping () -> Void) -> Void
    let showAbout: () -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            VStack(alignment: .leading, spacing: 6) {
                Text(verbatim: "Language / 语言")
                    .accessibilityHidden(true)
                Picker(selection: $language) {
                    ForEach(PortLanguage.allCases, id: \.self) { choice in
                        Text(verbatim: choice.title).tag(choice)
                    }
                } label: {
                    Text(verbatim: "Language / 语言")
                }
                .labelsHidden()
                .pickerStyle(.segmented)
            }
            HStack {
                Text("Restart to apply the language.")
                    .font(.callout).foregroundStyle(PortTheme.muted)
                Spacer()
                Button("Restart PortPeek") {
                    restarting = true
                    restart(language) { restarting = false }
                }
                .disabled(restarting || language == PortLanguage.saved)
            }
            Divider()
            Picker("Appearance", selection: $mode) {
                ForEach(PortAppearance.allCases, id: \.self) { choice in
                    Text(verbatim: choice.title).tag(choice)
                }
            }
            .pickerStyle(.segmented)
            Text("Used in the main window and menu bar preview.")
                .font(.callout).foregroundStyle(PortTheme.muted)
            Divider()
            Toggle("Show in Dock", isOn: $showInDock)
            Divider()
            HStack {
                if let version = Bundle.main.object(forInfoDictionaryKey: "CFBundleShortVersionString") as? String {
                    Text("Version \(version)")
                        .font(.callout).foregroundStyle(PortTheme.muted)
                }
                Spacer()
                Button("About PortPeek") { showAbout() }
                    .buttonStyle(.link)
                    .font(.callout)
            }
        }
        .padding(20).frame(width: 400)
        .foregroundStyle(PortTheme.ink).background(PortTheme.canvas)
        .onChange(of: mode, perform: apply)
        .onChange(of: showInDock, perform: setDockVisible)
    }
}
