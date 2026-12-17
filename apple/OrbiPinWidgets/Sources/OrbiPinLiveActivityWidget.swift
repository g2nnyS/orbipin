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
            interaction: LiveActivityInteraction.make()
        )
        .padding(.horizontal, 16)
        .padding(.vertical, 12)
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    private func dynamicIslandContent(state: OrbiPinActivityAttributes.ContentState) -> DynamicIsland {
        let document = state.view
        let interaction = LiveActivityInteraction.make()
        let compact = IslandSplit.split(document.node(for: .islandCompact))
        return DynamicIsland {
            DynamicIslandExpandedRegion(.bottom) {
                OrbiPinView(
                    document: document,
                    variant: .islandExpanded,
                    surfaceId: state.surfaceId,
                    interaction: interaction
                )
                .padding(.top, 2)
            }
        } compactLeading: {
            OrbiPinView(
                node: compact.leading,
                surfaceId: state.surfaceId,
                interaction: interaction
            )
        } compactTrailing: {
            if let trailing = compact.trailing {
                OrbiPinView(
                    node: trailing,
                    surfaceId: state.surfaceId,
                    interaction: interaction
                )
            }
        } minimal: {
            OrbiPinView(
                document: document,
                variant: .islandMinimal,
                surfaceId: state.surfaceId,
                interaction: interaction
            )
        }
    }
}

/// Splits the single horizontal `islandCompact` node into the leading and trailing
/// compact Dynamic Island regions: the first child leads, the rest trail.
enum IslandSplit {
    static func split(_ node: ViewNode) -> (leading: ViewNode, trailing: ViewNode?) {
        if case .stack(let stack) = node, stack.resolvedDirection == .horizontal, !stack.children.isEmpty {
            let leading = stack.children[0]
            let rest = Array(stack.children.dropFirst())
            let trailing: ViewNode? = rest.isEmpty
                ? nil
                : .stack(StackNode(direction: .horizontal, gap: stack.gap, align: stack.align, children: rest))
            return (leading, trailing)
        }
        return (node, nil)
    }
}

/// Live Activity buttons and toggles use `LiveActivityIntent`, which the system runs
/// in the app process.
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
