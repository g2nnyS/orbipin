import OrbiPinCore
import OrbiPinUI
import SwiftUI

private struct ProgramSnapshot {
    let program: AutomationProgram
    let lastRun: Event?
    let grants: CredentialGrants?
    let previewCards: [Card]
}

struct AutomationDetail: View {
    @EnvironmentObject private var session: DeviceSession
    let client: ManagementClient
    let programID: String
    @Environment(\.dismiss) private var dismiss
    @StateObject private var request = AutomationRequest<ProgramSnapshot>()
    @State private var confirmingDelete = false
    @State private var pendingEnabled: Bool?
    @State private var pendingJob: String?

    var body: some View {
        AutomationPage(request: request, refresh: refresh) { snapshot in
            let program = snapshot.program
            let outputs = program.cards(in: session.cards)
            Form {
                controls(program)
                if !outputs.isEmpty {
                    cards(outputs)
                } else if !snapshot.previewCards.isEmpty {
                    previewSection(snapshot.previewCards)
                }
                notes(program, outputs: outputs)
                Section {
                    NavigationLink {
                        RunHistory(client: client, programID: program.id)
                    } label: {
                        LabeledContent(automationText("history.title")) {
                            if let lastRun = snapshot.lastRun {
                                Text(verbatim: lastRun.title)
                                    .foregroundStyle(lastRun.indicator.color)
                            }
                        }
                    }
                    access(snapshot)
                    CopyActionRow(title: automationText("edit"), symbol: "doc.on.doc",
                                  value: automationText("edit.prompt \(program.id)"))
                }
                Section {
                    Button(automationText("delete"), role: .destructive) { confirmingDelete = true }
                }
            }
            .formStyle(.grouped)
        }
        .navigationTitle(request.value?.program.title(in: session.cards) ?? automationText("detail.title"))
        .task(id: pendingJob) {
            if let pendingJob { await followRun(pendingJob) }
        }
        .confirmationDialog(automationText("delete.title"), isPresented: $confirmingDelete,
                            titleVisibility: .visible) {
            Button(automationText("delete"), role: .destructive) {
                Task {
                    await request.change({
                        try await client.deleteProgram(id: programID)
                        await syncLibrary()
                    }, refresh: refresh, onSuccess: { dismiss() })
                }
            }
            Button(automationText("cancel"), role: .cancel) {}
        } message: {
            Text("delete.note", tableName: "Automations")
        }
    }

    private func controls(_ program: AutomationProgram) -> some View {
        Section {
            Toggle(isOn: Binding(get: { pendingEnabled ?? program.enabled }, set: { enabled in
                pendingEnabled = enabled
                Task {
                    defer { pendingEnabled = nil }
                    await request.change({
                        try await client.setEnabled(id: program.id, enabled: enabled, expectedUpdatedAt: program.updatedAt)
                        await syncLibrary()
                    }, refresh: refresh)
                }
            })) {
                Text("enabled", tableName: "Automations")
            }
            .toggleStyle(.switch)
            .disabled(pendingEnabled != nil)
            LabeledContent(automationText("rule"), value: program.schedule)
            if pendingEnabled != false, let next = program.nextRun {
                LabeledContent(automationText("next"), value: next.formatted(date: .abbreviated, time: .shortened))
            }
            ForEach(program.triggers.filter { $0.enabled && $0.kind == "webhook" }) { trigger in
                if let url = trigger.webhookUrl, !url.isEmpty {
                    CopyActionRow(title: automationText("copy.webhook"), symbol: "link", value: url)
                }
            }
            Button {
                Task {
                    await request.change({
                        pendingJob = try await client.run(id: program.id)
                    }, refresh: refresh)
                }
            } label: {
                Label(pendingJob == nil ? automationText("run.now") : automationText("run.queued"),
                      systemImage: pendingJob == nil ? "play.fill" : "clock")
            }
            .disabled(!program.enabled || pendingEnabled != nil || pendingJob != nil)
        }
    }

    private func cards(_ outputs: [Card]) -> some View {
        Section(automationText("cards")) {
            ForEach(outputs) { card in
                NavigationLink {
                    CardDetail(session: session, id: card.id)
                } label: {
                    Label {
                        Text(verbatim: card.title)
                    } icon: {
                        Image(systemName: OrbiSymbol.name(card.primary.cardSymbol, fallback: "rectangle.stack"))
                            .foregroundStyle(AppStyle.brand)
                    }
                }
            }
        }
    }

    private func previewSection(_ cards: [Card]) -> some View {
        Section(previewText("title")) {
            ForEach(cards) { card in
                NavigationLink {
                    CardPreview(card: card, management: client)
                } label: {
                    Label {
                        Text(verbatim: card.title)
                    } icon: {
                        Image(systemName: OrbiSymbol.name(card.primary.cardSymbol, fallback: "rectangle.on.rectangle"))
                            .foregroundStyle(AppStyle.brand)
                    }
                }
            }
        }
    }

    @ViewBuilder
    private func notes(_ program: AutomationProgram, outputs: [Card]) -> some View {
        let behaviors = program.behaviors ?? []
        let actions = program.actionNotes(in: outputs)
        if !behaviors.isEmpty || !actions.isEmpty {
            Section(automationText("author.notes")) {
                ForEach(behaviors.indices, id: \.self) { index in
                    Text(verbatim: behaviors[index])
                }
                ForEach(actions) { action in
                    if let name = action.label, name != action.text {
                        LabeledContent(name, value: action.text)
                    } else {
                        Text(verbatim: action.text)
                    }
                }
            }
        }
    }

    @ViewBuilder
    private func access(_ snapshot: ProgramSnapshot) -> some View {
        let program = snapshot.program
        let permissions = program.permissions
        if !permissions.isEmpty {
            DisclosureGroup(automationText("permissions")) {
                PermissionRows(permissions: permissions)
                if let names = permissions.secrets, !names.isEmpty {
                    NavigationLink {
                        CredentialApproval(client: client, programID: program.id)
                    } label: {
                        LabeledContent(automationText("approval.title")) {
                            if let grants = snapshot.grants, grants.version == program.latestVersion {
                                let count = names.filter { grants.secrets.contains($0) }.count
                                Text(verbatim: "\(count) / \(names.count)").monospacedDigit()
                            }
                        }
                    }
                }
            }
        }
    }

    private func refresh() async {
        await request.load {
            async let history = try? client.events(programID: programID, limit: 30)
            async let surfaceHistory = try? client.surfaces(programID: programID, limit: 20)
            let program = try await client.program(id: programID)
            var grants: CredentialGrants?
            if program.permissions.secrets?.isEmpty == false {
                grants = try? await client.grants(id: program.id)
            }
            return await ProgramSnapshot(
                program: program,
                lastRun: history?.first(where: \.isRun),
                grants: grants,
                previewCards: Card.previewCards(from: surfaceHistory ?? [])
            )
        }
    }

    @MainActor
    private func syncLibrary() async {
        NotificationCenter.default.post(name: .orbiProgramsChanged, object: nil)
        await session.refresh()
    }

    /// The job ID is an acknowledgement. Wait for its outcome, not another
    /// program's activity, before refreshing the cards after a manual run.
    private func followRun(_ id: String) async {
        for _ in 0..<6 {
            do {
                try await Task.sleep(for: .seconds(1))
                let events = try await client.events(programID: programID, limit: 15)
                guard !Task.isCancelled, pendingJob == id else { return }
                if events.contains(where: { $0.isRun && $0.jobID == id && $0.message != "retry scheduled" }) {
                    break
                }
            } catch { break }
        }
        guard !Task.isCancelled, pendingJob == id else { return }
        await syncLibrary()
        await refresh()
        pendingJob = nil
    }
}

struct CopyActionRow: View {
    let title: String
    let symbol: String
    let value: String
    @State private var copied = false

    var body: some View {
        Button {
            Clipboard.copy(value, sensitive: true)
            copied = true
        } label: {
            Label(copied ? automationText("copied") : title, systemImage: copied ? "checkmark" : symbol)
        }
        .task(id: copied) {
            guard copied else { return }
            try? await Task.sleep(for: .seconds(3))
            if !Task.isCancelled { copied = false }
        }
    }
}
