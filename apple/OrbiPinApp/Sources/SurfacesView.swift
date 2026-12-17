import OrbiPinCore
import OrbiPinUI
import SwiftUI

struct SurfacesView: View {
    @EnvironmentObject private var model: AppModel
    @State private var showDisconnect = false

    var body: some View {
        NavigationStack {
            List {
                Section("surfaces.section") {
                    if model.session.surfaces.isEmpty {
                        Text("surfaces.empty")
                            .foregroundStyle(.secondary)
                    } else {
                        ForEach(model.session.surfaces) { surface in
                            SurfaceRow(surface: surface) { actionId, params in
                                try await model.session.submitAction(
                                    surfaceId: surface.id,
                                    actionId: actionId,
                                    params: params
                                )
                            }
                        }
                    }
                }

                Section("device.section") {
                    LabeledContent("device.server", value: serverDisplay)
                    LabeledContent("connection.label", value: connectionText)
                    LabeledContent("device.push", value: pushText)
                    Button("device.disconnect", role: .destructive) {
                        showDisconnect = true
                    }
                }
            }
            .navigationTitle("OrbiPin")
            .toolbar {
                ToolbarItem(placement: .topBarTrailing) {
                    Button {
                        Task { await model.session.refresh() }
                    } label: {
                        Image(systemName: "arrow.clockwise")
                    }
                    .accessibilityLabel(Text("common.refresh"))
                }
            }
            .refreshable {
                await model.session.refresh()
            }
            .confirmationDialog("device.disconnect_title", isPresented: $showDisconnect, titleVisibility: .visible) {
                Button("device.disconnect", role: .destructive) {
                    Task { await model.disconnect() }
                }
                Button("common.cancel", role: .cancel) {}
            }
        }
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

    private var pushText: String {
        if model.pushRegistered || model.session.device?.push?.app == true {
            return String(localized: "push.registered")
        }
        return String(localized: "push.unregistered")
    }
}

private struct SurfaceRow: View {
    let surface: Surface
    let submitAction: (String, [String: String]?) async throws -> Void
    @State private var optimisticToggles: [String: Bool] = [:]

    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            Text(surface.title)
                .font(.headline)
            SurfacePreview(
                surface: surface,
                submit: submit,
                toggleValue: { node in optimisticToggles[node.actionId] ?? node.isOn },
                setToggle: { node, isOn in submitToggle(node: node, isOn: isOn) }
            )
        }
        .padding(.vertical, 4)
        .onChange(of: surface.version) { _, _ in
            optimisticToggles.removeAll()
        }
    }

    private func submit(actionId: String, params: [String: String]?) {
        Task {
            try? await submitAction(actionId, params)
        }
    }

    private func submitToggle(node: ToggleNode, isOn: Bool) {
        optimisticToggles[node.actionId] = isOn
        Task {
            do {
                try await submitAction(node.actionId, node.params)
            } catch {
                // Roll back the optimistic switch state when the server is unreachable.
                if optimisticToggles[node.actionId] == isOn {
                    optimisticToggles.removeValue(forKey: node.actionId)
                }
            }
        }
    }
}

private struct SurfacePreview: View {
    let surface: Surface
    let submit: (String, [String: String]?) -> Void
    let toggleValue: (ToggleNode) -> Bool
    let setToggle: (ToggleNode, Bool) -> Void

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
            Color(.secondarySystemBackground),
            in: RoundedRectangle(cornerRadius: 20, style: .continuous)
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
                            get: { toggleValue(node) },
                            set: { newValue in setToggle(node, newValue) }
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
