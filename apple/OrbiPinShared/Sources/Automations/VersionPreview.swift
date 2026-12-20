import OrbiPinCore
import SwiftUI

struct AutomationSource: View {
    let source: String
    let version: Int

    var body: some View {
        ScrollView([.horizontal, .vertical]) {
            Text(verbatim: source)
                .font(.system(.footnote, design: .monospaced))
                .textSelection(.enabled)
                .fixedSize(horizontal: true, vertical: true)
                .padding()
        }
        .defaultScrollAnchor(.topLeading)
        .navigationTitle(automationText("source.version \(String(version))"))
        #if os(iOS)
        .navigationBarTitleDisplayMode(.inline)
        #endif
    }
}

struct VersionPreview: View {
    let client: ManagementClient
    let programID: String
    let expectedUpdatedAt: String
    let version: AutomationVersion
    @Environment(\.dismiss) private var dismiss
    @State private var confirming = false
    @State private var saving = false
    @State private var stale = false
    @State private var failure: String?

    var body: some View {
        Form {
            Section {
                LabeledContent(automationText("created"), value: automationDate(version.createdAt))
                NavigationLink {
                    AutomationSource(source: version.source, version: version.version)
                } label: {
                    Label(automationText("source"), systemImage: "chevron.left.forwardslash.chevron.right")
                }
            }
            Section {
                PermissionRows(permissions: version.permissions)
            } header: {
                Text("permissions", tableName: "Automations")
            }
            Section {
                Button(automationText("rollback"), role: .destructive) { confirming = true }
            } footer: {
                Text("rollback.scope", tableName: "Automations")
            }
        }
        .disabled(saving || stale)
        .formStyle(.grouped)
        .navigationTitle("v\(version.version)")
        #if os(iOS)
        .navigationBarTitleDisplayMode(.inline)
        #endif
        .confirmationDialog(automationText("rollback.title \(String(version.version))"),
                            isPresented: $confirming, titleVisibility: .visible) {
            Button(automationText("rollback.confirm"), role: .destructive) { rollback() }
            Button(automationText("cancel"), role: .cancel) {}
        } message: {
            Text("rollback.note", tableName: "Automations")
        }
        .alert(automationText("error.title"), isPresented: Binding(
            get: { failure != nil }, set: { if !$0 { failure = nil } }
        )) {
            Button(automationText("ok"), role: .cancel) { if stale { dismiss() } }
        } message: {
            Text(verbatim: failure ?? "")
        }
    }

    private func rollback() {
        guard !saving, !stale else { return }
        saving = true
        Task { @MainActor in
            defer { saving = false }
            do {
                try await client.rollback(id: programID, to: version, expectedUpdatedAt: expectedUpdatedAt)
                dismiss()
            } catch {
                stale = AutomationFailure.changed(error)
                failure = AutomationFailure.describe(error)
            }
        }
    }
}
