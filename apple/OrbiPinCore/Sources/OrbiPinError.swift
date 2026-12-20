import Foundation

public enum OrbiPinError: Error, Equatable, LocalizedError, Sendable {
    case invalidURL
    case missingCredentials
    case credentialStorage
    case server(status: Int, code: String, message: String)
    case transport(String)
    case invalidResponse
    case decoding(String)

    public var errorDescription: String? {
        switch self {
        case .invalidURL:
            return "invalid server URL"
        case .missingCredentials:
            return "not signed in"
        case .credentialStorage:
            return "could not securely store credentials"
        case .server(let status, let code, let message):
            return "server error \(status) \(code): \(message)"
        case .transport(let message):
            return "network error: \(message)"
        case .invalidResponse:
            return "invalid server response"
        case .decoding(let message):
            return "response decoding failed: \(message)"
        }
    }
}
