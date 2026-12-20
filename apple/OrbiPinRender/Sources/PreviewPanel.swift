import OrbiPinCore
import SwiftUI

/// Composite the actual snapshots so the overview and full-resolution PNGs
/// always show the same frame, even for live countdowns.
struct PreviewPanel: View {
    let title: String
    let number: Int
    let appearance: Appearance
    let frames: [ViewVariant: CGImage]

    private var dark: Bool { appearance == .dark }
    private var canvas: Color {
        dark ? Color(red: 0.075, green: 0.079, blue: 0.087) : Color(red: 0.944, green: 0.948, blue: 0.96)
    }

    var body: some View {
        VStack(spacing: 22) {
            HStack(spacing: 12) {
                Text(verbatim: String(format: "%02d", number))
                    .font(.system(size: 13, weight: .semibold, design: .monospaced))
                    .foregroundStyle(.secondary)
                Text(verbatim: title)
                    .font(.system(size: 21, weight: .semibold))
                    .lineLimit(1)
                Spacer(minLength: 4)
                Image(systemName: dark ? "moon.fill" : "sun.max.fill")
                    .font(.system(size: 16, weight: .medium))
                    .foregroundStyle(.secondary)
            }
            if frames[.widgetSmall] != nil {
                HStack(spacing: 20) {
                    tile(.widgetSmall)
                    tile(.widgetMedium)
                }
                HStack(spacing: 20) {
                    tile(.widgetLarge)
                    VStack(spacing: 30) {
                        tile(.lockScreenCircular)
                        tile(.lockScreenRectangular)
                        tile(.lockScreenInline, maxWidth: 170)
                    }
                    .frame(width: 170)
                }
                tile(.widgetExtraLarge, maxWidth: 550)
            }
            if frames[.lockScreen] != nil {
                tile(.lockScreen)
                HStack(spacing: 30) {
                    tile(.islandMinimal)
                    tile(.islandCompactLeading)
                }
                tile(.islandExpandedBottom)
            }
            tile(.menuBar)
        }
        .frame(width: 550)
        .padding(26)
        .background(canvas)
        .environment(\.colorScheme, dark ? .dark : .light)
    }

    @ViewBuilder
    private func tile(_ variant: ViewVariant, maxWidth: CGFloat = 550) -> some View {
        if let image = frames[variant] {
            let width = min(maxWidth, CGFloat(image.width) / 2)
            VStack(spacing: 9) {
                Image(decorative: image, scale: 2)
                    .resizable()
                    .frame(width: width, height: width * CGFloat(image.height) / CGFloat(image.width))
                    .shadow(color: .black.opacity(dark ? 0.16 : 0.07), radius: 7, y: 2)
                Text(verbatim: label(variant).replacingOccurrences(of: "-", with: " ").capitalized)
                    .font(.system(size: 12, weight: .medium))
                    .foregroundStyle(.secondary)
            }
        }
    }
}
