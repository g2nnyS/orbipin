import OrbiPinCore
import SwiftUI

struct ManagedDevices: View {
    let client: ManagementClient
    @ObservedObject var session: DeviceSession
    @State private var devices: [Device] = []
    @State private var editing: Device?
    @State private var name = ""
    @State private var selected: Device?
    @State private var busy = false
    @State private var error: String?

    var body: some View {
        List {
            Section {
                ForEach(devices) { device in deviceRow(device) }
            } footer: {
                Text("devices.signIn")
            }
            Button("common.refresh") { Task { await load() } }
        }
        .disabled(busy)
        .navigationTitle("manage.devices")
        .task { await load() }
        .refreshable { await load() }
        .alert("devices.rename", isPresented: Binding(
            get: { editing != nil }, set: { if !$0 { editing = nil } }
        ), presenting: editing) { device in
            TextField("device.name", text: $name)
            Button("common.save") {
                let updated = name.trimmingCharacters(in: .whitespacesAndNewlines)
                mutate { try await client.renameDevice(id: device.id, name: updated) }
            }.disabled(name.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty)
            Button("common.cancel", role: .cancel) {}
        }
        .confirmationDialog("devices.remove", isPresented: Binding(
            get: { selected != nil }, set: { if !$0 { selected = nil } }
        ), titleVisibility: .visible, presenting: selected) { device in
            Button("devices.remove", role: .destructive) {
                mutate { try await client.revokeDevice(id: device.id) }
            }
            Button("common.cancel", role: .cancel) {}
        } message: { device in Text("devices.revokeWarning \(device.name)") }
        .managementError($error)
    }

    private func deviceRow(_ device: Device) -> some View {
        let current = device.id == session.store.deviceId
        return HStack(spacing: 12) {
            Image(systemName: device.platform == "macos" ? "desktopcomputer" : device.platform == "ipados" ? "ipad" : "iphone")
                .foregroundStyle(AppStyle.brand)
            VStack(alignment: .leading, spacing: 5) {
                Text(verbatim: device.name).font(.headline)
                HStack(spacing: 8) {
                    if current { Text("devices.this") }
                    if device.online == true { Text("devices.online") }
                    else { Text("devices.offline") }
                }
                .font(.footnote).foregroundStyle(.secondary)
            }
            Spacer()
            Menu {
                Button("devices.rename") { name = device.name; editing = device }
                if !current {
                    Button("devices.remove", role: .destructive) {
                        selected = device
                    }
                }
            } label: {
                Image(systemName: "ellipsis.circle").frame(width: 36, height: 36)
            }
            .menuStyle(.borderlessButton).fixedSize().accessibilityLabel(Text("common.actions"))
        }.padding(.vertical, 5)
    }

    private func load() async {
        do { devices = try await client.devices().filter { $0.revokedAt?.isEmpty != false } }
        catch { if !Task.isCancelled { self.error = ManagementMessage.text(error) } }
    }

    private func mutate(_ operation: @escaping () async throws -> Void) {
        guard !busy else { return }
        busy = true
        Task { @MainActor in
            defer { busy = false }
            do {
                try await operation()
                await load()
                await session.refresh()
            } catch { self.error = ManagementMessage.text(error) }
        }
    }
}
