import OrbiPinCore
import SwiftUI

/// Server errors may contain submitted values. Present only known, localized messages.
enum ManagementMessage {
    static func text(_ error: Error) -> String {
        guard let api = error as? OrbiPinError else { return String(localized: "manage.failed") }
        switch api {
        case .server(_, "last_admin", _): return String(localized: "manage.lastAdmin")
        case .server(401, _, _), .server(403, _, _): return String(localized: "manage.denied")
        case .server(404, _, _): return String(localized: "manage.notFound")
        case .server(409, _, _): return String(localized: "manage.conflict")
        case .server(400, _, _), .server(422, _, _): return String(localized: "manage.invalid")
        case .transport: return String(localized: "pair.error.transport")
        default: return String(localized: "manage.failed")
        }
    }

    static func date(_ raw: String) -> String {
        ServerDate.parse(raw)?.formatted(date: .abbreviated, time: .shortened) ?? raw
    }
}

extension View {
    func managementError(_ message: Binding<String?>) -> some View {
        alert("action.failed", isPresented: Binding(
            get: { message.wrappedValue != nil },
            set: { if !$0 { message.wrappedValue = nil } }
        )) {
            Button("common.ok", role: .cancel) {}
        } message: { Text(message.wrappedValue ?? "") }
    }

    func managementSheet() -> some View {
        self.tint(AppStyle.brand)
            #if os(macOS)
            .frame(width: 420, height: 490)
            #else
            .presentationDetents([.medium, .large])
            .presentationDragIndicator(.visible)
            #endif
    }
}

struct ServerInfo: View {
    let client: ManagementClient
    @State private var settings: ServerSettings?
    @State private var error: String?

    var body: some View {
        Form {
            if let settings {
                Section {
                    LabeledContent("device.server", value: settings.publicUrl).textSelection(.enabled)
                    LabeledContent("manage.version", value: settings.version)
                }
                Section("APNs") {
                    LabeledContent("manage.push") {
                        if settings.apns.configured { Text("manage.enabled") }
                        else { Text("manage.disabled") }
                    }
                    if settings.apns.configured {
                        LabeledContent("manage.environment", value: settings.apns.environment)
                        if let topic = settings.apns.topic { LabeledContent("manage.topic", value: topic) }
                    }
                }
            } else if error == nil {
                ProgressView()
            }
            Button("common.refresh") { Task { await load() } }
        }
        .formStyle(.grouped)
        .navigationTitle("manage.server")
        .task { await load() }
        .managementError($error)
    }

    private func load() async {
        do { settings = try await client.settings() }
        catch { self.error = ManagementMessage.text(error) }
    }
}
