import OrbiPinCore
import OrbiPinUI
import SwiftUI

/// Preview the published document even when display is paused or a location
/// is switched off. No session, intents or action handlers are injected.
struct CardPreview: View {
    let card: Card
    @State private var selected: PreviewFamily = .widget
    @State private var selectedSize: ViewVariant = .widgetMedium
    @Environment(\.dynamicTypeSize) private var typeSize

    private var families: [PreviewFamily] {
        PreviewFamily.allCases.filter { $0.surface(in: card) != nil }
    }

    private var family: PreviewFamily {
        families.contains(selected) ? selected : families.first ?? .menu
    }

    private var size: PreviewSize {
        family.sizes.first { $0.variant == selectedSize } ?? family.preferred
    }

    var body: some View {
        GeometryReader { geometry in
            ScrollView {
                VStack(spacing: 22) {
                    controls
                        .frame(maxWidth: 480)
                    if let surface = family.surface(in: card) {
                        let scale = min(1, max(0, geometry.size.width - 32) / size.width)
                        PreviewFrame(card: card, surface: surface, family: family, size: size)
                            .id(size.variant)
                            .scaleEffect(scale)
                            .frame(width: size.width * scale, height: size.height * scale)
                            .frame(minHeight: 190)
                            .padding(.vertical, 10)
                    }
                    Text("readOnly", tableName: "Previews")
                        .font(.footnote)
                        .foregroundStyle(.secondary)
                        .multilineTextAlignment(.center)
                }
                .frame(maxWidth: .infinity)
                .padding(.horizontal, 16)
                .padding(.vertical, 20)
            }
        }
        .background(AppStyle.canvas)
        .navigationTitle(Text("title", tableName: "Previews"))
        #if os(iOS)
        .navigationBarTitleDisplayMode(.inline)
        #endif
    }

    private var controls: some View {
        VStack(spacing: 12) {
            HStack {
                Text("location", tableName: "Previews").foregroundStyle(.secondary)
                Spacer()
                Picker(selection: Binding(get: { family }, set: { next in
                    selected = next
                    selectedSize = next.preferred.variant
                })) {
                    ForEach(families, id: \.self) { item in
                        Text(LocalizedStringKey(item.rawValue), tableName: "Previews").tag(item)
                    }
                } label: {
                    Text("location", tableName: "Previews")
                }
                .labelsHidden()
                .pickerStyle(.menu)
            }
            if family.sizes.count > 1 {
                let picker = Picker(selection: Binding(get: { size.variant }, set: { selectedSize = $0 })) {
                    ForEach(family.sizes, id: \.variant) { option in
                        Text(LocalizedStringKey(option.variant.rawValue), tableName: "Previews").tag(option.variant)
                    }
                } label: {
                    Text("size", tableName: "Previews")
                }
                .labelsHidden()
                if typeSize.isAccessibilitySize {
                    picker.pickerStyle(.menu)
                } else {
                    picker.pickerStyle(.segmented)
                }
            }
        }
    }
}

private struct PreviewSize {
    let variant: ViewVariant
    let width, height, radius, padding: CGFloat

    init(_ variant: ViewVariant, _ width: CGFloat, _ height: CGFloat, radius: CGFloat, padding: CGFloat) {
        self.variant = variant
        self.width = width
        self.height = height
        self.radius = radius
        self.padding = padding
    }
}

private enum PreviewFamily: String, CaseIterable {
    case widget, accessory, activity, island, menu

    /// WidgetKit and ActivityKit may each receive their own document. Choose
    /// by the authored presentation, independently of the current visibility.
    func surface(in card: Card) -> Surface? {
        switch self {
        case .widget, .accessory:
            card.members.first { $0.presentations.contains(.widget) }
        case .activity, .island:
            card.members.first { $0.presentations.contains(.liveActivity) }
        case .menu:
            card.members.first { $0.view.variants?.menuBar != nil } ?? card.primary
        }
    }

    var context: OrbiRenderContext {
        switch self {
        case .widget, .accessory: .widget
        case .activity, .island: .liveActivity
        case .menu: .menuBar
        }
    }

    // Lay out at representative point sizes before scaling down for a small
    // screen. A wide widget stays wide instead of reflowing like a small one.
    var sizes: [PreviewSize] {
        switch self {
        case .widget:
            [
                PreviewSize(.widgetSmall, 170, 170, radius: 24, padding: 15),
                PreviewSize(.widgetMedium, 360, 170, radius: 24, padding: 16),
                PreviewSize(.widgetLarge, 360, 376, radius: 26, padding: 16),
                PreviewSize(.widgetExtraLarge, 720, 344, radius: 28, padding: 18),
            ]
        case .accessory:
            [
                PreviewSize(.lockScreenCircular, 80, 80, radius: 40, padding: 7),
                PreviewSize(.lockScreenRectangular, 170, 78, radius: 15, padding: 8),
                PreviewSize(.lockScreenInline, 288, 36, radius: 18, padding: 6),
            ]
        case .activity:
            [PreviewSize(.lockScreen, 360, 160, radius: 24, padding: 14)]
        case .island:
            [
                PreviewSize(.islandMinimal, 42, 42, radius: 21, padding: 7),
                PreviewSize(.islandCompactLeading, 286, 40, radius: 20, padding: 8),
                PreviewSize(.islandExpandedBottom, 366, 178, radius: 36, padding: 16),
            ]
        case .menu:
            [PreviewSize(.menuBar, 310, 32, radius: 7, padding: 4)]
        }
    }

    var preferred: PreviewSize { sizes.count > 1 ? sizes[1] : sizes[0] }
}

private struct PreviewFrame: View {
    let card: Card
    let surface: Surface
    let family: PreviewFamily
    let size: PreviewSize
    @Environment(\.colorScheme) private var colorScheme

    var body: some View {
        content
            .padding(size.padding)
            .frame(width: size.width, height: size.height)
            .background(family == .island ? Color.black : AppStyle.surface)
            .clipShape(RoundedRectangle(cornerRadius: size.radius, style: .continuous))
            .environment(\.colorScheme, family == .island ? .dark : colorScheme)
            .environment(\.openURL, OpenURLAction { _ in .discarded })
            .allowsHitTesting(false)
            .disabled(true)
            .accessibilityElement(children: .combine)
    }

    @ViewBuilder
    private var content: some View {
        switch size.variant {
        case .lockScreenInline:
            OrbiPinInlineView(document: surface.view, fallbackText: surface.title)
                .lineLimit(1)
        case .islandCompactLeading:
            HStack(spacing: 0) {
                render(.islandCompactLeading).frame(maxWidth: .infinity, alignment: .leading)
                Color.clear.frame(width: 104)
                render(.islandCompactTrailing).frame(maxWidth: .infinity, alignment: .trailing)
            }
        case .islandExpandedBottom:
            VStack(spacing: 8) {
                if surface.view.variants?.islandExpandedLeading != nil || surface.view.variants?.islandExpandedTrailing != nil {
                    HStack {
                        render(.islandExpandedLeading)
                        Spacer(minLength: 8)
                        render(.islandExpandedTrailing)
                    }
                }
                render(.islandExpandedCenter)
                render(.islandExpandedBottom)
            }
        case .menuBar where surface.view.variants?.menuBar == nil:
            Label(String(card.title.prefix(18)),
                  systemImage: OrbiSymbol.name(surface.cardSymbol, fallback: "rectangle.stack"))
                .lineLimit(1)
        case .islandMinimal, .lockScreenCircular, .menuBar:
            render(size.variant)
        default:
            render(size.variant)
                .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
        }
    }

    private func render(_ variant: ViewVariant) -> some View {
        OrbiPinFittingView(document: surface.view, variant: variant,
                           title: surface.cardTitle ?? surface.title, surfaceId: surface.id,
                           interaction: .none, context: family.context)
    }
}
