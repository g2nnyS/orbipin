import Combine
import OrbiPinCore
import UIKit
import WidgetKit

@MainActor
final class AppModel: ObservableObject {
    let session: DeviceSession
    private let liveActivities = LiveActivityManager()
    private var cancellables = Set<AnyCancellable>()

    @Published var isPairing = false
    @Published var pairingError: String?
    @Published var pushRegistered = false

    init() {
        let session = DeviceSession()
        self.session = session

        session.objectWillChange
            .sink { [weak self] _ in
                self?.objectWillChange.send()
            }
            .store(in: &cancellables)

        session.onSurfacesReplaced = { [weak self] surfaces in
            Task { @MainActor [weak self] in
                self?.handleSurfacesReplaced(surfaces)
            }
        }
        session.onSurfaceUpdated = { [weak self] surface in
            Task { @MainActor [weak self] in
                self?.handleSurfaceUpdated(surface)
            }
        }
        session.onSurfaceEnded = { [weak self] surface in
            Task { @MainActor [weak self] in
                self?.handleSurfaceEnded(surface)
            }
        }
        PushRegistrar.shared.onToken = { [weak self] hex in
            Task { @MainActor [weak self] in
                await self?.handleAppPushToken(hex)
            }
        }
    }

    // MARK: - Lifecycle

    func start() async {
        guard session.isPaired else { return }
        liveActivities.start()
        session.start()
        PushRegistrar.shared.register()
        await uploadPendingPushTokens()
        await liveActivities.registerCurrentTokensIfNeeded()
    }

    // MARK: - Pairing

    func pair(serverURLText: String, code: String) async {
        let trimmedURL = serverURLText.trimmingCharacters(in: .whitespacesAndNewlines)
        let trimmedCode = code.trimmingCharacters(in: .whitespacesAndNewlines)
        guard let url = OrbiPinClient.normalizeBaseURL(trimmedURL) else {
            pairingError = String(localized: "pair.error.invalid_url")
            return
        }
        guard !trimmedCode.isEmpty else {
            pairingError = String(localized: "pair.error.missing_code")
            return
        }

        isPairing = true
        pairingError = nil
        defer { isPairing = false }

        let device = UIDevice.current
        let capabilities = DeviceCapabilities(
            widgets: true,
            liveActivities: true,
            dynamicIsland: device.userInterfaceIdiom == .phone,
            lockScreen: true,
            menuBar: false
        )

        liveActivities.start()
        do {
            try await session.pair(
                serverURL: url,
                code: trimmedCode,
                name: device.name,
                platform: "ios",
                model: device.model,
                osVersion: device.systemVersion,
                capabilities: capabilities
            )
            PushRegistrar.shared.register()
            await uploadPendingPushTokens()
            await liveActivities.registerCurrentTokensIfNeeded()
        } catch {
            pairingError = Self.message(for: error)
        }
    }

    func disconnect() async {
        await liveActivities.stopAndEndAll()
        session.disconnect()
        pushRegistered = false
        pairingError = nil
        WidgetCenter.shared.reloadTimelines(ofKind: "OrbiPinSurface")
    }

    // MARK: - Push tokens

    private func handleAppPushToken(_ hex: String) async {
        session.store.appPushToken = hex
        await uploadPendingPushTokens()
    }

    private func uploadPendingPushTokens() async {
        let store = session.store
        guard let client = session.makeClient(timeout: 10) else { return }

        if let token = store.pendingAppPushToken() {
            do {
                try await client.registerPushToken(kind: .app, token: token)
                store.uploadedAppPushToken = token
                pushRegistered = true
            } catch {
                // Retried on next connect / start.
            }
        } else if store.uploadedAppPushToken != nil {
            pushRegistered = true
        }

        if let token = store.pendingWidgetPushToken() {
            do {
                try await client.registerPushToken(kind: .widget, token: token)
                store.uploadedWidgetPushToken = token
            } catch {
                // Retried on next connect / start.
            }
        }
    }

    // MARK: - Surface coordination

    private func handleSurfacesReplaced(_ surfaces: [Surface]) {
        WidgetCenter.shared.reloadTimelines(ofKind: "OrbiPinSurface")
        liveActivities.reconcile(activeSurfaces: surfaces)
    }

    private func handleSurfaceUpdated(_ surface: Surface) {
        WidgetCenter.shared.reloadTimelines(ofKind: "OrbiPinSurface")
        liveActivities.handleUpdated(surface)
    }

    private func handleSurfaceEnded(_ surface: Surface) {
        WidgetCenter.shared.reloadTimelines(ofKind: "OrbiPinSurface")
        liveActivities.handleEnded(surface)
    }

    // MARK: - Error copy

    static func message(for error: Error) -> String {
        guard let error = error as? OrbiPinError else {
            return String(localized: "pair.error.transport")
        }
        switch error {
        case .invalidURL:
            return String(localized: "pair.error.invalid_url")
        case .missingCredentials:
            return String(localized: "pair.error.not_paired")
        case .transport:
            return String(localized: "pair.error.transport")
        case .invalidResponse, .decoding:
            return String(localized: "pair.error.response")
        case .server(let status, let code, _):
            switch code {
            case "invalid_code":
                return String(localized: "pair.error.invalid_code")
            case "invalid_name", "invalid_platform", "invalid_action":
                return String(localized: "pair.error.device_info")
            case "unauthorized":
                return String(localized: "pair.error.unauthorized")
            default:
                if status >= 500 {
                    return String(localized: "pair.error.server_unavailable")
                }
                return String(localized: "pair.error.request_failed")
            }
        }
    }
}
