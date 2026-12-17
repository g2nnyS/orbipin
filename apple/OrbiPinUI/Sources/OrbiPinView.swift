import OrbiPinCore
import SwiftUI

/// Injected interaction builders. The renderer itself never performs network calls or
/// embeds App Intents; widget / Live Activity / app callers decide how a `button` or
/// `toggle` node executes.
public struct OrbiPinInteraction {
    public var button: ((ButtonNode, String) -> AnyView)?
    public var toggle: ((ToggleNode, String) -> AnyView)?

    public init(
        button: ((ButtonNode, String) -> AnyView)? = nil,
        toggle: ((ToggleNode, String) -> AnyView)? = nil
    ) {
        self.button = button
        self.toggle = toggle
    }

    public static let none = OrbiPinInteraction()
}

/// Renders a `ViewDocument` node tree with native SwiftUI components.
public struct OrbiPinView: View {
    private let node: ViewNode
    private let surfaceId: String
    private let palette: OrbiPalette
    private let interaction: OrbiPinInteraction

    public init(
        document: ViewDocument,
        variant: ViewVariant,
        surfaceId: String,
        palette: OrbiPalette = .standard,
        interaction: OrbiPinInteraction = .none
    ) {
        self.node = document.node(for: variant)
        self.surfaceId = surfaceId
        self.palette = palette
        self.interaction = interaction
    }

    public init(
        node: ViewNode,
        surfaceId: String,
        palette: OrbiPalette = .standard,
        interaction: OrbiPinInteraction = .none
    ) {
        self.node = node
        self.surfaceId = surfaceId
        self.palette = palette
        self.interaction = interaction
    }

    public var body: some View {
        NodeView(
            node: node,
            surfaceId: surfaceId,
            palette: palette,
            interaction: interaction,
            inHorizontalStack: false
        )
    }
}
