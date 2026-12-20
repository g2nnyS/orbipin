import OrbiPinCore
import SwiftUI

struct CardDetail: View {
    @ObservedObject var session: DeviceSession
    let id: String
    @Environment(\.dismiss) private var dismiss
    @State private var saving = false
    @State private var confirmRemoval = false
    @State private var showingPrompt = false
    @State private var showWidgetHint = false
    @State private var errorMessage: String?

    private var card: Card? { session.cards.first { $0.id == id } }

    var body: some View {
        ScrollView {
            if let card {
                VStack(alignment: .leading, spacing: 22) {
                    CardTile(card: card, session: session)
                    if card.canManage {
                        controls(card)
                        locations(card)
                    } else {
                        Text("card.oldServer").font(.footnote).foregroundStyle(.secondary)
                    }
                    CardInfo(card: card, management: session.management) { showingPrompt = true }
                    if card.canManage {
                        Button("card.remove", role: .destructive) { confirmRemoval = true }
                            .buttonStyle(.borderless).padding(.vertical, 10)
                            .frame(maxWidth: .infinity)
                    }
                }
                .frame(maxWidth: 610)
                .padding(18)
                .frame(maxWidth: .infinity)
                .disabled(saving)
            } else {
                ContentUnavailableView("card.gone", systemImage: "rectangle.stack.minus")
            }
        }
        .background(AppStyle.canvas)
        .navigationTitle("card.detail")
        #if os(iOS)
        .navigationBarTitleDisplayMode(.inline)
        #endif
        .sheet(isPresented: $showingPrompt) {
            if let card {
                EditPrompt(card: card)
                    #if os(iOS)
                    .presentationDetents([.medium, .large])
                    .presentationDragIndicator(.visible)
                    #endif
            }
        }
        .confirmationDialog("card.remove.title", isPresented: $confirmRemoval, titleVisibility: .visible) {
            Button("card.remove", role: .destructive) { update(nil) }
        } message: {
            Text(LocalizedStringKey(card?.primary.programId == nil || card?.primary.programDisabled == true
                                    ? "card.remove.direct" : "card.remove.body"))
        }
        .alert("action.failed", isPresented: Binding(get: { errorMessage != nil }, set: { if !$0 { errorMessage = nil } })) {
            Button("common.ok", role: .cancel) {}
        } message: { Text(errorMessage ?? "") }
    }

    @ViewBuilder
    private func controls(_ card: Card) -> some View {
        if card.primary.programDisabled == true {
            if let client = session.management, let programID = card.primary.programId {
                Button {
                    saving = true
                    Task { @MainActor in
                        defer { saving = false }
                        do {
                            let program = try await client.program(id: programID)
                            try await client.setEnabled(id: programID, enabled: true, expectedUpdatedAt: program.updatedAt)
                            await session.refresh()
                        } catch { errorMessage = ManagementMessage.text(error) }
                    }
                } label: {
                    Label("card.manage.enable", systemImage: "play.fill").frame(maxWidth: .infinity)
                }
                .buttonStyle(.bordered).controlSize(.large)
            } else {
                Text("card.enableProgram").font(.callout).foregroundStyle(.secondary)
            }
        } else {
            Button {
                update(CardChange(paused: !card.paused))
            } label: {
                Label(LocalizedStringKey(card.paused ? "card.resumeAll" : "card.pauseAll"),
                      systemImage: card.paused ? "play.fill" : "pause.fill")
                    .frame(maxWidth: .infinity)
            }
            .buttonStyle(.bordered).controlSize(.large)
            .accessibilityHint(card.paused || card.primary.programId == nil ? Text("") : Text("card.pause.hint"))
        }
    }

    private func locations(_ card: Card) -> some View {
        VStack(alignment: .leading, spacing: 10) {
            Text("card.locations").font(.headline)
            VStack(spacing: 12) {
                ForEach(CardLocation.allCases, id: \.self) { location in
                    if location != .widget { Divider() }
                    Toggle(isOn: Binding(
                        get: { card.locations.contains(location.rawValue) },
                        set: { update(card.changing(location, to: $0)) }
                    )) {
                        Label(LocalizedStringKey("location." + location.rawValue), systemImage: location.symbol)
                            .frame(maxWidth: .infinity, alignment: .leading)
                    }
                    .toggleStyle(.switch)
                }
            }
            .padding(18)
            .background(AppStyle.surface, in: RoundedRectangle(cornerRadius: 18))
            if card.locations.isEmpty {
                Text("card.locations.app").font(.footnote).foregroundStyle(.secondary)
            } else if showWidgetHint, !card.paused, card.locations.contains(CardLocation.widget.rawValue) {
                Text("card.locations.widget").font(.footnote).foregroundStyle(.secondary)
                    .task {
                        try? await Task.sleep(for: .seconds(8))
                        if !Task.isCancelled { showWidgetHint = false }
                    }
            }
        }
    }

    /// A nil change denotes a confirmed removal. Never optimistically delete the user's card.
    private func update(_ change: CardChange?) {
        guard !saving else { return }
        let widget = CardLocation.widget.rawValue
        let enablingWidget = change?.locations?.contains(widget) == true && card?.locations.contains(widget) == false
        saving = true
        Task { @MainActor in
            defer { saving = false }
            do {
                if let change {
                    try await session.changeCard(id: id, change: change)
                    showWidgetHint = enablingWidget
                } else {
                    try await session.removeCard(id: id)
                    dismiss()
                }
            } catch { errorMessage = AppMessage.forError(error) }
        }
    }
}

private extension CardLocation {
    var symbol: String {
        switch self {
        case .widget: "rectangle.grid.2x2"
        case .liveActivity: "waveform.path.ecg.rectangle"
        case .menuBar: "menubar.rectangle"
        }
    }
}

private struct CardInfo: View {
    let card: Card
    private var surface: Surface { card.primary }
    let management: ManagementClient?
    let showPrompt: () -> Void
    @State private var expanded = false

    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            Text("card.about").font(.headline)
            VStack(alignment: .leading, spacing: 14) {
                if let rule = surface.rule, !rule.isEmpty {
                    LabeledContent("card.rule", value: Self.localizedRule(rule))
                }
                if let date = surface.updatedAtDate {
                    LabeledContent("card.updated", value: date.formatted(date: .abbreviated, time: .shortened))
                }
                if surface.programName != nil || surface.permissions != nil || hasCustomRule {
                    DisclosureGroup("card.source", isExpanded: $expanded) {
                        VStack(alignment: .leading, spacing: 10) {
                            if let program = surface.programName {
                                LabeledContent("card.program", value: program)
                            }
                            if hasCustomRule, let rule = surface.rule {
                                LabeledContent("card.schedule", value: rule)
                            }
                            if let permissions = surface.permissions {
                                if permissions.state == true { Label("permission.state", systemImage: "internaldrive") }
                                if permissions.surfaces == true { Label("permission.surfaces", systemImage: "rectangle.stack") }
                                if let http = permissions.http, !http.isEmpty {
                                    LabeledContent("permission.http", value: http.joined(separator: ", "))
                                }
                                if let secrets = permissions.secrets, !secrets.isEmpty {
                                    LabeledContent("permission.secrets", value: secrets.joined(separator: ", "))
                                }
                                if permissions.state != true, permissions.surfaces != true,
                                   permissions.http?.isEmpty != false, permissions.secrets?.isEmpty != false {
                                    Text("permission.none")
                                }
                            }
                        }
                        .foregroundStyle(.secondary).font(.callout)
                        .frame(maxWidth: .infinity, alignment: .leading).padding(.top, 10)
                    }
                }
                Divider()
                NavigationLink {
                    CardPreview(card: card)
                } label: {
                    infoLink("card.manage.preview", icon: "rectangle.on.rectangle")
                }
                if let client = management, let programID = surface.programId {
                    Divider()
                    NavigationLink {
                        AutomationDetail(client: client, programID: programID)
                    } label: {
                        infoLink("card.manage.automation", icon: "bolt")
                    }
                    NavigationLink {
                        RunHistory(client: client, programID: programID)
                    } label: {
                        infoLink("manage.history", icon: "clock.arrow.circlepath")
                    }
                }
                Divider()
                Button(action: showPrompt) {
                    infoLink("card.edit", icon: "arrow.up.right")
                }
                .buttonStyle(.plain).foregroundStyle(AppStyle.brand)
            }
            .padding(18)
            .background(AppStyle.surface, in: RoundedRectangle(cornerRadius: 18))
        }
    }

    private func infoLink(_ label: LocalizedStringKey, icon: String) -> some View {
        HStack {
            Label(label, systemImage: icon)
            Spacer()
            Image(systemName: "chevron.forward").font(.caption.bold())
        }
        .frame(minHeight: 34).contentShape(Rectangle())
    }

    private var hasCustomRule: Bool {
        guard let rule = surface.rule, !rule.isEmpty else { return false }
        return rule.components(separatedBy: " · ").contains { Self.recognizedRule($0) == nil }
    }

    private static func recognizedRule(_ part: String) -> String? {
        if part == "Webhook" { return String(localized: "card.webhook") }
        guard part.hasPrefix("Every "), part.hasSuffix("s"),
              let seconds = Int(part.dropFirst(6).dropLast()), seconds > 0 else { return nil }
        let format = DateComponentsFormatter()
        format.unitsStyle = .short
        format.allowedUnits = [.day, .hour, .minute, .second]
        guard let interval = format.string(from: TimeInterval(seconds)) else { return nil }
        return String(localized: "card.every \(interval)")
    }

    private static func localizedRule(_ rule: String) -> String {
        var summaries: [String] = []
        for part in rule.components(separatedBy: " · ") {
            let summary = recognizedRule(part) ?? String(localized: "card.scheduled")
            if !summaries.contains(summary) { summaries.append(summary) }
        }
        return summaries.joined(separator: " · ")
    }
}

private struct EditPrompt: View {
    let card: Card
    @Environment(\.dismiss) private var dismiss
    @State private var copied = false

    private var preview: String { String(localized: "card.prompt \(card.title)") }

    private var target: String {
        guard let program = card.primary.programName ?? card.primary.programId else {
            return String(localized: "card.directTarget \(card.id)")
        }
        return String(localized: "card.target \(program) \(card.id)")
    }

    var body: some View {
        ScrollView {
            VStack(spacing: 18) {
                Text("card.edit").font(.title2.bold())
                Text(verbatim: preview)
                    .textSelection(.enabled)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .padding(16)
                    .background(AppStyle.canvas, in: RoundedRectangle(cornerRadius: 16))
                DisclosureGroup("card.copy.target") {
                    Text(verbatim: target).textSelection(.enabled)
                        .frame(maxWidth: .infinity, alignment: .leading).padding(.top, 8)
                }
                .font(.callout)
                Button {
                    Clipboard.copy(target + "\n" + preview)
                    copied = true
                } label: {
                    Label(LocalizedStringKey(copied ? "common.copied" : "card.copy"),
                          systemImage: copied ? "checkmark" : "doc.on.doc")
                        .frame(maxWidth: .infinity)
                }
                .buttonStyle(.borderedProminent).controlSize(.large)
                Button("common.done") { dismiss() }.buttonStyle(.borderless).frame(minHeight: 44)
            }
            .padding(26)
        }
        .tint(AppStyle.brand)
        #if os(macOS)
        .frame(width: 390, height: 400)
        #endif
    }
}
