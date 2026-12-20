import Foundation

/// These one-time values are never stored, added to a URL or sent to the widget.
public struct AppleProof: Encodable, Sendable {
    let identityToken: String
    let authorizationCode: String
    let nonce: String

    public init(identityToken: Data?, authorizationCode: Data?, nonce: String) throws {
        guard let identityToken, let authorizationCode,
              let jwt = String(data: identityToken, encoding: .utf8), !jwt.isEmpty,
              let code = String(data: authorizationCode, encoding: .utf8), !code.isEmpty,
              !nonce.isEmpty else { throw OrbiPinError.invalidResponse }
        self.identityToken = jwt
        self.authorizationCode = code
        self.nonce = nonce
    }
}

/// Only the server assigns a device ID and grants permissions.
public struct DeviceRegistration: Encodable, Sendable {
    let name, platform, model, osVersion: String
    let capabilities: DeviceCapabilities

    public init(name: String, platform: String, model: String, osVersion: String, capabilities: DeviceCapabilities) {
        self.name = name
        self.platform = platform
        self.model = model
        self.osVersion = osVersion
        self.capabilities = capabilities
    }
}

struct AccountSession: Decodable, Sendable {
    let device: Device
    let token: String
    let managementToken: String
}

extension OrbiPinClient {
    public static let serviceURL = URL(string: "https://orbipin.oines.dev")!

    public func appleChallenge() async throws -> String {
        struct Challenge: Decodable { let nonce: String }
        let request = try Self.makeRequest(baseURL: baseURL, method: "POST", path: "/api/v1/auth/apple/challenge")
        let challenge = try await send(request, as: Challenge.self, expecting: [200])
        guard !challenge.nonce.isEmpty else { throw OrbiPinError.invalidResponse }
        return challenge.nonce
    }

    func signIn(with proof: AppleProof, device: DeviceRegistration) async throws -> AccountSession {
        struct Request: Encodable {
            let identityToken, authorizationCode, nonce: String
            let device: DeviceRegistration
        }
        let request = Request(identityToken: proof.identityToken, authorizationCode: proof.authorizationCode,
                              nonce: proof.nonce, device: device)
        let urlRequest = try Self.makeRequest(baseURL: baseURL, method: "POST", path: "/api/v1/auth/apple",
                                              body: JSONEncoder().encode(request))
        return try await send(urlRequest, as: AccountSession.self, expecting: [200])
    }
}

extension ManagementClient {
    func deleteAccount(confirmedBy proof: AppleProof) async throws {
        try await change("DELETE", "account", proof)
    }
}
