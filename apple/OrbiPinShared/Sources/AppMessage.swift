import Foundation
import OrbiPinCore

enum AppMessage {
    static func forError(_ error: Error) -> String {
        switch error {
        case OrbiPinError.credentialStorage: return String(localized: "account.storage")
        case OrbiPinError.missingCredentials: return String(localized: "manage.denied")
        case OrbiPinError.transport: return String(localized: "account.offline")
        case OrbiPinError.server(429, _, _): return String(localized: "account.retryLater")
        case OrbiPinError.server(500..., _, _): return String(localized: "account.unavailable")
        default: return String(localized: "manage.failed")
        }
    }
}
