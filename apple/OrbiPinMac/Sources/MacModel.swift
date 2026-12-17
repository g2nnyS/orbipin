import Combine
import Foundation
import OrbiPinCore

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
    }

    func start() {
        guard session.isPaired else { return }
        session.start()
    }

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
            pairingError = Self.message(for: error)
        }
    }

    func disconnect() async {
        session.disconnect()
        pairingError = nil
    }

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
