import OrbiPinCore
import SwiftUI

struct DeviceSettings: View {
    @ObservedObject var session: DeviceSession
    let disconnect: () async -> Void
    let requestRecovery: (PairingLink) -> Void
    @State private var confirming = false
    @State private var offline = false
    @State private var disconnecting = false
    @State private var failure: String?

    private var status: LocalizedStringKey {
        switch session.connection {
        case .connected: "connection.connected"
        case .connecting: "connection.connecting"
        case .waiting: "connection.reconnecting"
        case .disconnected: "connection.disconnected"
        }
    }

    var body: some View {
        Form {
            if session.managementStorageFailed {
                Text("manage.storageWarning").foregroundStyle(.orange)
            }
            if let client = session.management {
                managementLinks(client)
            }
            Section("device.section") {
                if let name = session.device?.name {
                    LabeledContent("device.name", value: name)
                }
                LabeledContent("device.role") {
                    if session.device?.isAdmin == true { Text("device.admin") }
                    else { Text("device.member") }
                }
                LabeledContent("connection.label") { Text(status) }
                if let date = session.lastSyncAt {
                    LabeledContent("device.sync", value: date.formatted(date: .abbreviated, time: .shortened))
                }
                DisclosureGroup("device.details") {
                    if let server = session.store.serverURL {
                        LabeledContent("device.server", value: server.absoluteString).textSelection(.enabled)
                    }
                    #if os(iOS)
                    LabeledContent("device.push") {
                        if session.store.uploadedAppPushToken != nil { Text("push.registered") }
                        else { Text("push.unregistered") }
                    }
                    #endif
                    if session.device?.isAdmin == true {
                        Button("recovery.paste") {
                            guard let text = Clipboard.read(), let link = PairingLink(text),
                                  link.isSetup, link.server == session.store.serverURL else {
                                failure = String(localized: "recovery.invalid")
                                return
                            }
                            requestRecovery(link)
                        }
                    }
                }
                if session.syncFailed { Text("sync.interrupted").foregroundStyle(.orange) }
                Button("common.refresh") { Task { await session.refresh() } }
            }
            Section {
                Button("device.disconnect", role: .destructive) { confirming = true }
                if disconnecting { ProgressView() }
            }
        }
        .formStyle(.grouped)
        .disabled(disconnecting)
        .navigationTitle("device.settings")
        #if os(iOS)
        .navigationBarTitleDisplayMode(.inline)
        #endif
        .confirmationDialog("device.disconnect_title", isPresented: $confirming, titleVisibility: .visible) {
            Button("device.disconnect", role: .destructive) { Task { await unpair() } }
            Button("common.cancel", role: .cancel) {}
        } message: { Text("device.disconnect.note") }
        .alert("device.offline", isPresented: $offline) {
            Button("device.local", role: .destructive) { Task { await disconnect() } }
            Button("common.cancel", role: .cancel) {}
        } message: { Text("device.localWarning") }
        .managementError($failure)
    }

    @ViewBuilder
    private func managementLinks(_ client: ManagementClient) -> some View {
        Section("manage.access") {
            NavigationLink { AgentAccessView(client: client) } label: {
                Label("manage.agents", systemImage: "person.crop.circle.badge.checkmark")
            }
            NavigationLink { ManagedDevices(client: client, session: session) } label: {
                Label("manage.devices", systemImage: "desktopcomputer")
            }
            NavigationLink { CredentialList(client: client) } label: {
                Label("manage.credentials", systemImage: "key")
            }
        }
        Section("manage.operations") {
            NavigationLink { AutomationList(client: client) } label: {
                Label("manage.automations", systemImage: "bolt")
            }
            NavigationLink { RunHistory(client: client, programID: nil) } label: {
                Label("manage.history", systemImage: "clock.arrow.circlepath")
            }
            NavigationLink { RemovedCards(client: client) } label: {
                Label("manage.removed", systemImage: "trash")
            }
            NavigationLink { ServerInfo(client: client) } label: {
                Label("manage.server", systemImage: "server.rack")
            }
        }
    }

    @MainActor
    private func unpair() async {
        guard !disconnecting else { return }
        disconnecting = true
        defer { disconnecting = false }
        do {
            try await session.unpair()
            await disconnect()
        } catch OrbiPinError.transport, OrbiPinError.server(status: 404, code: _, message: _) {
            offline = true
        } catch {
            failure = ManagementMessage.text(error)
        }
    }
}
