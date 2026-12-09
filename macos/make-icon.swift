import Foundation
import ImageIO
import UniformTypeIdentifiers

// The 16, 32 and 1024px PNGs are direct exports of assets/portpeek.svg.
// Use rsvg-convert -w SIZE -h SIZE assets/portpeek.svg -o OUTPUT to refresh them.
func readPNG(_ path: String, size: Int) throws -> (data: Data, source: CGImageSource) {
    let data = try Data(contentsOf: URL(fileURLWithPath: path))
    guard let source = CGImageSourceCreateWithData(data as CFData, nil),
          CGImageSourceGetType(source) as String? == UTType.png.identifier,
          let properties = CGImageSourceCopyPropertiesAtIndex(source, 0, nil) as? [CFString: Any],
          properties[kCGImagePropertyPixelWidth] as? Int == size,
          properties[kCGImagePropertyPixelHeight] as? Int == size
    else { throw CocoaError(.fileReadCorruptFile) }
    return (data, source)
}

func iconPNG(_ source: CGImageSource, size: Int) throws -> Data {
    // At tray sizes a second sampling pass softens the two one-pixel dots.
    if size == 16 || size == 32 {
        return try readPNG("assets/portpeek-\(size).png", size: size).data
    }
    let options: [CFString: Any] = [
        kCGImageSourceCreateThumbnailFromImageAlways: true,
        kCGImageSourceThumbnailMaxPixelSize: size,
    ]
    let data = NSMutableData()
    guard let image = CGImageSourceCreateThumbnailAtIndex(source, 0, options as CFDictionary),
          image.width == size, image.height == size,
          let target = CGImageDestinationCreateWithData(data, UTType.png.identifier as CFString, 1, nil)
    else { throw CocoaError(.fileWriteUnknown) }
    CGImageDestinationAddImage(target, image, nil)
    guard CGImageDestinationFinalize(target) else { throw CocoaError(.fileWriteUnknown) }
    return data as Data
}

@main
enum IconGenerator {
    static func main() throws {
        let args = CommandLine.arguments
        guard (2...3).contains(args.count) else {
            FileHandle.standardError.write(Data("Usage (from repository root): make-icon <iconset-directory> [windows.ico]\n".utf8))
            exit(2)
        }
        let master = try readPNG("docs/icon.png", size: 1024)

        let directory = URL(fileURLWithPath: args[1], isDirectory: true)
        try FileManager.default.createDirectory(at: directory, withIntermediateDirectories: true)
        for points in [16, 32, 128, 256, 512] {
            for density in 1...2 {
                let size = points * density
                let suffix = density == 2 ? "@2x" : ""
                let name = "icon_\(points)x\(points)\(suffix).png"
                let png = try size == 1024 ? master.data : iconPNG(master.source, size: size)
                try png.write(to: directory.appendingPathComponent(name), options: .atomic)
            }
        }
        if args.count == 3 {
            try windowsIcon(from: master.source, to: URL(fileURLWithPath: args[2]))
        }
    }
}

// Vista and later accept PNG entries inside ICO; the directory encodes 256 as 0.
func windowsIcon(from source: CGImageSource, to output: URL) throws {
    let sizes = [16, 20, 24, 32, 48, 64, 128, 256]
    let images = try sizes.map { try iconPNG(source, size: $0) }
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
    try ico.write(to: output, options: .atomic)
}
