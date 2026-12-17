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
        VStack(alignment: .leading, spacing: 12) {
            TextField("pair.server_url", text: $serverURL)
                .textFieldStyle(.roundedBorder)
                .autocorrectionDisabled()
            TextField("pair.code", text: $code)
                .textFieldStyle(.roundedBorder)
                .autocorrectionDisabled()
            if let error = model.pairingError {
                Text(error)
                    .font(.callout)
                    .foregroundStyle(.red)
            }
            HStack {
                Spacer()
                Button {
                    let url = serverURL
                    let pairingCode = code
                    Task { await model.pair(serverURLText: url, code: pairingCode) }
                } label: {
                    if model.isPairing {
                        ProgressView()
                            .controlSize(.small)
                    } else {
                        Text("pair.action")
                    }
                }
                .disabled(!canSubmit)
                .keyboardShortcut(.defaultAction)
            }
        }
        .padding(24)
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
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
