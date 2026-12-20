import OrbiPinCore
import SwiftUI

struct CardDetail: View {
    @ObservedObject var session: DeviceSession
    let id: String
    @Environment(\.dismiss) private var dismiss
    @State private var pending: CardChange?
    @State private var history: [Surface] = []
    @State private var confirmingDelete = false
    @State private var deleting = false
    @State private var errorMessage: String?

    var body: some View {
        Group {
            if let card = session.cards.first(where: { $0.id == id }) {
                let previewCard = card.withPreviewHistory(history)
                Form {
                    Section {
                        InteractiveContent(card: card, session: session)
                            .id(card.primary.id)
                            .buttonStyle(.borderless)
                            .disabled(card.paused)
                            .padding(.vertical, 8)
                        if card.primary.programDisabled == true {
                            Label(previewText("program.disabled"), systemImage: "pause.fill")
                                .foregroundStyle(.secondary)
                        } else if card.paused && card.canManage {
                            Button {
                                update(CardChange(paused: false))
                            } label: {
                                Label(previewText("resume"), systemImage: "play.fill")
                            }
                        }
                        NavigationLink {
                            CardPreview(card: previewCard, management: session.management)
                        } label: {
                            Label(previewText("title"), systemImage: "rectangle.on.rectangle")
                        }
                    }
                    if card.canManage { locations(previewCard) }
                    if card.primary.programId == nil {
                        Section {
                            CopyActionRow(title: automationText("edit"), symbol: "doc.on.doc",
                                          value: previewText("edit.prompt \(card.id)"))
                            if card.canManage {
                                Button(previewText("delete"), role: .destructive) {
                                    confirmingDelete = true
                                }
                                .confirmationDialog(previewText("delete.title"), isPresented: $confirmingDelete,
                                                    titleVisibility: .visible) {
                                    Button(previewText("delete"), role: .destructive) { deleteCard() }
                                    Button("common.cancel", role: .cancel) {}
                                } message: {
                                    Text("delete.note", tableName: "Previews")
                                }
                            }
                        }
                    }
                }
                .formStyle(.grouped)
                .disabled(deleting || pending != nil)
                .navigationTitle(Text(verbatim: card.title))
            } else {
                // A card may expire on its own or be deleted on another device.
                Color.clear.onAppear { dismiss() }
            }
        }
        #if os(iOS)
        .navigationBarTitleDisplayMode(.inline)
        #endif
        .task(id: id) {
            guard let client = session.management else { return }
            if let loaded = try? await client.surfaces(cardID: id, limit: 20) {
                history = loaded
            }
        }
        .managementError($errorMessage)
    }

    private func locations(_ card: Card) -> some View {
        Section(previewText("locations")) {
            ForEach(CardLocation.allCases, id: \.self) { location in
                if location.supports(card) {
                    Toggle(isOn: Binding(
                        get: { (pending?.locations ?? card.locations).contains(location.rawValue) },
                        set: { update(card.changing(location, to: $0)) }
                    )) {
                        Label(location.title, systemImage: location.symbol)
                    }
                    .toggleStyle(.switch)
                }
            }
        }
    }

    private func update(_ change: CardChange) {
        guard pending == nil, !deleting else { return }
        pending = change
        Task { @MainActor in
            defer { pending = nil }
            do {
                try await session.changeCard(id: id, change: change)
            } catch { errorMessage = AppMessage.forError(error) }
        }
    }

    private func deleteCard() {
        guard pending == nil, !deleting else { return }
        deleting = true
        Task { @MainActor in
            defer { deleting = false }
            do {
                try await session.removeCard(id: id)
            } catch { errorMessage = AppMessage.forError(error) }
        }
    }
}

private extension CardLocation {
    /// Visibility can change. Base the available switches on what the card
    /// actually publishes, so a hidden location can always be turned back on.
    func supports(_ card: Card) -> Bool {
        switch self {
        case .widget: card.members.contains { $0.presentations.contains(.widget) }
        case .liveActivity: card.members.contains { $0.presentations.contains(.liveActivity) }
        case .menuBar: true
        }
    }

    var title: String {
        switch self {
        case .widget: previewText("locations.widget")
        case .liveActivity: previewText("locations.activity")
        case .menuBar: previewText("menu")
        }
    }

    var symbol: String {
        switch self {
        case .widget: "rectangle.grid.2x2"
        case .liveActivity: "waveform.path.ecg.rectangle"
        case .menuBar: "menubar.rectangle"
        }
    }
}
