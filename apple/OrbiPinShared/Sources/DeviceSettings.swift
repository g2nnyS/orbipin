import AuthenticationServices
import OrbiPinCore
import SwiftUI
#if os(iOS)
import UserNotifications
#endif

struct DeviceSettings: View {
    @ObservedObject var session: DeviceSession
    let disconnect: () async -> Void
    @Environment(\.authorizationController) private var authorizationController
    @State private var confirmingSignOut = false
    @State private var confirmingDeletion = false
    @State private var offline = false
    @State private var busy = false
    @State private var failure: String?
    #if os(iOS)
    @Environment(\.scenePhase) private var scenePhase
    @State private var notificationsDenied = false
    #endif

    var body: some View {
        Form {
            if session.managementStorageFailed {
                Text("manage.storageWarning").foregroundStyle(.orange)
            }
            if let client = session.management {
                managementLinks(client)
            }
            #if os(iOS)
            if notificationsDenied, let url = URL(string: UIApplication.openNotificationSettingsURLString) {
                Section {
                    Link(destination: url) {
                        Label("device.notificationSettings", systemImage: "bell.slash")
                    }
                }
            }
            #endif
            Section {
                Link(destination: OrbiPinClient.serviceURL.appending(path: "support")) {
                    Label("links.support", systemImage: "questionmark.circle")
                }
                if let contact = URL(string: "mailto:lky02@icloud.com") {
                    Link(destination: contact) {
                        Label {
                            Text(verbatim: "lky02@icloud.com").textSelection(.enabled)
                        } icon: { Image(systemName: "envelope") }
                    }
                }
                Link(destination: OrbiPinClient.serviceURL.appending(path: "privacy")) {
                    Label("links.privacy", systemImage: "hand.raised")
                }
            }
            Section("account.title") {
                Button("account.signOut", role: .destructive) { confirmingSignOut = true }
                if session.management != nil {
                    Button("account.delete", role: .destructive) { confirmingDeletion = true }
                }
                if busy { ProgressView() }
            }
        }
        .formStyle(.grouped)
        .disabled(busy)
        .navigationTitle("device.settings")
        #if os(iOS)
        .navigationBarTitleDisplayMode(.inline)
        .task(id: scenePhase) {
            guard scenePhase == .active else { return }
            let settings = await UNUserNotificationCenter.current().notificationSettings()
            guard !Task.isCancelled else { return }
            notificationsDenied = settings.authorizationStatus == .denied
        }
        #endif
        .confirmationDialog("account.signOutTitle", isPresented: $confirmingSignOut, titleVisibility: .visible) {
            Button("account.signOut", role: .destructive) { Task { await signOut() } }
            Button("common.cancel", role: .cancel) {}
        } message: { Text("account.signOutNote") }
        .alert("account.deleteTitle", isPresented: $confirmingDeletion) {
            Button("account.delete", role: .destructive) { Task { await deleteAccount() } }
            Button("common.cancel", role: .cancel) {}
        } message: { Text("account.deleteNote") }
        .alert("device.offline", isPresented: $offline) {
            Button("device.local", role: .destructive) { Task { await disconnect() } }
            Button("common.cancel", role: .cancel) {}
        } message: { Text("device.localWarning") }
        .managementError($failure)
    }

    @ViewBuilder
    private func managementLinks(_ client: ManagementClient) -> some View {
        Section {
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
        Section {
            NavigationLink { AutomationList(client: client) } label: {
                Label("manage.automations", systemImage: "bolt")
            }
            NavigationLink { RunHistory(client: client, programID: nil) } label: {
                Label("manage.history", systemImage: "clock.arrow.circlepath")
            }
            NavigationLink { RemovedCards(client: client) } label: {
                Label("manage.removed", systemImage: "trash")
            }
        }
    }

    @MainActor
    private func deleteAccount() async {
        guard !busy, let id = session.store.deviceId else { return }
        busy = true
        defer { busy = false }
        do {
            let authorization = try await authorizationController.appleAuthorization()
            guard session.store.deviceId == id else { return }
            try await session.deleteAccount(confirmedBy: authorization.proof)
            await disconnect()
        } catch ASAuthorizationError.canceled {
            return
        } catch is CancellationError {
            return
        } catch {
            failure = AppMessage.forError(error)
        }
    }

    @MainActor
    private func signOut() async {
        guard !busy else { return }
        busy = true
        defer { busy = false }
        do {
            try await session.signOut()
            await disconnect()
        } catch OrbiPinError.transport {
            offline = true
        } catch {
            failure = ManagementMessage.text(error)
        }
    }
}
