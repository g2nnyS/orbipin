import Foundation

/// Execution context for rendering. Widgets and Live Activities cannot load remote
/// images asynchronously; in-app previews can.
public enum OrbiRenderContext: Equatable, Sendable {
    case widget
    case app
    case liveActivity
    case menuBar
}

/// Presentation capabilities derived from the target variant (and render context).
/// Mirrors `capabilitiesFor` in the Web preview and the table in protocol/README.md.
public struct OrbiViewCapabilities: Equatable, Sendable {
    public var interactive: Bool
    public var links: Bool
    public var remoteImages: Bool
    public var asyncImageLoading: Bool
    public var singleLine: Bool
    public var inlineSummary: Bool

    public init(
        interactive: Bool,
        links: Bool,
        remoteImages: Bool,
        asyncImageLoading: Bool = false,
        singleLine: Bool,
        inlineSummary: Bool
    ) {
        self.interactive = interactive
        self.links = links
        self.remoteImages = remoteImages
        self.asyncImageLoading = asyncImageLoading
        self.singleLine = singleLine
        self.inlineSummary = inlineSummary
    }

    public static func capabilities(
        for variant: ViewVariant,
        context: OrbiRenderContext = .widget
    ) -> OrbiViewCapabilities {
        var caps: OrbiViewCapabilities
        switch variant {
        case .widgetSmall, .widgetMedium, .widgetLarge, .widgetExtraLarge:
            caps = OrbiViewCapabilities(
                interactive: true, links: true, remoteImages: true,
                singleLine: false, inlineSummary: false
            )
        case .lockScreenCircular:
            caps = OrbiViewCapabilities(
                interactive: true, links: false, remoteImages: true,
                singleLine: true, inlineSummary: false
            )
        case .lockScreenRectangular:
            caps = OrbiViewCapabilities(
                interactive: true, links: true, remoteImages: true,
                singleLine: false, inlineSummary: false
            )
        case .lockScreenInline:
            caps = OrbiViewCapabilities(
                interactive: false, links: false, remoteImages: false,
                singleLine: true, inlineSummary: true
            )
        case .lockScreen:
            caps = OrbiViewCapabilities(
                interactive: true, links: true, remoteImages: false,
                singleLine: false, inlineSummary: false
            )
        case .islandMinimal, .islandCompactLeading, .islandCompactTrailing:
            caps = OrbiViewCapabilities(
                interactive: false, links: false, remoteImages: false,
                singleLine: true, inlineSummary: false
            )
        case .islandExpandedLeading, .islandExpandedTrailing, .islandExpandedCenter, .islandExpandedBottom:
            caps = OrbiViewCapabilities(
                interactive: true, links: true, remoteImages: false,
                singleLine: false, inlineSummary: false
            )
        case .menuBar:
            caps = OrbiViewCapabilities(
                interactive: false, links: false, remoteImages: false,
                singleLine: true, inlineSummary: false
            )
        }
        caps.asyncImageLoading = context == .app && caps.remoteImages
        return caps
    }
}
