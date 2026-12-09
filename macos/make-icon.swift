import CoreGraphics
import Foundation
import ImageIO
import UniformTypeIdentifiers

// Draw the jack directly at each output size so that the contacts stay legible
// in Finder's 16-point list as well as in large Dock icons.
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

    let tile = roundedRect(CGRect(x: 99, y: 102, width: 826, height: 826), radius: 188)
    context.saveGState()
    context.setShadow(offset: CGSize(width: 0, height: -10 * scale), blur: 17 * scale,
                      color: color(0, 0.06, 0.10, 0.32))
    context.setFillColor(color(0.04, 0.16, 0.20))
    context.addPath(tile)
    context.fillPath()
    context.restoreGState()
    gradient(context, in: tile, from: CGPoint(x: 220, y: 924), to: CGPoint(x: 714, y: 94),
             colors: [color(0.13, 0.40, 0.42), color(0.055, 0.23, 0.28), color(0.035, 0.12, 0.19)])

    let rim = roundedRect(CGRect(x: 209, y: 310, width: 606, height: 418), radius: 64)
    gradient(context, in: rim, from: CGPoint(x: 430, y: 728), to: CGPoint(x: 575, y: 310),
             colors: [color(0.92, 1, 0.97), color(0.74, 0.90, 0.88), color(0.49, 0.72, 0.72)])
    // Step down at the center to leave room for the connector's locking tab.
    let jack = CGMutablePath()
    jack.move(to: CGPoint(x: 284, y: 659))
    jack.addLine(to: CGPoint(x: 740, y: 659))
    jack.addLine(to: CGPoint(x: 740, y: 445))
    jack.addLine(to: CGPoint(x: 640, y: 445))
    jack.addLine(to: CGPoint(x: 640, y: 412))
    jack.addLine(to: CGPoint(x: 592, y: 412))
    jack.addLine(to: CGPoint(x: 592, y: 375))
    jack.addLine(to: CGPoint(x: 432, y: 375))
    jack.addLine(to: CGPoint(x: 432, y: 412))
    jack.addLine(to: CGPoint(x: 384, y: 412))
    jack.addLine(to: CGPoint(x: 384, y: 445))
    jack.addLine(to: CGPoint(x: 284, y: 445))
    jack.closeSubpath()
    gradient(context, in: jack, from: CGPoint(x: 512, y: 659), to: CGPoint(x: 512, y: 375),
             colors: [color(0.015, 0.07, 0.09), color(0.08, 0.22, 0.25)])

    let count = size <= 32 ? 4 : 8
    let pitch = 404 / CGFloat(count)
    for index in 0..<count {
        let pin = CGRect(x: 310 + (CGFloat(index) + 0.25) * pitch, y: 571,
                         width: pitch * 0.5, height: 88)
        context.setFillColor(color(0.98, 0.80, 0.42))
        context.fill(pin)
    }
    if size >= 64 {
        context.setFillColor(color(0.035, 0.32, 0.30))
        context.addPath(roundedRect(CGRect(x: 278, y: 368, width: 57, height: 15), radius: 7))
        context.fillPath()
        context.setFillColor(color(0.11, 0.75, 0.56))
        context.addPath(roundedRect(CGRect(x: 280, y: 370, width: 53, height: 11), radius: 5))
        context.fillPath()
    }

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
