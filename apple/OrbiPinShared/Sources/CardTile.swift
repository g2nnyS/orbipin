import OrbiPinCore
import OrbiPinUI
import SwiftUI

/// One visible container for one card. The renderer owns all scene-specific content.
struct CardTile: View {
    let card: Card
    let session: DeviceSession
    var open: (() -> Void)?
    var resume: (() -> Void)?
    @Environment(\.colorScheme) private var scheme

    private var highlighted: Bool {
        card.isLive
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 17) {
            if let open {
                Button(action: open) { heading.contentShape(Rectangle()) }
                    .buttonStyle(.plain)
                    .accessibilityHint(Text("card.detail"))
            } else {
                heading
            }
            if card.paused {
                HStack {
                    Label(pausedStatus, systemImage: "pause.fill").foregroundStyle(.secondary)
                    Spacer()
                    if let resume, card.primary.programDisabled != true, card.canManage {
                        Button("card.resume", action: resume).buttonStyle(.bordered)
                    }
                }
            } else {
                InteractiveContent(card: card, session: session)
                    .id(card.primary.id)
            }
        }
        .padding(20)
        .background {
            RoundedRectangle(cornerRadius: 25, style: .continuous)
                .fill(AppStyle.surface)
                .overlay {
                    if highlighted {
                        RoundedRectangle(cornerRadius: 25, style: .continuous)
                            .fill(AppStyle.brand.opacity(scheme == .dark ? 0.17 : 0.12))
                    }
                }
                .onTapGesture { open?() }
        }
    }

    private var pausedStatus: LocalizedStringKey {
        if card.primary.programDisabled == true { return "card.programDisabled" }
        return open == nil && card.primary.programId != nil ? "card.pause.note" : "card.paused"
    }

    private var heading: some View {
        HStack(spacing: 8) {
            Image(systemName: OrbiSymbol.name(card.primary.cardSymbol, fallback: "rectangle.stack"))
                .font(.body)
                .accessibilityHidden(true)
            Text(verbatim: card.title).font(.subheadline.weight(.semibold))
                .multilineTextAlignment(.leading)
                .lineLimit(2)
            Spacer(minLength: 0)
            if open != nil {
                Image(systemName: "chevron.forward")
                    .font(.footnote.bold()).foregroundStyle(.secondary)
                    .accessibilityHidden(true)
            }
        }
        .foregroundStyle(highlighted ? AppStyle.brand : Color.primary.opacity(0.63))
        .frame(minHeight: 24)
    }
}

private struct InteractiveContent: View {
    let card: Card
    let session: DeviceSession
    private var surface: Surface { card.primary }
    @State private var sending = false
    @State private var feedback: LocalizedStringKey?
    @State private var failed = false
    @State private var toggles: [String: Bool] = [:]

    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            OrbiPinView(
                node: card.appNode,
                variant: card.appVariant,
                surfaceId: surface.id,
                palette: OrbiPalette(muted: .primary.opacity(0.65)),
                interaction: interaction,
                context: .app
            )
            .disabled(sending)
            .frame(maxWidth: .infinity, alignment: .leading)
            if let feedback {
                Label(feedback, systemImage: failed ? "exclamationmark.circle" : "clock")
                    .font(.footnote)
                    .foregroundStyle(failed ? Color.red : Color.secondary)
            }
        }
        .onChange(of: surface.version) { _, _ in
            toggles.removeAll()
            feedback = nil
        }
    }

    private var interaction: OrbiPinInteraction {
        OrbiPinInteraction(
            button: { node, _ in
                AnyView(
                    Button {
                        send(node.actionId, params: node.params)
                    } label: {
                        OrbiPinButtonLabel(node: node)
                            .frame(minHeight: 27)
                            .padding(.horizontal, 4)
                    }
                    .buttonBorderShape(.capsule)
                    .orbiButtonStyle(node.resolvedStyle)
                )
            },
            toggle: { node, _ in
                let key = node.actionId + ":" + ActionPayload.encode(node.params)
                return AnyView(
                    Toggle(isOn: Binding(
                        get: { toggles[key] ?? node.isOn },
                        set: { newValue in
                            toggles[key] = newValue
                            send(node.actionId, params: node.params)
                        }
                    )) {
                        OrbiPinToggleLabel(node: node)
                    }
                    .toggleStyle(.switch)
                    .tint(AppStyle.brand)
                )
            }
        )
    }

    private func send(_ actionId: String, params: [String: String]?) {
        guard !sending else { return }
        sending = true
        feedback = nil
        failed = false
        Task { @MainActor in
            defer { sending = false }
            do {
                let response = try await session.submitAction(surfaceId: surface.id, actionId: actionId, params: params)
                guard session.surfaces.first(where: { $0.id == surface.id })?.version == surface.version else { return }
                feedback = response.triggered == true ? "action.pending" : "action.recorded"
                try? await Task.sleep(for: .seconds(2))
                toggles.removeAll()
                feedback = nil
            } catch {
                toggles.removeAll()
                feedback = "action.retry"
                failed = true
            }
        }
    }
}
