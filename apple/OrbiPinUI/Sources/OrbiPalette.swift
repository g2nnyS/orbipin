import OrbiPinCore
import SwiftUI

/// Controlled semantic palette. All colors are system dynamic colors so they adapt
/// to light and dark appearance without gradients or decoration.
public struct OrbiPalette {
    public var text: Color
    public var muted: Color
    public var brand: Color
    public var accent: Color
    public var success: Color
    public var warning: Color
    public var danger: Color

    public init(
        text: Color = .primary,
        muted: Color = .secondary,
        brand: Color = .accentColor,
        accent: Color = .indigo,
        success: Color = .green,
        warning: Color = .orange,
        danger: Color = .red
    ) {
        self.text = text
        self.muted = muted
        self.brand = brand
        self.accent = accent
        self.success = success
        self.warning = warning
        self.danger = danger
    }

    public static let standard = OrbiPalette()

    public func color(for semantic: SemanticColor) -> Color {
        switch semantic {
        case .text: return text
        case .muted: return muted
        case .brand: return brand
        case .accent: return accent
        case .success: return success
        case .warning: return warning
        case .danger: return danger
        }
    }

    public func color(for tone: BadgeTone) -> Color {
        switch tone {
        case .neutral: return muted
        case .brand: return brand
        case .success: return success
        case .warning: return warning
        case .danger: return danger
        }
    }
}

extension FontWeight {
    var swiftUIWeight: Font.Weight {
        switch self {
        case .regular: return .regular
        case .medium: return .medium
        case .semibold: return .semibold
        }
    }
}

enum OrbiTypography {
    static func font(style: TextStyle, weight: FontWeight) -> Font {
        switch style {
        case .title:
            return .system(.title3, design: .default, weight: weight.swiftUIWeight)
        case .body:
            return .system(.body, design: .default, weight: weight.swiftUIWeight)
        case .caption:
            return .system(.caption, design: .default, weight: weight.swiftUIWeight)
        case .code:
            return .system(.subheadline, design: .monospaced, weight: weight.swiftUIWeight)
        }
    }

    static func symbolFont(_ size: SymbolSize) -> Font {
        switch size {
        case .small: return .system(.subheadline)
        case .medium: return .system(.title3)
        case .large: return .system(.title)
        }
    }

    static func textAlignment(_ align: NodeAlign) -> TextAlignment {
        switch align {
        case .leading: return .leading
        case .center: return .center
        case .trailing: return .trailing
        }
    }

    static func alignment(_ align: NodeAlign) -> Alignment {
        switch align {
        case .leading: return .leading
        case .center: return .center
        case .trailing: return .trailing
        }
    }

    static func horizontalAlignment(_ align: NodeAlign) -> HorizontalAlignment {
        switch align {
        case .leading: return .leading
        case .center: return .center
        case .trailing: return .trailing
        }
    }

    static func verticalAlignment(_ align: NodeAlign) -> VerticalAlignment {
        switch align {
        case .leading: return .top
        case .center: return .center
        case .trailing: return .bottom
        }
    }
}
