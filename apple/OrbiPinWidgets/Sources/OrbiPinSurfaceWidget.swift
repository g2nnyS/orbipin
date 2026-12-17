import OrbiPinCore
import OrbiPinUI
import SwiftUI
import WidgetKit

struct OrbiPinSurfaceWidget: Widget {
    static let kind = "OrbiPinSurface"

    var body: some WidgetConfiguration {
        AppIntentConfiguration(
            kind: Self.kind,
            intent: OrbiPinWidgetConfigurationIntent.self,
            provider: OrbiPinTimelineProvider()
        ) { entry in
            OrbiPinWidgetEntryView(entry: entry)
                .containerBackground(.fill.tertiary, for: .widget)
        }
        .configurationDisplayName("OrbiPin")
        .description("widget.gallery.description")
        .supportedFamilies([.systemSmall, .systemMedium, .systemLarge, .systemExtraLarge])
    }
}

struct OrbiPinWidgetEntryView: View {
    @Environment(\.widgetFamily) private var family
    let entry: OrbiPinWidgetEntry

    var body: some View {
        switch entry.status {
        case .surface:
            if let surface = entry.surface {
                OrbiPinView(
                    document: surface.view,
                    variant: variant,
                    surfaceId: surface.id,
                    interaction: WidgetInteraction.make()
                )
                .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
            } else {
                messageView("widget.state.ended")
            }
        case .placeholder:
            Text(verbatim: "OrbiPin")
                .font(.system(.caption, design: .default, weight: .medium))
                .foregroundStyle(.secondary)
                .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .center)
        case .unpaired:
            messageView("widget.state.unpaired")
        case .empty:
            messageView("widget.state.empty")
        case .ended:
            messageView("widget.state.ended")
        }
    }

    private var variant: ViewVariant {
        switch family {
        case .systemSmall:
            return .widgetSmall
        case .systemMedium:
            return .widgetMedium
        case .systemLarge:
            return .widgetLarge
        case .systemExtraLarge:
            return .widgetExtraLarge
        default:
            return .widgetMedium
        }
    }

    private func messageView(_ key: String) -> some View {
        Text(LocalizedStringKey(key))
            .font(.system(.subheadline, design: .default))
            .foregroundStyle(.secondary)
            .multilineTextAlignment(.center)
            .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .center)
    }
}

/// Interactive widget controls backed by the generic precompiled `OrbiPinActionIntent`,
/// which executes in the widget extension process and triggers a timeline reload.
enum WidgetInteraction {
    static func make() -> OrbiPinInteraction {
        OrbiPinInteraction(
            button: { node, surfaceId in
                AnyView(
                    Button(
                        intent: OrbiPinActionIntent(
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
                        intent: OrbiPinActionIntent(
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
