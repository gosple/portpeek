import AppKit
import SwiftUI

enum PortPeekAbout {
    static let website = URL(string: "https://github.com/gosple/portpeek")!
    static let issues = URL(string: "https://github.com/gosple/portpeek/issues")!
    static let releases = URL(string: "https://github.com/gosple/portpeek/releases")!

    static var version: String {
        Bundle.main.object(forInfoDictionaryKey: "CFBundleShortVersionString") as? String ?? ""
    }

    static let licenseText = """
    MIT License

    Copyright (c) 2026 PortPeek Contributors

    Permission is hereby granted, free of charge, to any person obtaining a copy
    of this software and associated documentation files (the "Software"), to deal
    in the Software without restriction, including without limitation the rights
    to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
    copies of the Software, and to permit persons to whom the Software is
    furnished to do so, subject to the following conditions:

    The above copyright notice and this permission notice shall be included in all
    copies or substantial portions of the Software.

    THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
    IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
    FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
    AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
    LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
    OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
    SOFTWARE.
    """
}

struct AboutView: View {
    @ViewState private var showingLicense = false

    var body: some View {
        VStack(spacing: 0) {
            VStack(spacing: 6) {
                Image(nsImage: NSApp.applicationIconImage)
                    .resizable()
                    .interpolation(.high)
                    .frame(width: 76, height: 76)
                    .accessibilityHidden(true)
                Text(verbatim: "PortPeek")
                    .font(.system(size: 24, weight: .semibold))
                Text("See which project is running on which port.")
                    .font(.callout)
                    .foregroundStyle(PortTheme.muted)
            }
            .padding(.top, 26)
            .padding(.bottom, 20)

            VStack(spacing: 0) {
                AboutRow("Version", detail: nil) {
                    Text(verbatim: PortPeekAbout.version)
                        .font(.body.monospacedDigit())
                        .foregroundStyle(PortTheme.muted)
                    Button("Check for updates") { NSWorkspace.shared.open(PortPeekAbout.releases) }
                        .buttonStyle(.link)
                }
                Divider()
                AboutRow("Project homepage", detail: "github.com/gosple/portpeek") {
                    Button("Open") { NSWorkspace.shared.open(PortPeekAbout.website) }
                        .buttonStyle(.link)
                }
                Divider()
                AboutRow("Report an issue", detail: "github.com/gosple/portpeek/issues") {
                    Button("Open") { NSWorkspace.shared.open(PortPeekAbout.issues) }
                        .buttonStyle(.link)
                }
                Divider()
                AboutRow("Open-source license", detail: "MIT License") {
                    Button("View") { showingLicense = true }
                        .buttonStyle(.link)
                }
            }
            .background(PortTheme.panel)
            .clipShape(RoundedRectangle(cornerRadius: 10))
            .overlay(RoundedRectangle(cornerRadius: 10).stroke(PortTheme.line, lineWidth: 1))

            Text("PortPeek is free and open source software.")
                .font(.caption)
                .foregroundStyle(PortTheme.muted)
                .padding(.top, 14)
            Text("Copyright © 2026 PortPeek Contributors")
                .font(.caption)
                .foregroundStyle(PortTheme.muted)
                .padding(.top, 3)
        }
        .padding(.horizontal, 24)
        .padding(.bottom, 20)
        .frame(width: 400)
        .foregroundStyle(PortTheme.ink)
        .background(PortTheme.canvas)
        .sheet(isPresented: $showingLicense) {
            LicenseView(text: PortPeekAbout.licenseText)
        }
    }
}

private struct AboutRow<Accessory: View>: View {
    let title: LocalizedStringKey
    let detail: String?
    let accessory: () -> Accessory

    init(_ title: LocalizedStringKey, detail: String?, @ViewBuilder accessory: @escaping () -> Accessory) {
        self.title = title
        self.detail = detail
        self.accessory = accessory
    }

    var body: some View {
        HStack(alignment: .center, spacing: 12) {
            VStack(alignment: .leading, spacing: 2) {
                Text(title).font(.body)
                if let detail {
                    Text(verbatim: detail).font(.caption).foregroundStyle(PortTheme.muted)
                }
            }
            Spacer(minLength: 12)
            accessory()
        }
        .padding(.horizontal, 14)
        .padding(.vertical, 9)
        .frame(minHeight: 48)
    }
}

private struct LicenseView: View {
    @Environment(\.dismiss) private var dismiss
    let text: String

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            HStack {
                Text("Open-source license").font(.title3.weight(.semibold))
                Spacer()
                Button("Close") { dismiss() }.keyboardShortcut(.cancelAction)
            }
            ScrollView {
                Text(verbatim: text)
                    .font(.system(.caption, design: .monospaced))
                    .textSelection(.enabled)
                    .frame(maxWidth: .infinity, alignment: .leading)
            }
        }
        .padding(20)
        .frame(width: 560, height: 460)
        .background(PortTheme.canvas)
    }
}
