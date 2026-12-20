import Combine
import OrbiPinCore
import UIKit
import WidgetKit

@MainActor
final class AppModel: ObservableObject {
    let session: DeviceSession
    private let liveActivities = LiveActivityManager()
    private var cancellables = Set<AnyCancellable>()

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
        session.onRevoked = { [weak self] in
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
        guard session.isSignedIn else { return }
        liveActivities.start()
        session.start()
        PushRegistrar.shared.register()
        await uploadPendingPushTokens()
        await liveActivities.registerCurrentTokensIfNeeded()
    }

    func disconnect() async {
        if session.isSignedIn { session.disconnect() }
        WidgetCenter.shared.reloadTimelines(ofKind: "OrbiPinSurface")
        await liveActivities.stopAndEndAll()
    }

    // MARK: - Push tokens

    private func handleAppPushToken(_ hex: String) async {
        guard session.isSignedIn else { return }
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
            } catch {
                // Retried on next connect / start.
            }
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
