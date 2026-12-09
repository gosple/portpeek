import CoreGraphics
import Foundation
import ImageIO
import UniformTypeIdentifiers

// Render the open P and its probe tip directly at every size, including tray icons.
let colorSpace = CGColorSpace(name: CGColorSpace.sRGB)!

func color(_ red: CGFloat, _ green: CGFloat, _ blue: CGFloat, _ alpha: CGFloat = 1) -> CGColor {
    CGColor(srgbRed: red, green: green, blue: blue, alpha: alpha)
}

func roundedRect(_ rect: CGRect, radius: CGFloat) -> CGPath {
    CGPath(roundedRect: rect, cornerWidth: radius, cornerHeight: radius, transform: nil)
}

func gradient(_ context: CGContext, in path: CGPath, from start: CGPoint, to end: CGPoint,
              colors: [CGColor]) {
    context.saveGState()
    context.addPath(path)
    context.clip()
    let ramp = CGGradient(colorsSpace: colorSpace, colors: colors as CFArray, locations: nil)!
    context.drawLinearGradient(ramp, start: start, end: end,
                               options: [.drawsBeforeStartLocation, .drawsAfterEndLocation])
    context.restoreGState()
}

func icon(_ size: Int, to url: URL) throws {
    let context = CGContext(data: nil, width: size, height: size, bitsPerComponent: 8,
                            bytesPerRow: size * 4, space: colorSpace,
                            bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue)!
    let scale = CGFloat(size) / 1024
    context.scaleBy(x: scale, y: scale)

    let inset: CGFloat = size <= 32 ? 32 : 84
    let tile = roundedRect(CGRect(x: inset, y: inset, width: 1024 - 2 * inset, height: 1024 - 2 * inset), radius: 196)
    gradient(context, in: tile, from: CGPoint(x: 240, y: 905), to: CGPoint(x: 780, y: 124),
             colors: [color(1.0, 0.78, 0.28), color(1.0, 0.52, 0.18)])
    let probe = CGMutablePath()
    probe.move(to: CGPoint(x: 346, y: 277))
    probe.addLine(to: CGPoint(x: 346, y: 736))
    probe.addLine(to: CGPoint(x: 566, y: 736))
    probe.addCurve(to: CGPoint(x: 700, y: 613), control1: CGPoint(x: 656, y: 736), control2: CGPoint(x: 700, y: 683))
    probe.addCurve(to: CGPoint(x: 565, y: 494), control1: CGPoint(x: 700, y: 539), control2: CGPoint(x: 646, y: 494))
    probe.addLine(to: CGPoint(x: 522, y: 494))
    let ink = color(0.15, 0.10, 0.075)
    context.setStrokeColor(ink)
    context.setLineWidth(size <= 24 ? 91 : 86)
    context.setLineCap(.round)
    context.setLineJoin(.round)
    context.addPath(probe)
    context.strokePath()
    context.setFillColor(ink)
    context.fillEllipse(in: CGRect(x: 486, y: 430, width: 128, height: 128))

    guard let image = context.makeImage(),
          let target = CGImageDestinationCreateWithURL(url as CFURL, UTType.png.identifier as CFString, 1, nil)
    else { throw CocoaError(.fileWriteUnknown) }
    CGImageDestinationAddImage(target, image, nil)
    guard CGImageDestinationFinalize(target) else { throw CocoaError(.fileWriteUnknown) }
}

let directory = URL(fileURLWithPath: CommandLine.arguments[1], isDirectory: true)
try FileManager.default.createDirectory(at: directory, withIntermediateDirectories: true)
for points in [16, 32, 128, 256, 512] {
    for density in 1...2 {
        let suffix = density == 2 ? "@2x" : ""
        let name = "icon_\(points)x\(points)\(suffix).png"
        try icon(points * density, to: directory.appendingPathComponent(name))
    }
}

// Optional second output keeps the Windows resource in sync with the Dock icon.
// Vista and later accept PNG entries inside ICO; dimensions of 256 are encoded as 0.
if CommandLine.arguments.count == 3 {
    let sizes = [16, 20, 24, 32, 48, 64, 128, 256]
    var images = [Data]()
    for size in sizes {
        let url = directory.appendingPathComponent("tray-\(size).png")
        try icon(size, to: url)
        images.append(try Data(contentsOf: url))
        try FileManager.default.removeItem(at: url)
    }
    var ico = Data()
    func appendLE<T: FixedWidthInteger>(_ value: T) {
        var little = value.littleEndian
        withUnsafeBytes(of: &little) { ico.append(contentsOf: $0) }
    }
    appendLE(UInt16(0))
    appendLE(UInt16(1))
    appendLE(UInt16(sizes.count))
    var offset = 6 + 16 * sizes.count
    for (size, image) in zip(sizes, images) {
        let dimension = UInt8(truncatingIfNeeded: size)
        ico.append(contentsOf: [dimension, dimension, 0, 0])
        appendLE(UInt16(1))
        appendLE(UInt16(32))
        appendLE(UInt32(image.count))
        appendLE(UInt32(offset))
        offset += image.count
    }
    for image in images { ico.append(image) }
    try ico.write(to: URL(fileURLWithPath: CommandLine.arguments[2]), options: .atomic)
}
