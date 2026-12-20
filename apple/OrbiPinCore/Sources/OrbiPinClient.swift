import Foundation

/// HTTP client for OrbiPin Protocol v1 device endpoints.
public final class OrbiPinClient: @unchecked Sendable {
    public let baseURL: URL
    public let token: String?
    public let timeout: TimeInterval
    private let session: URLSession

    public init(baseURL: URL, token: String? = nil, timeout: TimeInterval = 15, session: URLSession? = nil) {
        self.baseURL = baseURL
        self.token = token
        self.timeout = timeout
        if let session {
            self.session = session
        } else {
            let configuration = URLSessionConfiguration.ephemeral
            configuration.timeoutIntervalForRequest = timeout
            configuration.timeoutIntervalForResource = max(timeout * 2, 20)
            configuration.waitsForConnectivity = false
            configuration.httpShouldSetCookies = false
            self.session = URLSession(configuration: configuration)
        }
    }

    // MARK: - URL helpers (pure, testable)

    /// Normalizes user input such as `example.com/` or `http://192.168.1.5:8080` into a
    /// base URL. A missing scheme defaults to `https`.
    public static func normalizeBaseURL(_ raw: String) -> URL? {
        var string = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !string.isEmpty else { return nil }
        if !string.contains("://") {
            string = "https://" + string
        }
        while string.hasSuffix("/") {
            string.removeLast()
        }
        guard let components = URLComponents(string: string),
              let scheme = components.scheme?.lowercased(),
              scheme == "http" || scheme == "https",
              let host = components.host,
              !host.isEmpty, components.user == nil, components.password == nil,
              components.query == nil, components.fragment == nil,
              !components.path.lowercased().hasSuffix("/skill.md"),
              !components.path.split(separator: "/").contains(where: { $0.hasPrefix("op_") })
        else { return nil }
        return components.url
    }

    /// Joins a base URL (which may include a path prefix) with an API path.
    public static func endpoint(baseURL: URL, path: String, queryItems: [URLQueryItem] = []) -> URL? {
        guard var components = URLComponents(url: baseURL, resolvingAgainstBaseURL: false) else { return nil }
        var basePath = components.path
        while basePath.hasSuffix("/") {
            basePath.removeLast()
        }
        let suffix = path.hasPrefix("/") ? path : "/" + path
        components.path = basePath + suffix
        if !queryItems.isEmpty {
            components.queryItems = queryItems
        }
        return components.url
    }

    /// Builds the `GET /api/v1/ws?token=<token>` URL, mapping http(s) to ws(s).
    public static func webSocketURL(baseURL: URL, token: String) -> URL? {
        guard var components = URLComponents(url: baseURL, resolvingAgainstBaseURL: false) else { return nil }
        let scheme = components.scheme?.lowercased()
        components.scheme = (scheme == "http" || scheme == "ws") ? "ws" : "wss"
        var basePath = components.path
        while basePath.hasSuffix("/") {
            basePath.removeLast()
        }
        components.path = basePath + "/api/v1/ws"
        components.queryItems = [URLQueryItem(name: "token", value: token)]
        return components.url
    }

    public static func makeRequest(
        baseURL: URL,
        token: String? = nil,
        method: String,
        path: String,
        queryItems: [URLQueryItem] = [],
        body: Data? = nil,
        timeout: TimeInterval? = nil
    ) throws -> URLRequest {
        guard let url = endpoint(baseURL: baseURL, path: path, queryItems: queryItems) else {
            throw OrbiPinError.invalidURL
        }
        var request = URLRequest(url: url)
        request.httpMethod = method
        request.setValue("application/json", forHTTPHeaderField: "Accept")
        if let token, !token.isEmpty {
            request.setValue("Bearer \(token)", forHTTPHeaderField: "Authorization")
        }
        if let body {
            request.httpBody = body
            request.setValue("application/json; charset=utf-8", forHTTPHeaderField: "Content-Type")
        }
        if let timeout {
            request.timeoutInterval = timeout
        }
        return request
    }

    /// Builds the `POST /api/v1/actions` request used by intent and app interactions.
    public static func makeActionRequest(
        baseURL: URL,
        token: String,
        surfaceId: String,
        actionId: String,
        payload: String = "",
        requestId: String? = nil
    ) throws -> URLRequest {
        let action = ActionRequest(
            surfaceId: surfaceId,
            actionId: actionId,
            params: ActionPayload.decode(payload),
            requestId: requestId
        )
        return try makeActionRequest(baseURL: baseURL, token: token, action: action)
    }

    private static func makeActionRequest(baseURL: URL, token: String, action: ActionRequest) throws -> URLRequest {
        let body = try JSONEncoder().encode(action)
        return try makeRequest(baseURL: baseURL, token: token, method: "POST", path: "/api/v1/actions", body: body)
    }

    // MARK: - Device endpoints

    public func pair(_ request: PairRequest) async throws -> PairResponse {
        let body = try JSONEncoder().encode(request)
        let urlRequest = try Self.makeRequest(baseURL: baseURL, method: "POST", path: "/api/v1/pair", body: body)
        return try await send(urlRequest, as: PairResponse.self, expecting: [200])
    }

    public func unpairCurrentDevice() async throws {
        try await sendNoContent(authorizedRequest(method: "DELETE", path: "/api/v1/device/self"))
    }

    public func deviceState() async throws -> ActiveSurface {
        let request = try authorizedRequest(method: "GET", path: "/api/v1/device/state")
        return try await send(request, as: ActiveSurface.self, expecting: [200])
    }

    /// Native clients can authenticate the upgrade without putting the token in a URL.
    public func socketRequest() throws -> URLRequest {
        var request = try authorizedRequest(method: "GET", path: "/api/v1/ws")
        guard let url = request.url, var components = URLComponents(url: url, resolvingAgainstBaseURL: false) else {
            throw OrbiPinError.invalidURL
        }
        components.scheme = components.scheme == "http" ? "ws" : "wss"
        guard let socketURL = components.url else { throw OrbiPinError.invalidURL }
        request.url = socketURL
        return request
    }

    public func changeCard(_ id: String, change: CardChange) async throws {
        let request = try authorizedRequest(method: "PATCH", path: cardPath(id), body: JSONEncoder().encode(change))
        try await sendNoContent(request)
    }

    public func removeCard(_ id: String) async throws {
        try await sendNoContent(authorizedRequest(method: "DELETE", path: cardPath(id)))
    }

    private func cardPath(_ id: String) throws -> String {
        guard !id.isEmpty, !id.contains("/"), id != ".", id != ".." else { throw OrbiPinError.invalidURL }
        return "/api/v1/cards/" + id
    }

    public func registerPushToken(kind: PushTokenKind, token: String) async throws {
        let body = try JSONEncoder().encode(PushTokenRequest(kind: kind, token: token))
        let request = try authorizedRequest(method: "POST", path: "/api/v1/device/push-tokens", body: body)
        try await sendNoContent(request)
    }

    public func registerLiveActivity(surfaceId: String, activityId: String, pushToken: String) async throws {
        let body = try JSONEncoder().encode(
            LiveActivityRegistration(surfaceId: surfaceId, activityId: activityId, pushToken: pushToken)
        )
        let request = try authorizedRequest(method: "POST", path: "/api/v1/device/live-activities", body: body)
        try await sendNoContent(request)
    }

    public func deleteLiveActivity(activityId: String) async throws {
        let encoded = activityId.addingPercentEncoding(withAllowedCharacters: .urlPathAllowed) ?? activityId
        let request = try authorizedRequest(method: "DELETE", path: "/api/v1/device/live-activities/\(encoded)")
        try await sendNoContent(request)
    }

    public func submitAction(_ action: ActionRequest) async throws -> ActionResponse {
        guard let token, !token.isEmpty else { throw OrbiPinError.missingCredentials }
        var request = try Self.makeActionRequest(baseURL: baseURL, token: token, action: action)
        request.timeoutInterval = timeout
        return try await send(request, as: ActionResponse.self, expecting: [200, 202])
    }

    // MARK: - Transport

    private func authorizedRequest(method: String, path: String, body: Data? = nil) throws -> URLRequest {
        guard let token, !token.isEmpty else { throw OrbiPinError.missingCredentials }
        return try Self.makeRequest(baseURL: baseURL, token: token, method: method, path: path, body: body, timeout: timeout)
    }

    private func perform(_ request: URLRequest) async throws -> (Data, URLResponse) {
        do {
            return try await session.data(for: request, delegate: DeviceEndpointPolicy.shared)
        } catch let error as OrbiPinError {
            throw error
        } catch {
            throw OrbiPinError.transport(error.localizedDescription)
        }
    }

    func send<T: Decodable>(_ request: URLRequest, as type: T.Type, expecting: Set<Int>) async throws -> T {
        let (data, response) = try await perform(request)
        guard let http = response as? HTTPURLResponse else { throw OrbiPinError.invalidResponse }
        guard expecting.contains(http.statusCode) else {
            throw parseError(status: http.statusCode, data: data)
        }
        do {
            return try JSONDecoder().decode(T.self, from: data)
        } catch {
            throw OrbiPinError.decoding(String(describing: error))
        }
    }

    func sendNoContent(_ request: URLRequest) async throws {
        let (data, response) = try await perform(request)
        guard let http = response as? HTTPURLResponse else { throw OrbiPinError.invalidResponse }
        guard (200..<300).contains(http.statusCode) else {
            throw parseError(status: http.statusCode, data: data)
        }
    }

    private func parseError(status: Int, data: Data) -> OrbiPinError {
        if let envelope = try? JSONDecoder().decode(APIErrorEnvelope.self, from: data) {
            return .server(status: status, code: envelope.error.code, message: envelope.error.message)
        }
        return .server(status: status, code: "http_\(status)", message: "")
    }
}

/// The address confirmed at pairing time is the only destination for both
/// pairing codes and API credentials. Never replay a POST at a redirected URL.
private final class DeviceEndpointPolicy: NSObject, URLSessionTaskDelegate {
    static let shared = DeviceEndpointPolicy()

    func urlSession(
        _ session: URLSession, task: URLSessionTask,
        willPerformHTTPRedirection response: HTTPURLResponse, newRequest request: URLRequest,
        completionHandler: @escaping (URLRequest?) -> Void
    ) {
        completionHandler(nil)
    }
}
