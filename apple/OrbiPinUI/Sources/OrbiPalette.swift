import OrbiPinCore
import SwiftUI
#if canImport(UIKit)
import UIKit
#elseif canImport(AppKit)
import AppKit
#endif

/// Controlled semantic palette. All colors are system dynamic colors so they adapt
/// to light and dark appearance and system rendering modes without gradients or decoration.
public struct OrbiPalette {
    #if os(iOS)
    public static let cardBackground = Color(.secondarySystemGroupedBackground)
    #else
    public static let cardBackground = Color(nsColor: .controlBackgroundColor)
    #endif

    public var text: Color
    public var muted: Color
    public var brand: Color
    public var accent: Color
    public var success: Color
    public var warning: Color
    public var danger: Color

    /// Brand accent for native presentations (light `#377659`, dark `#59B185`).
    /// Resolved explicitly so the renderer renders identically in the app, widgets and
    /// Live Activities without depending on bundle accent-color resolution.
    public static let brandColor: Color = {
        #if canImport(UIKit)
        return Color(uiColor: UIColor { traits in
            traits.userInterfaceStyle == .dark
                ? UIColor(red: 0x59 / 255.0, green: 0xB1 / 255.0, blue: 0x85 / 255.0, alpha: 1)
                : UIColor(red: 0x37 / 255.0, green: 0x76 / 255.0, blue: 0x59 / 255.0, alpha: 1)
        })
        #else
        return Color(nsColor: NSColor(name: nil) { appearance in
            let isDark = appearance.bestMatch(from: [.darkAqua, .aqua]) == .darkAqua
            return isDark
                ? NSColor(srgbRed: 0x59 / 255.0, green: 0xB1 / 255.0, blue: 0x85 / 255.0, alpha: 1)
                : NSColor(srgbRed: 0x37 / 255.0, green: 0x76 / 255.0, blue: 0x59 / 255.0, alpha: 1)
        })
        #endif
    }()

    public init(
        text: Color = .primary,
        muted: Color = .secondary,
        brand: Color = OrbiPalette.brandColor,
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
        case .bold: return .bold
        }
    }
}

extension FontDesign {
    var swiftUIDesign: Font.Design {
        switch self {
        case .default: return .default
        case .rounded: return .rounded
        case .serif: return .serif
        case .monospaced: return .monospaced
        }
    }
}

enum OrbiTypography {
    static func swiftUITextStyle(_ style: TextStyle) -> Font.TextStyle {
        switch style {
        case .largeTitle: return .largeTitle
        case .title: return .title3
        case .headline: return .headline
        case .subheadline: return .subheadline
        case .body: return .body
        case .callout: return .callout
        case .footnote: return .footnote
        case .caption: return .caption
        case .code: return .subheadline
        }
    }

    static func resolvedDesign(style: TextStyle, design: FontDesign?) -> Font.Design {
        if let design {
            return design.swiftUIDesign
        }
        return style == .code ? .monospaced : .default
    }

    static func font(style: TextStyle, weight: FontWeight? = nil, design: FontDesign? = nil) -> Font {
        .system(
            swiftUITextStyle(style),
            design: resolvedDesign(style: style, design: design),
            weight: weight?.swiftUIWeight
        )
    }

    static func symbolFont(_ size: SymbolSize, weight: FontWeight? = nil) -> Font {
        let textStyle: Font.TextStyle
        switch size {
        case .small: textStyle = .subheadline
        case .medium: textStyle = .title3
        case .large: textStyle = .title
        }
        return .system(textStyle, weight: weight?.swiftUIWeight)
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

    static func verticalAlignment(_ align: HStackAlign) -> VerticalAlignment {
        switch align {
        case .top: return .top
        case .center: return .center
        case .bottom: return .bottom
        }
    }

    static func zStackAlignment(_ align: ZStackAlign) -> Alignment {
        switch align {
        case .topLeading: return .topLeading
        case .top: return .top
        case .topTrailing: return .topTrailing
        case .leading: return .leading
        case .center: return .center
        case .trailing: return .trailing
        case .bottomLeading: return .bottomLeading
        case .bottom: return .bottom
        case .bottomTrailing: return .bottomTrailing
        }
    }
}

enum OrbiRadius {
    static func points(for token: CornerRadiusToken) -> CGFloat {
        switch token {
        case .none: return 0
        case .small: return 8
        case .medium: return 12
        case .large: return 20
        case .full: return 999
        }
    }

    static func points(for token: ShapeCornerRadius) -> CGFloat {
        switch token {
        case .small: return 8
        case .medium: return 12
        case .large: return 20
        }
    }
}
