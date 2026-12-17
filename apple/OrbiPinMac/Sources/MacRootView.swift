import AppKit
import OrbiPinCore
import OrbiPinUI
import SwiftUI

struct MacRootView: View {
    @ObservedObject var model: MacModel

    @State private var serverURL = ""
    @State private var code = ""

    private var canSubmit: Bool {
        !model.isPairing
            && !serverURL.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
            && !code.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
    }

    var body: some View {
        Group {
            if model.session.isPaired {
                pairedView
            } else {
                pairingView
            }
        }
        .frame(minWidth: 380, minHeight: 460)
    }

    // MARK: - Pairing

    private var pairingView: some View {
        VStack(spacing: 12) {
            TextField("pair.server_url", text: $serverURL)
                .textFieldStyle(.roundedBorder)
                .autocorrectionDisabled()
                .onChange(of: serverURL) { _, _ in clearPairingError() }
            TextField("pair.code", text: $code)
                .textFieldStyle(.roundedBorder)
                .autocorrectionDisabled()
                .onChange(of: code) { _, newValue in
                    let digits = String(newValue.filter(\.isNumber).prefix(6))
                    if digits != newValue {
                        code = digits
                        return
                    }
                    clearPairingError()
                    if digits.count == 6, canSubmit {
                        submit()
                    }
                }
            if let error = model.pairingError {
                Text(error)
                    .font(.callout)
                    .foregroundStyle(.red)
                    .frame(maxWidth: .infinity, alignment: .leading)
            }
            Button {
                submit()
            } label: {
                if model.isPairing {
                    ProgressView()
                        .controlSize(.small)
                        .frame(maxWidth: .infinity)
                } else {
                    Text("pair.action")
                        .frame(maxWidth: .infinity)
                }
            }
            .buttonStyle(.borderedProminent)
            .controlSize(.large)
            .tint(OrbiPalette.standard.brand)
            .disabled(!canSubmit)
            .keyboardShortcut(.defaultAction)
        }
        .frame(maxWidth: 320)
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .center)
        .padding(24)
    }

    private func clearPairingError() {
        if model.pairingError != nil {
            model.pairingError = nil
        }
    }

    private func submit() {
        guard canSubmit else { return }
        let url = serverURL
        let pairingCode = code
        Task { await model.pair(serverURLText: url, code: pairingCode) }
    }

    // MARK: - Paired

    private var pairedView: some View {
        List {
            Section("surfaces.section") {
                if model.session.surfaces.isEmpty {
                    Text("surfaces.empty")
                        .foregroundStyle(.secondary)
                } else {
                    ForEach(model.session.surfaces) { surface in
                        VStack(alignment: .leading, spacing: 8) {
                            Text(surface.title)
                                .font(.headline)
                            MacSurfacePreview(surface: surface) { actionId, params in
                                Task {
                                    try? await model.session.submitAction(
                                        surfaceId: surface.id,
                                        actionId: actionId,
                                        params: params
                                    )
                                }
                            }
                        }
                        .padding(.vertical, 4)
                    }
                }
            }

            Section("device.section") {
                LabeledContent("device.server", value: serverDisplay)
                LabeledContent("connection.label", value: connectionText)
                Button("device.disconnect", role: .destructive) {
                    Task { await model.disconnect() }
                }
            }
        }
        .listStyle(.inset)
    }

    private var serverDisplay: String {
        guard let url = model.session.store.serverURL else { return "" }
        if let host = url.host {
            if let port = url.port {
                return "\(host):\(port)"
            }
            return host
        }
        return url.absoluteString
    }

    private var connectionText: String {
        switch model.session.connection {
        case .connected:
            return String(localized: "connection.connected")
        case .connecting:
            return String(localized: "connection.connecting")
        case .waiting:
            return String(localized: "connection.reconnecting")
        case .disconnected:
            return String(localized: "connection.disconnected")
        }
    }
}

struct MacSurfacePreview: View {
    let surface: Surface
    let submit: (String, [String: String]?) -> Void

    var body: some View {
        OrbiPinView(
            document: surface.view,
            variant: .widgetMedium,
            surfaceId: surface.id,
            interaction: interaction,
            context: .app
        )
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(16)
        .background(
            Color.primary.opacity(0.06),
            in: RoundedRectangle(cornerRadius: 16, style: .continuous)
        )
    }

    private var interaction: OrbiPinInteraction {
        OrbiPinInteraction(
            button: { node, _ in
                AnyView(
                    Button {
                        submit(node.actionId, node.params)
                    } label: {
                        OrbiPinButtonLabel(node: node)
                    }
                    .orbiButtonStyle(node.resolvedStyle)
                )
            },
            toggle: { node, _ in
                AnyView(
                    Toggle(
                        isOn: Binding(
                            get: { node.isOn },
                            set: { _ in submit(node.actionId, node.params) }
                        )
                    ) {
                        OrbiPinToggleLabel(node: node)
                    }
                    .toggleStyle(.switch)
                    .tint(OrbiPalette.standard.brand)
                )
            }
        )
    }
}

struct MacMenuBarLabel: View {
    @ObservedObject var model: MacModel

    var body: some View {
        if let surface = model.session.surfaces.first {
            OrbiPinView(
                document: surface.view,
                variant: .menuBar,
                surfaceId: surface.id
            )
        } else {
            Image(systemName: "square.stack")
                .accessibilityLabel(Text(verbatim: "OrbiPin"))
        }
    }
}

struct MacMenuBarMenu: View {
    @ObservedObject var model: MacModel
    @Environment(\.openWindow) private var openWindow

    var body: some View {
        if model.session.isPaired {
            ForEach(model.session.surfaces) { surface in
                Text(surface.title)
            }
            Divider()
        }
        Button("menu.open") {
            openWindow(id: "main")
            NSApp.activate(ignoringOtherApps: true)
        }
        Button("menu.quit") {
            NSApp.terminate(nil)
        }
    }
}
