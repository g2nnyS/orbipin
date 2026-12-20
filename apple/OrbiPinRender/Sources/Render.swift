import AppKit
import ImageIO
import OrbiPinCore
import OrbiPinUI
import SwiftUI
import UniformTypeIdentifiers

@main
struct Render {
    @MainActor
    static func main() {
        let args = Array(CommandLine.arguments.dropFirst())
        if args == ["--help"] || args == ["-h"] { print(Options.usage); return }
        do {
            let options = try Options(args)
            let cards = try PreviewInput.decode(options.read())
            let manifest = try render(cards, to: options.directory, appearances: options.appearances)
            print("Rendered \(manifest.images.count) PNGs. Open overview.png or read manifest.json.")
        } catch {
            let message = (error as? PreviewError)?.description ?? "Check the input file and output directory."
            FileHandle.standardError.write(Data("orbipin-render: \(message)\n".utf8))
            exit(1)
        }
    }

    @MainActor
    static func render(_ cards: [Card], to directory: URL, appearances: [Appearance]) throws -> Manifest {
        try FileManager.default.createDirectory(at: directory, withIntermediateDirectories: true)
        var index = Manifest()
        var sheets: [CGImage] = []
        for (offset, card) in cards.enumerated() {
            let number = offset + 1
            let sheet = try autoreleasepool {
                let panels = try appearances.map { appearance in
                    var frames: [ViewVariant: CGImage] = [:]
                    for family in PreviewFamily.allCases {
                        guard let surface = family.surface(in: card) else { continue }
                        for size in family.sizes {
                            let variant = size.variant
                            if (variant == .menuBar || variant == .widgetExtraLarge),
                               surface.view.variants?[variant] == nil { continue }
                            let frame = PreviewFrame(card: card, surface: surface, family: family, size: size)
                                .environment(\.colorScheme, appearance == .dark ? .dark : .light)
                            let image = try snapshot(frame, scale: 2)
                            frames[variant] = image
                            let name = String(format: "%02d-", number) + label(variant) + "-\(appearance.rawValue).png"
                            try writePNG(image, to: directory.appending(path: name))
                            index.images.append(.init(file: name, card: number, appearance: appearance.rawValue,
                                                       variant: variant.rawValue, width: image.width, height: image.height))
                        }
                    }
                    return PreviewPanel(title: card.title, number: number, appearance: appearance, frames: frames)
                }
                return try snapshot(HStack(spacing: 0) {
                    ForEach(panels.indices, id: \.self) { panels[$0] }
                }, scale: cards.count == 1 ? 2 : 1)
            }
            sheets.append(sheet)
        }
        let overview: CGImage
        if sheets.count == 1 { overview = sheets[0] }
        else {
            let scale = min(1.5, 8192 / CGFloat(sheets.reduce(0) { $0 + $1.height }))
            overview = try snapshot(VStack(spacing: 0) {
                ForEach(sheets.indices, id: \.self) { i in
                    Image(decorative: sheets[i], scale: 1)
                }
            }, scale: scale)
        }
        try writePNG(overview, to: directory.appending(path: index.overview))
        let encoder = JSONEncoder()
        encoder.outputFormatting = [.prettyPrinted, .sortedKeys]
        try encoder.encode(index).write(to: directory.appending(path: "manifest.json"), options: .atomic)
        return index
    }

    @MainActor
    private static func snapshot(_ view: some View, scale: CGFloat) throws -> CGImage {
        let renderer = ImageRenderer(content: view.environment(\.displayScale, scale))
        renderer.scale = scale
        guard let image = renderer.cgImage else { throw PreviewError("SwiftUI could not render the preview.") }
        return image
    }

    private static func writePNG(_ image: CGImage, to file: URL) throws {
        let bytes = NSMutableData()
        guard let output = CGImageDestinationCreateWithData(bytes, UTType.png.identifier as CFString, 1, nil) else {
            throw PreviewError("Could not create PNG.")
        }
        CGImageDestinationAddImage(output, image, nil)
        guard CGImageDestinationFinalize(output) else { throw PreviewError("Could not encode PNG.") }
        try (bytes as Data).write(to: file, options: .atomic)
    }
}

struct Manifest: Encodable {
    let overview = "overview.png"
    var images: [Entry] = []

    struct Entry: Encodable {
        let file: String
        let card: Int
        let appearance: String
        let variant: String
        let width: Int
        let height: Int
    }
}

func label(_ variant: ViewVariant) -> String {
    switch variant {
    case .widgetSmall: "widget-small"
    case .widgetMedium: "widget-medium"
    case .widgetLarge: "widget-large"
    case .widgetExtraLarge: "widget-xl"
    case .lockScreen: "live-activity"
    case .lockScreenCircular: "lock-circular"
    case .lockScreenInline: "lock-inline"
    case .lockScreenRectangular: "lock-rectangular"
    case .islandMinimal: "island-minimal"
    case .islandCompactLeading, .islandCompactTrailing: "island-compact"
    case .islandExpandedLeading, .islandExpandedTrailing, .islandExpandedCenter, .islandExpandedBottom: "island-expanded"
    case .menuBar: "menu-bar"
    }
}
