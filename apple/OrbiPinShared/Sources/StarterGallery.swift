import OrbiPinCore
import OrbiPinUI
import SwiftUI

/// Both the welcome screen and the library display the same bundled examples.
/// Browsing does not need a session or touch the account's saved cards.
struct StarterGallery: View {
    let session: DeviceSession?
    var onOpen: ((String) -> Void)? = nil
    @Environment(\.dismiss) private var dismiss
    @Environment(\.locale) private var locale
    @State private var examples: [StarterCard] = []
    @State private var loadFailed = false
    @State private var adding: StarterCard.Kind?
    @State private var message: String?

    var body: some View {
        NavigationStack {
            GeometryReader { bounds in
                ScrollView {
                    VStack(spacing: 22) {
                        if loadFailed {
                            ContentUnavailableView {
                                Label {
                                    Text("unavailable", tableName: "Starters")
                                } icon: { Image(systemName: "rectangle.stack.badge.minus") }
                            }
                        } else {
                            ForEach(examples) { example in
                                tile(example, width: max(1, bounds.size.width - 36))
                            }
                        }
                    }
                    .padding(.vertical, 16)
                    .frame(maxWidth: .infinity)
                }
            }
            .background(AppStyle.canvas)
            .navigationTitle(Text("title", tableName: "Starters"))
            #if os(iOS)
            .navigationBarTitleDisplayMode(.inline)
            #endif
            .toolbar {
                ToolbarItem(placement: .confirmationAction) {
                    Button("common.done") { dismiss() }
                }
            }
        }
        .tint(AppStyle.brand)
        .managementError($message)
        .task(id: locale.identifier) { loadExamples() }
        .task(id: adding) {
            guard let adding, let session, let example = examples.first(where: { $0.id == adding }) else { return }
            await install(example, in: session)
        }
        #if os(macOS)
        .frame(width: 456, height: 590)
        #else
        .presentationDetents([.large])
        .presentationDragIndicator(.visible)
        #endif
    }

    private func tile(_ example: StarterCard, width: CGFloat) -> some View {
        let size = PreviewFamily.widget.preferred
        let scale = min(1, width / size.width)
        return VStack(spacing: 4) {
            NavigationLink {
                detail(example)
            } label: {
                PreviewFrame(card: example.card, surface: example.card.primary, family: .widget, size: size)
                    .scaleEffect(scale)
                    .frame(width: size.width * scale, height: size.height * scale)
                    .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            .accessibilityLabel(Text(verbatim: example.card.title))
            .accessibilityHint(Text("preview", tableName: "Starters"))
            .accessibilityIdentifier("example.\(example.id.rawValue)")

            if let session {
                HStack {
                    NavigationLink {
                        detail(example)
                    } label: {
                        Label {
                            Text("preview", tableName: "Starters")
                        } icon: {
                            Image(systemName: "rectangle.stack")
                        }
                        .font(.subheadline)
                        .frame(minHeight: 44)
                    }
                    .buttonStyle(.borderless)
                    Spacer()
                    action(example, in: session)
                }
                .padding(.horizontal, 6)
            }
        }
        .frame(width: size.width * scale)
        .disabled(adding != nil)
    }

    private func detail(_ example: StarterCard) -> some View {
        CardPreview(card: example.card)
            .safeAreaInset(edge: .bottom) {
                if let session {
                    action(example, in: session)
                        .controlSize(.large)
                        .padding(.bottom)
                }
            }
    }

    private func action(_ example: StarterCard, in session: DeviceSession) -> some View {
        StarterAction(session: session, example: example, adding: adding, open: open) {
            if adding == nil { adding = example.id }
        }
    }

    private func open(_ id: String) {
        onOpen?(id)
        dismiss()
    }

    private func loadExamples() {
        do {
            guard let url = Bundle.main.url(forResource: "StarterCards", withExtension: "json") else {
                throw OrbiPinError.invalidResponse
            }
            let language = StarterCard.Language(localization: locale.identifier)
            examples = try StarterCard.load(Data(contentsOf: url), language: language)
            loadFailed = false
        } catch {
            loadFailed = true
        }
    }

    @MainActor
    private func install(_ example: StarterCard, in session: DeviceSession) async {
        defer { adding = nil }
        guard let client = session.management, let device = session.store.deviceId else { return }
        do {
            let receipt = try await client.installStarter(example.id, language: example.language)
            // Wait briefly for WebSocket delivery before pulling a snapshot.
            // A queued job is not proof that a card exists.
            for delay in [200, 500, 1_000, 2_000] {
                try await Task.sleep(for: .milliseconds(delay))
                guard session.store.deviceId == device, session.management != nil else { return }
                if let id = receipt.cardID(in: session.cards) { open(id); return }
                await session.refresh()
                guard !Task.isCancelled, session.store.deviceId == device, session.management != nil else { return }
                if let id = receipt.cardID(in: session.cards) { open(id); return }
                if session.syncFailed { break }
            }
            if receipt.jobId != nil, let events = try? await client.events(programID: receipt.programId),
               receipt.failed(in: events) {
                message = String(localized: "failed", table: "Starters")
            } else {
                message = String(localized: "pending", table: "Starters")
            }
        } catch {
            guard !Task.isCancelled, session.store.deviceId == device else { return }
            message = installError(error)
        }
    }

    private func installError(_ error: Error) -> String {
        guard case let OrbiPinError.server(_, code, _) = error else { return ManagementMessage.text(error) }
        switch code {
        case "card_removed": return String(localized: "removed", table: "Starters")
        case "card_paused": return String(localized: "paused", table: "Starters")
        case "program_disabled": return String(localized: "disabled", table: "Starters")
        case "name_taken": return String(localized: "conflict", table: "Starters")
        case "program_limit": return String(localized: "limit", table: "Starters")
        case "queue_full": return String(localized: "busy", table: "Starters")
        default: return ManagementMessage.text(error)
        }
    }
}

private struct StarterAction: View {
    @ObservedObject var session: DeviceSession
    let example: StarterCard
    let adding: StarterCard.Kind?
    let open: (String) -> Void
    let install: () -> Void

    private var existing: Card? {
        guard let name = example.card.primary.programName else { return nil }
        return session.cards.first {
            $0.primary.programName == name && $0.primary.key == example.card.primary.key
        }
    }

    var body: some View {
        let card = existing
        let title: LocalizedStringKey = card != nil ? "open" : example.id == .focus ? "start" : "add"
        Button {
            if let card { open(card.id) } else { install() }
        } label: {
            Text(title, tableName: "Starters")
                .fontWeight(.semibold)
                .frame(minWidth: 60)
                .opacity(adding == example.id ? 0 : 1)
                .overlay {
                    if adding == example.id {
                        ProgressView().controlSize(.small).tint(.white)
                    }
                }
        }
        .buttonStyle(.borderedProminent)
        .buttonBorderShape(.capsule)
        .disabled(adding != nil || session.management == nil)
        .accessibilityValue(Text(verbatim: example.card.title))
    }
}
