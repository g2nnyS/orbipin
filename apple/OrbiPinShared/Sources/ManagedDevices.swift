import CoreImage.CIFilterBuiltins
import OrbiPinCore
import SwiftUI

struct ManagedDevices: View {
    let client: ManagementClient
    @ObservedObject var session: DeviceSession
    @State private var devices: [Device] = []
    @State private var inviting = false
    @State private var editing: Device?
    @State private var name = ""
    @State private var selected: Device?
    @State private var deleting = false
    @State private var busy = false
    @State private var error: String?

    var body: some View {
        List {
            Button { inviting = true } label: { Label("devices.add", systemImage: "plus") }
            ForEach(devices) { device in
                deviceRow(device)
            }
            Button("common.refresh") { Task { await load() } }
        }
        .disabled(busy)
        .navigationTitle("manage.devices")
        .task { await load() }
        .refreshable { await load() }
        .sheet(isPresented: $inviting, onDismiss: { Task { await load() } }) {
            DeviceInviteSheet(client: client)
        }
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
        .confirmationDialog(confirmLabel, isPresented: Binding(
            get: { selected != nil }, set: { if !$0 { selected = nil } }
        ), titleVisibility: .visible, presenting: selected) { device in
            Button(confirmLabel, role: deleting || device.isAdmin == true ? .destructive : nil) {
                let remove = deleting
                mutate {
                    if remove { try await client.revokeDevice(id: device.id) }
                    else { try await client.setAdmin(id: device.id, enabled: device.isAdmin != true) }
                }
            }
            Button("common.cancel", role: .cancel) {}
        } message: { device in
            if deleting { Text("devices.revokeWarning \(device.name)") }
            else if device.isAdmin == true { Text("devices.demoteWarning \(device.name)") }
            else { Text("devices.promoteWarning \(device.name)") }
        }
        .managementError($error)
    }

    private var confirmLabel: LocalizedStringKey {
        if deleting { return "devices.remove" }
        return selected?.isAdmin == true ? "devices.demote" : "devices.promote"
    }

    private func deviceRow(_ device: Device) -> some View {
        let current = device.id == session.store.deviceId
        return HStack(spacing: 12) {
            Image(systemName: device.platform == "macos" ? "desktopcomputer" : "iphone")
                .foregroundStyle(AppStyle.brand)
            VStack(alignment: .leading, spacing: 5) {
                Text(verbatim: device.name).font(.headline)
                HStack(spacing: 8) {
                    if current { Text("devices.this") }
                    if device.isAdmin == true { Text("device.admin") }
                    if device.online == true { Text("devices.online") }
                    else { Text("devices.offline") }
                }
                .font(.footnote).foregroundStyle(.secondary)
            }
            Spacer()
            Menu {
                Button("devices.rename") { name = device.name; editing = device }
                if !current {
                    if device.isAdmin == true || device.canManage == true {
                        Button(LocalizedStringKey(device.isAdmin == true ? "devices.demote" : "devices.promote")) {
                            deleting = false
                            selected = device
                        }
                    }
                    Button("devices.remove", role: .destructive) {
                        deleting = true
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

private struct DeviceInviteSheet: View {
    let client: ManagementClient
    @Environment(\.dismiss) private var dismiss
    @State private var invitation: DeviceInvitation?
    @State private var image: CGImage?
    @State private var error: String?
    @State private var copied = false
    @State private var busy = false

    var body: some View {
        ScrollView {
            VStack(spacing: 16) {
                Text("devices.add").font(.title2.bold())
                if let invitation, let expiry = ServerDate.parse(invitation.expiresAt),
                   let link = PairingLink.invitation(server: client.baseURL, code: invitation.code) {
                    TimelineView(.periodic(from: .now, by: 1)) { context in
                        if context.date < expiry {
                            invitationContent(invitation, expires: expiry, link: link)
                        } else {
                            Text("devices.expired")
                            Button("devices.newCode") { Task { await generate() } }
                        }
                    }
                } else if busy {
                    ProgressView()
                } else {
                    Button("devices.newCode") { Task { await generate() } }
                }
                Button("common.done") { dismiss() }.buttonStyle(.borderless).frame(minHeight: 38)
            }.padding(24)
        }
        .task { await generate() }
        .managementError($error)
        .managementSheet()
        #if os(iOS)
        .presentationDetents([.large])
        #endif
    }

    @ViewBuilder
    private func invitationContent(_ invitation: DeviceInvitation, expires: Date, link: URL) -> some View {
        if let image {
            Image(decorative: image, scale: 1)
                .interpolation(.none).resizable().scaledToFit().frame(width: 190, height: 190)
                .padding(12).background(.white, in: RoundedRectangle(cornerRadius: 16))
        }
        Text(verbatim: invitation.code).font(.largeTitle.monospacedDigit().bold()).tracking(4).textSelection(.enabled)
        Text(verbatim: client.baseURL.absoluteString).textSelection(.enabled).font(.callout)
        HStack(spacing: 6) {
            Text("devices.validUntil")
            Text(expires, style: .time)
        }.font(.footnote).foregroundStyle(.secondary)
        ShareLink(item: link.absoluteString) {
            Label("devices.share", systemImage: "square.and.arrow.up").frame(maxWidth: .infinity)
        }
        .buttonStyle(.borderedProminent).controlSize(.large)
        Button {
            Clipboard.copy(link.absoluteString, sensitive: true)
            copied = true
        } label: {
            Text(LocalizedStringKey(copied ? "common.copied" : "devices.copy"))
        }.buttonStyle(.borderless)
    }

    private func generate() async {
        guard !busy else { return }
        busy = true
        defer { busy = false }
        invitation = nil
        image = nil
        copied = false
        do {
            let result = try await client.pairingCode()
            guard let link = PairingLink.invitation(server: client.baseURL, code: result.code),
                  ServerDate.parse(result.expiresAt) != nil else { throw OrbiPinError.invalidResponse }
            let filter = CIFilter.qrCodeGenerator()
            filter.message = Data(link.absoluteString.utf8)
            filter.correctionLevel = "M"
            if let qr = filter.outputImage {
                image = CIContext().createCGImage(qr, from: qr.extent)
            }
            invitation = result
        } catch { self.error = ManagementMessage.text(error) }
    }
}
