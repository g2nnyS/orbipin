import ActivityKit
import OrbiPinCore
import OrbiPinUI
import SwiftUI
import WidgetKit

struct OrbiPinLiveActivityWidget: Widget {
    var body: some WidgetConfiguration {
        ActivityConfiguration(for: OrbiPinActivityAttributes.self) { context in
            lockScreenView(state: context.state)
        } dynamicIsland: { context in
            dynamicIslandContent(state: context.state)
        }
    }

    private func lockScreenView(state: OrbiPinActivityAttributes.ContentState) -> some View {
        OrbiPinView(
            document: state.view,
            variant: .lockScreen,
            surfaceId: state.surfaceId,
            interaction: LiveActivityInteraction.make(),
            context: .liveActivity
        )
        .padding(.horizontal, 16)
        .padding(.vertical, 12)
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    private func dynamicIslandContent(state: OrbiPinActivityAttributes.ContentState) -> DynamicIsland {
        let document = state.view
        let interaction = LiveActivityInteraction.make()
        return DynamicIsland {
            DynamicIslandExpandedRegion(.leading) {
                expandedRegion(
                    document: document,
                    variant: .islandExpandedLeading,
                    surfaceId: state.surfaceId,
                    interaction: interaction
                )
            }
            DynamicIslandExpandedRegion(.trailing) {
                expandedRegion(
                    document: document,
                    variant: .islandExpandedTrailing,
                    surfaceId: state.surfaceId,
                    interaction: interaction
                )
            }
            DynamicIslandExpandedRegion(.center) {
                expandedRegion(
                    document: document,
                    variant: .islandExpandedCenter,
                    surfaceId: state.surfaceId,
                    interaction: interaction
                )
            }
            DynamicIslandExpandedRegion(.bottom) {
                expandedRegion(
                    document: document,
                    variant: .islandExpandedBottom,
                    surfaceId: state.surfaceId,
                    interaction: interaction
                )
            }
        } compactLeading: {
            OrbiPinView(
                document: document,
                variant: .islandCompactLeading,
                surfaceId: state.surfaceId,
                interaction: interaction,
                context: .liveActivity
            )
        } compactTrailing: {
            OrbiPinView(
                document: document,
                variant: .islandCompactTrailing,
                surfaceId: state.surfaceId,
                interaction: interaction,
                context: .liveActivity
            )
        } minimal: {
            OrbiPinView(
                document: document,
                variant: .islandMinimal,
                surfaceId: state.surfaceId,
                interaction: interaction,
                context: .liveActivity
            )
        }
    }

    @ViewBuilder
    private func expandedRegion(
        document: ViewDocument,
        variant: ViewVariant,
        surfaceId: String,
        interaction: OrbiPinInteraction
    ) -> some View {
        if let node = document.node(for: variant) {
            OrbiPinView(
                node: node,
                variant: variant,
                surfaceId: surfaceId,
                interaction: interaction,
                context: .liveActivity
            )
        }
    }
}

/// Live Activity buttons and toggles use `LiveActivityIntent`, which the system runs
/// in the app process. Unsupported regions degrade to static controls in the renderer.
enum LiveActivityInteraction {
    static func make() -> OrbiPinInteraction {
        OrbiPinInteraction(
            button: { node, surfaceId in
                AnyView(
                    Button(
                        intent: OrbiPinLiveActivityIntent(
                            surfaceId: surfaceId,
                            actionId: node.actionId,
                            params: node.params
                        )
                    ) {
                        OrbiPinButtonLabel(node: node)
                    }
                    .orbiButtonStyle(node.resolvedStyle)
                )
            },
            toggle: { node, surfaceId in
                AnyView(
                    Toggle(
                        isOn: node.isOn,
                        intent: OrbiPinLiveActivityIntent(
                            surfaceId: surfaceId,
                            actionId: node.actionId,
                            params: node.params
                        )
                    ) {
                        OrbiPinToggleLabel(node: node)
                    }
                    .toggleStyle(.switch)
                    .tint(OrbiPalette.standard.brand)
                )
            }
        )
    }
}
