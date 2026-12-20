import Foundation
import OrbiPinCore

enum AppMessage {
    static func forError(_ error: Error) -> String {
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
