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
        case .system: return "跟随系统"
        case .light: return "浅色"
        case .dark: return "深色"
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
    let apply: (PortAppearance) -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            Picker("外观", selection: $mode) {
                ForEach(PortAppearance.allCases, id: \.self) { choice in
                    Text(verbatim: choice.title).tag(choice)
                }
            }
            .pickerStyle(.segmented)
            Text("主窗口和菜单栏预览共用这个设置。")
                .font(.callout).foregroundStyle(PortTheme.muted)
        }
        .padding(20).frame(width: 340)
        .foregroundStyle(PortTheme.ink).background(PortTheme.canvas)
        .onChange(of: mode, perform: apply)
    }
}
