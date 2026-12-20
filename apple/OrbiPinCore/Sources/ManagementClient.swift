import Foundation

/// Only the main app creates this client, using a device-bound management
/// proof. Neither the client nor its proof is placed in shared preferences.
public struct ManagementClient: Sendable {
    private let http: OrbiPinClient
    public var baseURL: URL { http.baseURL }

    public init(baseURL: URL, token: String, session: URLSession? = nil) {
        http = OrbiPinClient(baseURL: baseURL, token: token, session: session)
    }

    private func request(_ method: String, _ path: String, body: Data? = nil,
                         query: [URLQueryItem] = []) throws -> URLRequest {
        try OrbiPinClient.makeRequest(baseURL: baseURL, token: http.token, method: method,
                                     path: "/api/v1/" + path, queryItems: query, body: body)
    }

    func resource(_ collection: String, _ id: String) throws -> String {
        guard !id.isEmpty, id != ".", id != "..", !id.contains("/") else { throw OrbiPinError.invalidURL }
        return collection + "/" + id
    }

    func get<Response: Decodable>(_ path: String, query: [URLQueryItem] = []) async throws -> Response {
        try await http.send(request("GET", path, query: query), as: Response.self, expecting: [200])
    }

    func post<Response: Decodable>(_ path: String, body: Data? = nil) async throws -> Response {
        try await http.send(request("POST", path, body: body), as: Response.self, expecting: [200, 201, 202])
    }

    func change<Body: Encodable>(_ method: String, _ path: String, _ body: Body) async throws {
        let data = try JSONEncoder().encode(body)
        try await http.sendNoContent(request(method, path, body: data))
    }

    func delete(_ path: String) async throws {
        try await http.sendNoContent(request("DELETE", path))
    }

    public func settings() async throws -> ServerSettings {
        try await get("settings")
    }
}

extension ManagementClient {
    public func agents() async throws -> [AgentAccess] {
        struct List: Decodable { let tokens: [AgentAccess] }
        let list: List = try await get("tokens")
        return list.tokens
    }

    public func createAgent(name: String) async throws -> String {
        struct Response: Decodable { let prompt: String }
        let response: Response = try await post("tokens", body: JSONEncoder().encode(["name": name]))
        return response.prompt
    }

    public func revokeAgent(id: String) async throws {
        try await delete(resource("tokens", id))
    }

    public func devices() async throws -> [Device] {
        struct List: Decodable { let devices: [Device] }
        let list: List = try await get("devices")
        return list.devices
    }

    public func renameDevice(id: String, name: String) async throws {
        try await change("PATCH", resource("devices", id), ["name": name])
    }

    public func setAdmin(id: String, enabled: Bool) async throws {
        try await change("PATCH", resource("devices", id), ["isAdmin": enabled])
    }

    public func revokeDevice(id: String) async throws {
        try await delete(resource("devices", id))
    }

    public func pairingCode() async throws -> DeviceInvitation {
        try await post("pairing-codes")
    }

    public func credentials() async throws -> [CredentialInfo] {
        struct List: Decodable { let secrets: [CredentialInfo] }
        let list: List = try await get("secrets")
        return list.secrets
    }

    public func saveCredential(name: String, value: String) async throws {
        try await change("PUT", resource("secrets", name), ["value": value])
    }

    public func deleteCredential(name: String) async throws {
        try await delete(resource("secrets", name))
    }
}
