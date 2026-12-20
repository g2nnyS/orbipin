import OrbiPinCore
import SwiftUI

/// WidgetKit and ActivityKit do not scroll. Prefer the requested layout, then
/// a shorter, interactive version, then one essential line at large type sizes.
public struct OrbiPinFittingView: View {
    private let document: ViewDocument
    private let variant: ViewVariant
    private let title: String
    private let surfaceId: String
    private let interaction: OrbiPinInteraction
    private let context: OrbiRenderContext

    public init(
        document: ViewDocument, variant: ViewVariant, title: String, surfaceId: String,
        interaction: OrbiPinInteraction, context: OrbiRenderContext
    ) {
        self.document = document
        self.variant = variant
        self.title = title
        self.surfaceId = surfaceId
        self.interaction = interaction
        self.context = context
    }

    public var body: some View {
        if let node = document.compactNode(for: variant) {
            if variant == .islandCompactTrailing, case .timer(let timer) = node.kind {
                // Time-interval Text expands to fill its proposal. Align the
                // digits themselves, not just the enclosing SwiftUI frame.
                TimerView(node: timer, palette: .standard)
                    .lineLimit(1)
                    .minimumScaleFactor(0.75)
                    .multilineTextAlignment(.trailing)
                    .frame(maxWidth: 66, alignment: .trailing)
            } else if OrbiViewCapabilities.capabilities(for: variant).singleLine {
                render(node)
                    .lineLimit(1)
                    .minimumScaleFactor(0.78)
                    .accessibilityLabel(Text(verbatim: title))
            } else {
                ViewThatFits(in: .vertical) {
                    render(node)
                    render(CompactLayout(node).summary(title: title, includeControl: true))
                    Text(verbatim: title)
                        .font(.headline)
                        .lineLimit(2)
                        .minimumScaleFactor(0.8)
                }
            }
        }
    }

    private func render(_ node: ViewNode) -> some View {
        OrbiPinView(node: node, variant: variant, surfaceId: surfaceId, interaction: interaction, context: context)
    }
}
