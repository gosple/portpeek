import Foundation

enum PortLanguage: CaseIterable {
    case system, english, simplifiedChinese

    private static let preferencesKey = "AppleLanguages"

    static var saved: Self {
        // The normal defaults lookup also inherits the user's global languages.
        // Only an entry in PortPeek's own domain is an explicit override.
        guard let id = Bundle.main.bundleIdentifier,
              let preferences = UserDefaults.standard.persistentDomain(forName: id),
              let languages = preferences[preferencesKey] as? [String], !languages.isEmpty
        else { return .system }
        let resolved = Bundle.preferredLocalizations(from: ["en", "zh-Hans"], forPreferences: languages)
        return resolved.first == "zh-Hans" ? .simplifiedChinese : .english
    }

    var title: String {
        switch self {
        case .system: return String(localized: "Follow system")
        case .english: return "English"
        case .simplifiedChinese: return "简体中文"
        }
    }

    func save() {
        switch self {
        case .system: UserDefaults.standard.removeObject(forKey: Self.preferencesKey)
        case .english: UserDefaults.standard.set(["en"], forKey: Self.preferencesKey)
        case .simplifiedChinese: UserDefaults.standard.set(["zh-Hans"], forKey: Self.preferencesKey)
        }
        // Flush the preference before the app restarts and loads its language.
        UserDefaults.standard.synchronize()
    }
}

enum AppText {
    // The helper runs outside the app bundle and cannot see its per-app language.
    static let helperLanguage = Bundle.main.preferredLocalizations.first == "zh-Hans" ? "zh-CN" : "en"
    static let listSeparator = String(localized: "list.separator", defaultValue: ", ")

    static func listeners(_ count: Int) -> String {
        String.localizedStringWithFormat(NSLocalizedString("listener.count", comment: "Number of TCP listeners"), count)
    }

    static func matches(_ count: Int) -> String {
        String.localizedStringWithFormat(NSLocalizedString("match.count", comment: "Number of search results"), count)
    }
}
