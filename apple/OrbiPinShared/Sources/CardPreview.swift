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
                .accessibilityIdentifier("preview.display")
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
