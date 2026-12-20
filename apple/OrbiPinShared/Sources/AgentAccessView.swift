import OrbiPinCore
import SwiftUI

struct AgentAccessView: View {
    let client: ManagementClient
    @State private var agents: [AgentAccess]?
    @State private var adding = false
    @State private var revoking: AgentAccess?
    @State private var busy = false
    @State private var error: String?

    var body: some View {
        List {
            Button { adding = true } label: { Label("agents.add", systemImage: "plus") }
            if let agents {
                if agents.isEmpty {
                    ContentUnavailableView("agents.none", systemImage: "person.crop.circle.badge.plus")
                }
                ForEach(agents, id: \.id) { agent in
                    HStack {
                        VStack(alignment: .leading, spacing: 5) {
                            Text(verbatim: agent.name).font(.headline)
                            if let last = agent.lastUsedAt, !last.isEmpty {
                                Text("agents.last \(ManagementMessage.date(last))").font(.footnote).foregroundStyle(.secondary)
                            } else {
                                Text("agents.created \(ManagementMessage.date(agent.createdAt))").font(.footnote).foregroundStyle(.secondary)
                            }
                        }
                        Spacer()
                        Button("agents.revoke", role: .destructive) { revoking = agent }
                            .buttonStyle(.borderless)
                    }
                    .padding(.vertical, 5)
                }
            } else { ProgressView() }
        }
        .navigationTitle("manage.agents")
        .disabled(busy)
        .task { await load() }
        .refreshable { await load() }
        .sheet(isPresented: $adding, onDismiss: { Task { await load() } }) {
            AgentEnrollment(client: client)
        }
        .confirmationDialog("agents.confirm", isPresented: Binding(
            get: { revoking != nil }, set: { if !$0 { revoking = nil } }
        ), titleVisibility: .visible, presenting: revoking) { agent in
            Button("agents.revoke", role: .destructive) { Task { await revoke(agent.id) } }
            Button("common.cancel", role: .cancel) {}
        } message: { agent in Text("agents.warning \(agent.name)") }
        .managementError($error)
    }

    private func load() async {
        do { agents = try await client.agents().filter { $0.revokedAt?.isEmpty != false } }
        catch { if !Task.isCancelled { self.error = ManagementMessage.text(error) } }
    }

    private func revoke(_ id: String) async {
        busy = true
        defer { busy = false }
        do { try await client.revokeAgent(id: id); await load() }
        catch { self.error = ManagementMessage.text(error) }
    }
}

struct AgentEnrollment: View {
    let client: ManagementClient
    @Environment(\.dismiss) private var dismiss
    @State private var name = ""
    @State private var prompt: String?
    @State private var busy = false
    @State private var copied = false
    @State private var error: String?
    @FocusState private var focused: Bool

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 20) {
                Text("agents.add").font(.title2.bold())
                if let prompt {
                    Label(name, systemImage: "checkmark.circle.fill").foregroundStyle(AppStyle.brand)
                    Text("agents.once").foregroundStyle(.secondary)
                    DisclosureGroup("agents.preview") {
                        Text(verbatim: prompt).font(.footnote).textSelection(.enabled)
                            .frame(maxWidth: .infinity, alignment: .leading).padding(.top, 10)
                    }
                    Button {
                        Clipboard.copy(prompt, sensitive: true)
                        copied = true
                    } label: {
                        Label(LocalizedStringKey(copied ? "common.copied" : "agents.copy"),
                              systemImage: copied ? "checkmark" : "doc.on.doc")
                            .frame(maxWidth: .infinity)
                    }
                    .buttonStyle(.borderedProminent).controlSize(.large)
                } else {
                    TextField("agents.name", text: $name)
                        .textFieldStyle(.roundedBorder).controlSize(.large).focused($focused)
                        .onSubmit { focused = false }
                    VStack(alignment: .leading, spacing: 8) {
                        Text("agents.scope")
                        Text("agents.sharing")
                            .foregroundStyle(.secondary)
                        Link("links.privacy", destination: OrbiPinClient.serviceURL.appending(path: "privacy"))
                    }
                    .font(.callout)
                    .fixedSize(horizontal: false, vertical: true)
                    Button(action: create) {
                        if busy { ProgressView().frame(maxWidth: .infinity) }
                        else { Text("agents.generate").frame(maxWidth: .infinity) }
                    }
                    .buttonStyle(.borderedProminent).controlSize(.large)
                    .disabled(trimmed.isEmpty)
                }
                Button { dismiss() } label: {
                    Text(LocalizedStringKey(prompt == nil ? "common.cancel" : "common.done"))
                        .frame(maxWidth: .infinity, minHeight: 36)
                }
                .buttonStyle(.borderless)
            }
            .padding(26).disabled(busy)
        }
        .onAppear { focused = true }
        .interactiveDismissDisabled(busy || (prompt != nil && !copied))
        .managementError($error)
        .managementSheet()
    }

    private var trimmed: String { name.trimmingCharacters(in: .whitespacesAndNewlines) }

    private func create() {
        guard !busy, !trimmed.isEmpty, prompt == nil else { return }
        busy = true
        focused = false
        Task { @MainActor in
            defer { busy = false }
            do { prompt = try await client.createAgent(name: trimmed) }
            catch { self.error = ManagementMessage.text(error) }
        }
    }
}
