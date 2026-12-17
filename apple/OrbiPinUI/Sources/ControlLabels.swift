import OrbiPinCore
import SwiftUI

/// Label content for a `button` node. Exported so app, widget and Live Activity
/// interaction builders render identical visuals.
public struct OrbiPinButtonLabel: View {
    public let node: ButtonNode
    public let palette: OrbiPalette

    public init(node: ButtonNode, palette: OrbiPalette = .standard) {
        self.node = node
        self.palette = palette
    }

    public var body: some View {
        HStack(spacing: 6) {
            if let symbol = node.symbol, !symbol.isEmpty {
                Image(systemName: symbol)
                    .accessibilityHidden(true)
            }
            Text(node.label)
                .lineLimit(1)
        }
        .font(.system(.subheadline, design: .default, weight: .medium))
    }
}

/// Label content for a `toggle` node.
public struct OrbiPinToggleLabel: View {
    public let node: ToggleNode
    public let palette: OrbiPalette

    public init(node: ToggleNode, palette: OrbiPalette = .standard) {
        self.node = node
        self.palette = palette
    }

    public var body: some View {
        HStack(spacing: 6) {
            if let symbol = node.symbol, !symbol.isEmpty {
                Image(systemName: symbol)
                    .foregroundStyle(palette.brand)
                    .accessibilityHidden(true)
            }
            Text(node.label)
                .lineLimit(1)
        }
        .font(.system(.subheadline, design: .default, weight: .medium))
        .foregroundStyle(palette.text)
    }
}

public extension View {
    /// Applies a native system button style for the protocol's button `style`.
    @ViewBuilder
    func orbiButtonStyle(_ style: ActionButtonStyle, palette: OrbiPalette = .standard) -> some View {
        switch style {
        case .primary:
            self.buttonStyle(.borderedProminent)
                .tint(palette.brand)
        case .secondary:
            self.buttonStyle(.bordered)
        case .plain:
            self.buttonStyle(.plain)
                .foregroundStyle(palette.brand)
        }
    }
}
