import OrbiPinCore
import SwiftUI

private struct AutomationSnapshot {
    let program: AutomationProgram
    let events: [Event]?
    let grants: CredentialGrants?
}

struct AutomationDetail: View {
    @EnvironmentObject private var session: DeviceSession
    let client: ManagementClient
    let programID: String
    @Environment(\.dismiss) private var dismiss
    @StateObject private var request = AutomationRequest<AutomationSnapshot>()
    @State private var confirmingDelete = false
    @State private var pendingJob: String?

    var body: some View {
        AutomationPage(request: request, refresh: refresh) { snapshot in
            let program = snapshot.program
            Form {
                controls(program)
                activity(snapshot)
                access(snapshot)
                versions(program)
                Section {
                    CopyAutomationAction(title: automationText("edit"), symbol: "doc.on.doc",
                                         value: automationText("edit.prompt \(program.id)"))
                }
                Section {
                    Button(automationText("delete"), role: .destructive) { confirmingDelete = true }
                }
            }
            .formStyle(.grouped)
        }
        .navigationTitle(request.value.map { $0.program.displayCard(in: session.cards)?.title ?? $0.program.name }
                         ?? automationText("detail.title"))
        .task(id: pendingJob) {
            if let pendingJob { await followRun(pendingJob) }
        }
        .confirmationDialog(automationText("delete.title"), isPresented: $confirmingDelete,
                            titleVisibility: .visible) {
            Button(automationText("delete"), role: .destructive) {
                Task {
                    await request.change({
                        try await client.deleteProgram(id: programID)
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
            Toggle(isOn: Binding(get: { program.enabled }, set: { enabled in
                Task {
                    await request.change({
                        try await client.setEnabled(id: program.id, enabled: enabled, expectedUpdatedAt: program.updatedAt)
                    }, refresh: refresh)
                }
            })) {
                Text("enabled", tableName: "Automations")
            }
            .toggleStyle(.switch)
            LabeledContent(automationText("rule"), value: program.schedule)
            if program.enabled,
               let next = program.triggers.filter(\.enabled).compactMap({ $0.nextRunAt.flatMap(ServerDate.parse) }).min() {
                LabeledContent(automationText("next"), value: next.formatted(date: .abbreviated, time: .shortened))
            }
            ForEach(program.triggers.filter { $0.enabled && $0.webhookUrl != nil }) { trigger in
                if let url = trigger.webhookUrl {
                    CopyAutomationAction(title: automationText("copy.webhook"), symbol: "link", value: url)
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
            .disabled(!program.enabled || pendingJob != nil)
        } footer: {
            if program.enabled { Text("enabled.scope", tableName: "Automations") }
        }
    }

    private func activity(_ snapshot: AutomationSnapshot) -> some View {
        Section {
            NavigationLink {
                RunHistory(client: client, programID: programID)
            } label: {
                if let latest = snapshot.events?.first(where: \.isRun) {
                    EventRow(event: latest)
                } else {
                    Text(snapshot.events == nil ? automationText("history.unavailable") : automationText("history.empty"))
                        .foregroundStyle(.secondary)
                }
            }
            .accessibilityHint(Text("history.title", tableName: "Automations"))
        } header: {
            Text("last.run", tableName: "Automations")
        }
    }

    private func access(_ snapshot: AutomationSnapshot) -> some View {
        let program = snapshot.program
        let names = program.permissions.secrets ?? []
        return Section {
            PermissionRows(permissions: program.permissions)
            if !names.isEmpty {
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
        } header: {
            Text("permissions", tableName: "Automations")
        }
    }

    private func versions(_ program: AutomationProgram) -> some View {
        let history = (program.versions ?? []).filter { $0.version != program.latestVersion }
            .sorted { $0.version > $1.version }
        return Section {
            if let source = program.source {
                NavigationLink {
                    AutomationSource(source: source, version: program.latestVersion)
                } label: {
                    LabeledContent(automationText("source"), value: "v\(program.latestVersion)")
                }
            }
            if !history.isEmpty {
                DisclosureGroup(automationText("versions")) {
                    ForEach(history) { version in
                        NavigationLink {
                            VersionPreview(client: client, programID: program.id,
                                           expectedUpdatedAt: program.updatedAt, version: version)
                        } label: {
                            LabeledContent("v\(version.version)", value: automationDate(version.createdAt))
                        }
                    }
                }
            }
        }
    }

    private func refresh() async {
        await request.load {
            async let history = try? client.events(programID: programID, limit: 30)
            let program = try await client.program(id: programID)
            var grants: CredentialGrants?
            if program.permissions.secrets?.isEmpty == false {
                grants = try? await client.grants(id: program.id)
            }
            return await AutomationSnapshot(program: program, events: history, grants: grants)
        }
    }

    /// A queued job is not a successful run. Match its completion by job ID and
    /// avoid polling once the user leaves the page or the short wait ends.
    private func followRun(_ id: String) async {
        for _ in 0..<6 {
            do {
                try await Task.sleep(for: .seconds(1))
                let events = try await client.events(programID: programID, limit: 15)
                guard !Task.isCancelled, pendingJob == id else { return }
                if events.contains(where: { $0.isRun && $0.jobID == id && $0.message != "retry scheduled" }) {
                    break
                }
            } catch {
                break
            }
        }
        guard !Task.isCancelled, pendingJob == id else { return }
        await refresh()
        pendingJob = nil
    }
}

private struct CopyAutomationAction: View {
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
