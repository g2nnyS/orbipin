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
            WidgetCenter.shared.reloadTimelines(ofKind: "OrbiPinSurface")
            self?.liveActivities.reconcile(activeSurfaces: surfaces)
        }
        session.onPairingReplaced = { [weak self] in
            guard let self else { return }
            WidgetCenter.shared.reloadTimelines(ofKind: "OrbiPinSurface")
            await liveActivities.stopAndEndAll()
            guard self.session.isPaired else { return }
            liveActivities.start()
            PushRegistrar.shared.register()
            await uploadPendingPushTokens()
            await liveActivities.registerCurrentTokensIfNeeded()
        }
        session.onRevoked = { [weak self] in
            self?.pairingError = String(localized: "pair.error.unauthorized")
            self?.pushRegistered = false
            WidgetCenter.shared.reloadTimelines(ofKind: "OrbiPinSurface")
            Task { await self?.liveActivities.stopAndEndAll() }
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
        guard !isPairing else { return }
        let trimmedURL = serverURLText.trimmingCharacters(in: .whitespacesAndNewlines)
        let trimmedCode = code.trimmingCharacters(in: .whitespacesAndNewlines)
        guard let url = OrbiPinClient.normalizeBaseURL(trimmedURL) else {
            pairingError = String(localized: "pair.error.invalid_url")
            return
        }
        guard PairingLink.validCode(trimmedCode) else {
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
            guard session.isPaired else { return }
            liveActivities.start()
            PushRegistrar.shared.register()
            await uploadPendingPushTokens()
            await liveActivities.registerCurrentTokensIfNeeded()
        } catch {
            pairingError = AppMessage.forError(error)
        }
    }

    func disconnect() async {
        if session.isPaired { session.disconnect() }
        pushRegistered = false
        pairingError = nil
        WidgetCenter.shared.reloadTimelines(ofKind: "OrbiPinSurface")
        await liveActivities.stopAndEndAll()
    }

    // MARK: - Push tokens

    private func handleAppPushToken(_ hex: String) async {
        guard session.isPaired else { return }
        session.store.appPushToken = hex
        await uploadPendingPushTokens()
    }

    private func uploadPendingPushTokens() async {
        let store = session.store
        guard let client = session.makeClient(timeout: 10) else { return }

        let device = store.deviceId
        if let token = store.pendingAppPushToken() {
            do {
                try await client.registerPushToken(kind: .app, token: token)
                guard store.deviceId == device else { return }
                store.uploadedAppPushToken = token
                pushRegistered = true
            } catch {
                // Retried on next connect / start.
            }
        } else if store.uploadedAppPushToken != nil {
            pushRegistered = true
        }

        guard store.deviceId == device else { return }
        #if compiler(>=6.2)
        if #available(iOS 26, *), let info = await WidgetCenter.shared.currentPushInfo {
            guard store.deviceId == device else { return }
            store.widgetPushToken = info.token.hexString
        }
        #endif
        if let token = store.pendingWidgetPushToken() {
            do {
                try await client.registerPushToken(kind: .widget, token: token)
                guard store.deviceId == device else { return }
                store.uploadedWidgetPushToken = token
            } catch {
                // Retried on next connect / start.
            }
        }
    }
}
