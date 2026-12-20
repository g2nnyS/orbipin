import XCTest
@testable import OrbiPinCore

/// One independent script per ephemeral session so parallel tests never
/// replace another test's request handler or contact an external server.
private struct Exchange {
    let method: String
    let path: String
    let query: [String: String]
    let body: String?
    let status: Int
    let response: String

    init(_ method: String, _ path: String, query: [String: String] = [:],
         body: String? = nil, status: Int = 200, response: String = "") {
        self.method = method
        self.path = path
        self.query = query
        self.body = body
        self.status = status
        self.response = response
    }

    func check(_ request: URLRequest) throws {
        let url = try XCTUnwrap(request.url)
        let components = try XCTUnwrap(URLComponents(url: url, resolvingAgainstBaseURL: false))
        XCTAssertEqual(request.httpMethod, method)
        XCTAssertEqual(components.scheme, "https")
        XCTAssertEqual(components.path, "/team/orbipin/api/v1/" + path)
        XCTAssertNil(components.fragment)
        XCTAssertNil(components.user)
        XCTAssertNil(components.password)
        XCTAssertEqual(components.queryItems?.count ?? 0, query.count)
        for (key, value) in query {
            XCTAssertEqual(components.queryItems?.first { $0.name == key }?.value, value)
        }
        let authorization = path.hasPrefix("auth/") ? nil : "Bearer management-proof"
        XCTAssertEqual(request.value(forHTTPHeaderField: "Authorization"), authorization)
        XCTAssertEqual(request.value(forHTTPHeaderField: "Accept"), "application/json")

        let bytes = try Self.readBody(request)
        guard let body else {
            XCTAssertTrue(bytes.isEmpty, "Unexpected body on \(method) \(path)")
            return
        }
        XCTAssertTrue(request.value(forHTTPHeaderField: "Content-Type")?.hasPrefix("application/json") == true)
        let decoder = JSONDecoder()
        XCTAssertEqual(try decoder.decode(JSONValue.self, from: bytes),
                       try decoder.decode(JSONValue.self, from: Data(body.utf8)))
    }

    // URLSession can replace httpBody with an InputStream before URLProtocol sees it.
    private static func readBody(_ request: URLRequest) throws -> Data {
        if let body = request.httpBody { return body }
        guard let stream = request.httpBodyStream else { return Data() }
        stream.open()
        defer { stream.close() }
        var data = Data()
        var buffer = [UInt8](repeating: 0, count: 1024)
        while true {
            let count = stream.read(&buffer, maxLength: buffer.count)
            guard count >= 0 else { throw stream.streamError ?? OrbiPinError.invalidResponse }
            if count == 0 { return data }
            data.append(contentsOf: buffer.prefix(count))
        }
    }
}

private final class ManagementStub: URLProtocol, @unchecked Sendable {
    private static let lock = NSLock()
    private static var scripts: [String: [Exchange]] = [:]

    static func install(_ exchanges: [Exchange], host: String) {
        lock.withLock { scripts[host] = exchanges }
    }

    static func finish(host: String) {
        let pending = lock.withLock { scripts.removeValue(forKey: host) ?? [] }
        XCTAssertEqual(pending.map { "\($0.method) \($0.path)" }, [], "Some expected requests were never sent")
    }

    override class func canInit(with request: URLRequest) -> Bool { true }
    override class func canonicalRequest(for request: URLRequest) -> URLRequest { request }
    override func stopLoading() {}

    override func startLoading() {
        do {
            let url = try XCTUnwrap(request.url)
            let host = try XCTUnwrap(url.host)
            let next = Self.lock.withLock { () -> Exchange? in
                guard Self.scripts[host]?.isEmpty == false else { return nil }
                return Self.scripts[host]?.removeFirst()
            }
            let exchange = try XCTUnwrap(next, "Unexpected request")
            try exchange.check(request)
            let response = try XCTUnwrap(HTTPURLResponse(url: url, statusCode: exchange.status,
                                                         httpVersion: "HTTP/1.1",
                                                         headerFields: ["Content-Type": "application/json"]))
            client?.urlProtocol(self, didReceive: response, cacheStoragePolicy: .notAllowed)
            if !exchange.response.isEmpty {
                client?.urlProtocol(self, didLoad: Data(exchange.response.utf8))
            }
            client?.urlProtocolDidFinishLoading(self)
        } catch {
            client?.urlProtocol(self, didFailWithError: error)
        }
    }
}

final class ManagementClientTests: XCTestCase {
    private func transport(_ exchanges: [Exchange]) throws -> (URL, URLSession) {
        let host = UUID().uuidString.lowercased() + ".example.test"
        let url = try XCTUnwrap(URL(string: "https://\(host)/team/orbipin/"))
        let configuration = URLSessionConfiguration.ephemeral
        configuration.protocolClasses = [ManagementStub.self]
        let session = URLSession(configuration: configuration)
        ManagementStub.install(exchanges, host: host)
        addTeardownBlock {
            session.invalidateAndCancel()
            ManagementStub.finish(host: host)
        }
        return (url, session)
    }

    func testLiveActivityRegistrationOriginAndTokenRotation() async throws {
        let (url, session) = try transport([
            Exchange("POST", "device/live-activities",
                     body: #"{"surfaceId":"s","activityId":"a","pushToken":"first","origin":"observed"}"#, status: 204),
            Exchange("POST", "device/live-activities",
                     body: #"{"surfaceId":"s","activityId":"b","pushToken":"second","origin":"local"}"#, status: 204),
            Exchange("POST", "device/live-activities",
                     body: #"{"surfaceId":"s","activityId":"a","pushToken":"third"}"#, status: 204),
        ])
        let client = OrbiPinClient(baseURL: url, token: "management-proof", session: session)
        try await client.registerLiveActivity(surfaceId: "s", activityId: "a", pushToken: "first", origin: .observed)
        try await client.registerLiveActivity(surfaceId: "s", activityId: "b", pushToken: "second", origin: .local)
        try await client.registerLiveActivity(surfaceId: "s", activityId: "a", pushToken: "third")
    }

    private func client(_ exchanges: [Exchange]) throws -> ManagementClient {
        let (url, session) = try transport(exchanges)
        return ManagementClient(baseURL: url, token: "management-proof", session: session)
    }

    func testStarterInstallSendsOnlyTheChosenLanguageAndAcceptsExistingCards() async throws {
        let api = try client([
            Exchange("POST", "examples/focus", body: #"{"language":"zh"}"#, status: 202,
                     response: #"{"programId":"p1","jobId":"j1"}"#),
            Exchange("POST", "examples/counter", body: #"{"language":"en"}"#,
                     response: #"{"programId":"p2"}"#)
        ])
        let queued = try await api.installStarter(.focus, language: .zh)
        XCTAssertEqual(queued.programId, "p1")
        XCTAssertEqual(queued.jobId, "j1")
        let existing = try await api.installStarter(.counter, language: .en)
        XCTAssertEqual(existing.programId, "p2")
        XCTAssertNil(existing.jobId)
    }

    func testSignInUsesAnAnonymousChallengeAndNeverSendsADeviceCredential() async throws {
        let (url, session) = try transport([
            Exchange("POST", "auth/apple/challenge", response: #"{"nonce":"from-service"}"#),
            Exchange("POST", "auth/apple", body: #"""
            {"identityToken":"jwt","authorizationCode":"code","nonce":"from-service",
             "device":{"name":"iPhone","platform":"ios","model":"iPhone","osVersion":"26",
                       "capabilities":{"widgets":true,"menuBar":false}}}
            """#, response: #"""
            {"device":{"name":"iPhone","platform":"ios","id":"local","isAdmin":true},
             "token":"device","managementToken":"private"}
            """#)
        ])
        let http = OrbiPinClient(baseURL: url, token: "must-not-be-sent", session: session)
        let nonce = try await http.appleChallenge()
        let proof = try AppleProof(identityToken: Data("jwt".utf8), authorizationCode: Data("code".utf8), nonce: nonce)
        let device = DeviceRegistration(name: "iPhone", platform: "ios", model: "iPhone", osVersion: "26",
                                        capabilities: DeviceCapabilities(widgets: true, menuBar: false))
        let result = try await http.signIn(with: proof, device: device)
        XCTAssertEqual(result.device.id, "local")
        XCTAssertEqual(result.token, "device")
        XCTAssertEqual(result.managementToken, "private")
    }

    func testDeletionRequiresBothManagementTokenAndFreshAppleAuthorization() async throws {
        let api = try client([
            Exchange("DELETE", "account", body: #"{"identityToken":"jwt","authorizationCode":"code","nonce":"fresh"}"#,
                     status: 204)
        ])
        let jwt = Data("jwt".utf8), code = Data("code".utf8)
        XCTAssertThrowsError(try AppleProof(identityToken: jwt, authorizationCode: code, nonce: ""))
        XCTAssertThrowsError(try AppleProof(identityToken: jwt, authorizationCode: nil, nonce: "fresh"))
        XCTAssertThrowsError(try AppleProof(identityToken: nil, authorizationCode: code, nonce: "fresh"))
        try await api.deleteAccount(confirmedBy: AppleProof(identityToken: jwt, authorizationCode: code, nonce: "fresh"))
    }

    func testAgentPromptIsReturnedOnlyByCreationAndRevocationTargetsItsID() async throws {
        let api = try client([
            Exchange("POST", "tokens", body: #"{"name":"Planner"}"#, status: 201,
                     response: #"{"id":"agt-a","prompt":"Install\nhttps://example.test/s/demo/SKILL.md","token":"ignored"}"#),
            Exchange("GET", "tokens", response: #"""
            {"tokens":[{"id":"agt-a","name":"Planner","kind":"agent","createdAt":"2026-01-01T14:00:00Z",
                        "lastUsedAt":"2026-01-02T14:00:00Z","revokedAt":null}]}
            """#),
            Exchange("DELETE", "tokens/agt-a", status: 204),
        ])
        let prompt = try await api.createAgent(name: "Planner")
        XCTAssertEqual(prompt, "Install\nhttps://example.test/s/demo/SKILL.md")
        let agents = try await api.agents()
        let agent = try XCTUnwrap(agents.first)
        XCTAssertEqual(agent.lastUsedAt, "2026-01-02T14:00:00Z")
        XCTAssertNil(agent.revokedAt)
        try await api.revokeAgent(id: agent.id)
    }

    func testAgentCreationDoesNotFallBackToCopyingARawToken() async throws {
        let api = try client([
            Exchange("POST", "tokens", body: #"{"name":"Planner"}"#, status: 201,
                     response: #"{"id":"agt-a","token":"legacy-token"}"#),
        ])
        do {
            _ = try await api.createAgent(name: "Planner")
            XCTFail("An incomplete response must not produce a prompt")
        } catch OrbiPinError.decoding {
            // A legacy server did not supply a private Skill prompt.
        }
    }

    func testRevokedManagementAccessIsNotTreatedAsAnEmptyCredentialList() async throws {
        let api = try client([
            Exchange("GET", "secrets", status: 403,
                     response: #"{"error":{"code":"forbidden","message":"Administrator required"}}"#),
        ])
        do {
            _ = try await api.credentials()
            XCTFail("Expected access denial")
        } catch {
            XCTAssertEqual(error as? OrbiPinError,
                           .server(status: 403, code: "forbidden", message: "Administrator required"))
        }
    }

    func testCredentialsKeepValuesInWriteBodiesAndVersionGrantsUseOnlyNames() async throws {
        let api = try client([
            Exchange("PUT", "secrets/SERVICE_KEY", body: #"{"value":"a?b&=+ 密钥"}"#, status: 204),
            Exchange("GET", "secrets", response: #"{"secrets":[{"name":"SERVICE_KEY","updatedAt":"now"}]}"#),
            Exchange("GET", "programs/p1/grants", response: #"{"version":4,"secrets":[]}"#),
            Exchange("PUT", "programs/p1/grants", body: #"{"version":4,"secrets":["SERVICE_KEY"]}"#),
            Exchange("PUT", "programs/p1/grants", body: #"{"version":4,"secrets":[]}"#),
            Exchange("DELETE", "secrets/SERVICE_KEY", status: 204),
        ])
        try await api.saveCredential(name: "SERVICE_KEY", value: "a?b&=+ 密钥")
        let credentials = try await api.credentials()
        XCTAssertEqual(credentials.map(\.id), ["SERVICE_KEY"])
        let grants = try await api.grants(id: "p1")
        XCTAssertTrue(grants.secrets.isEmpty)
        try await api.saveGrants(id: "p1", version: grants.version, secrets: credentials.map(\.name))
        try await api.saveGrants(id: "p1", version: grants.version, secrets: [])
        try await api.deleteCredential(name: "SERVICE_KEY")
    }

    func testRollbackWritesOnlyHistoricalCodePermissionsAndCurrentRevision() async throws {
        let summary = #"""
        "id":"p1","name":"Morning","createdAt":"then","updatedAt":"current","latestVersion":2,"enabled":true,
        "permissions":{"state":true,"surfaces":true,"http":[],"secrets":[]},
        "triggers":[{"id":"t1","enabled":true,"kind":"interval","config":{"everySeconds":300}}]
        """#
        let permissions = #"{"state":false,"surfaces":true,"notifications":true,"http":["data.example.test"],"secrets":["KEY"]}"#
        let api = try client([
            Exchange("GET", "programs", response: #"{"programs":[{\#(summary)}]}"#),
            Exchange("GET", "programs/p1", response: #"""
            {\#(summary),"source":"v2","versions":[
                {"version":1,"source":"v1","createdAt":"older","permissions":\#(permissions)}
            ]}
            """#),
            Exchange("PUT", "programs/p1",
                     body: #"{"source":"v1","permissions":\#(permissions),"expectedUpdatedAt":"current"}"#),
            Exchange("PATCH", "programs/p1", body: #"{"enabled":false,"expectedUpdatedAt":"after-rollback"}"#),
            Exchange("DELETE", "programs/p1", status: 204),
        ])
        let programs = try await api.programs()
        let listed = try XCTUnwrap(programs.first)
        XCTAssertNil(listed.source)
        XCTAssertNil(listed.versions)
        XCTAssertNil(listed.permissions.notifications)
        XCTAssertEqual(listed.triggers.first?.config["everySeconds"], .number(300))
        let current = try await api.program(id: listed.id)
        XCTAssertEqual(current.source, "v2")
        let old = try XCTUnwrap(current.versions?.first)
        XCTAssertEqual(old.permissions.notifications, true)
        try await api.rollback(id: current.id, to: old, expectedUpdatedAt: current.updatedAt)
        try await api.setEnabled(id: current.id, enabled: false, expectedUpdatedAt: "after-rollback")
        try await api.deleteProgram(id: current.id)
    }

    func testNotificationPermissionRequiresOptInAndPreservesExplicitFalse() throws {
        let decoder = JSONDecoder()
        let legacy = try decoder.decode(CardPermissions.self, from: Data("{}".utf8))
        XCTAssertNil(legacy.notifications)
        XCTAssertTrue(legacy.isEmpty)
        for value in [false, true] {
            let raw = Data(#"{"notifications":\#(value)}"#.utf8)
            let permissions = try decoder.decode(CardPermissions.self, from: raw)
            XCTAssertEqual(permissions.notifications, value)
            XCTAssertEqual(permissions.isEmpty, !value)
            XCTAssertEqual(try JSONEncoder().encode(permissions), raw)
        }
    }

    func testVersionConflictsAreSurfacedWithoutRetryingOrOverwritingChanges() async throws {
        let conflict = #"{"error":{"code":"version_changed","message":"Review the new version"}}"#
        let expected = OrbiPinError.server(status: 409, code: "version_changed", message: "Review the new version")
        let api = try client([
            Exchange("PATCH", "programs/p1", body: #"{"enabled":true,"expectedUpdatedAt":"old"}"#,
                     status: 409, response: conflict),
            Exchange("PUT", "programs/p1/grants", body: #"{"secrets":["KEY"],"version":2}"#,
                     status: 409, response: conflict),
        ])
        do {
            try await api.setEnabled(id: "p1", enabled: true, expectedUpdatedAt: "old")
            XCTFail("A stale edit must fail")
        } catch { XCTAssertEqual(error as? OrbiPinError, expected) }
        do {
            try await api.saveGrants(id: "p1", version: 2, secrets: ["KEY"])
            XCTFail("A stale credential approval must fail")
        } catch { XCTAssertEqual(error as? OrbiPinError, expected) }
    }

    func testRunReturnsJobIDAndHistoryPreservesFiltersAndCursor() async throws {
        let api = try client([
            Exchange("POST", "programs/p1/run", status: 202, response: #"{"jobId":"job1"}"#),
            Exchange("GET", "events", query: ["limit": "50"], response: #"{"events":[]}"#),
            Exchange("GET", "events",
                     query: ["programId": "p1", "before": "cursor&next=2", "type": "program.run", "limit": "10"],
                     response: #"{"events":[{"id":"evt","type":"program.run","data":{"jobId":"job1"}}]}"#),
        ])
        let job = try await api.run(id: "p1")
        XCTAssertEqual(job, "job1")
        let all = try await api.events()
        XCTAssertTrue(all.isEmpty)
        let page = try await api.events(programID: "p1", before: "cursor&next=2", type: "program.run", limit: 10)
        XCTAssertEqual(page.first?.data, .object(["jobId": .string(job)]))
    }

    func testRestoreUsesSharedCardIDAndDoesNotChangeOtherPreferences() async throws {
        let api = try client([
            Exchange("GET", "cards/removed", response: #"""
            {"surfaces":[{"id":"s1","cardId":"c1","title":"Build","presentations":["widget"],
              "view":{"version":2,"root":{"type":"text","text":"Ready"}},"status":"ended",
              "removed":true,"paused":true,"version":3,"createdAt":"then","updatedAt":"now"}]}
            """#),
            Exchange("PATCH", "cards/c1", body: #"{"removed":false}"#, response: #"{"ok":true}"#),
        ])
        let surfaces = try await api.removedCards()
        let surface = try XCTUnwrap(surfaces.first)
        XCTAssertEqual(surface.status, .ended)
        XCTAssertEqual(surface.removed, true)
        XCTAssertEqual(surface.paused, true)
        try await api.restoreCard(id: surface.cardIdentity)
    }

    func testDeviceManagement() async throws {
        let api = try client([
            Exchange("GET", "devices", response: #"""
            {"devices":[{"id":"d1","name":"Phone","platform":"ios","isAdmin":false,"canManage":true}]}
            """#),
            Exchange("PATCH", "devices/d1", body: #"{"name":"Work phone"}"#),
            Exchange("DELETE", "devices/d1", status: 204),
        ])
        let devices = try await api.devices()
        let device = try XCTUnwrap(devices.first)
        XCTAssertEqual(device.isAdmin, false)
        XCTAssertEqual(device.canManage, true)
        try await api.renameDevice(id: device.id, name: "Work phone")
        try await api.revokeDevice(id: device.id)
    }

    func testInvalidResourceIDsAreRejectedBeforeSendingARequest() async throws {
        let api = try client([])
        for id in ["", ".", "..", "two/segments"] {
            do {
                _ = try await api.program(id: id)
                XCTFail("Expected a single resource ID")
            } catch { XCTAssertEqual(error as? OrbiPinError, .invalidURL) }
        }
    }
}
