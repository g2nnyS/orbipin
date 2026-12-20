import Combine
import Foundation
import OrbiPinCore
import WidgetKit

@MainActor
final class MacModel: ObservableObject {
    let session: DeviceSession
    private var cancellables = Set<AnyCancellable>()

    @Published var isPairing = false
    @Published var pairingError: String?

    init() {
        let session = DeviceSession()
        self.session = session
        session.objectWillChange
            .sink { [weak self] _ in
                self?.objectWillChange.send()
            }
            .store(in: &cancellables)
        session.onSurfacesReplaced = { _ in WidgetCenter.shared.reloadTimelines(ofKind: "OrbiPinSurface") }
        session.onPairingReplaced = {
            UserDefaults.standard.removeObject(forKey: "menuBarCard")
            WidgetCenter.shared.reloadTimelines(ofKind: "OrbiPinSurface")
        }
        session.onRevoked = { [weak self] in
            self?.pairingError = String(localized: "pair.error.unauthorized")
            UserDefaults.standard.removeObject(forKey: "menuBarCard")
            WidgetCenter.shared.reloadTimelines(ofKind: "OrbiPinSurface")
        }
    }

    func start() {
        guard session.isPaired else { return }
        session.start()
    }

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

        let version = ProcessInfo.processInfo.operatingSystemVersion
        let osVersion = "\(version.majorVersion).\(version.minorVersion)"
        let capabilities = DeviceCapabilities(
            widgets: true,
            liveActivities: false,
            dynamicIsland: false,
            lockScreen: false,
            menuBar: true
        )
        do {
            try await session.pair(
                serverURL: url,
                code: trimmedCode,
                name: Host.current().localizedName ?? "Mac",
                platform: "macos",
                model: "Mac",
                osVersion: osVersion,
                capabilities: capabilities
            )
        } catch {
            pairingError = AppMessage.forError(error)
        }
    }

    func disconnect() async {
        if session.isPaired { session.disconnect() }
        UserDefaults.standard.removeObject(forKey: "menuBarCard")
        WidgetCenter.shared.reloadTimelines(ofKind: "OrbiPinSurface")
        pairingError = nil
    }
}
