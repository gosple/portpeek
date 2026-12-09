import AppKit

@MainActor
enum PortMark {
    static let template: NSImage? = {
        guard let url = Bundle.main.url(forResource: "PortPeekTemplate", withExtension: "svg"),
              let image = NSImage(contentsOf: url) else { return nil }
        image.isTemplate = true
        return image
    }()
}
