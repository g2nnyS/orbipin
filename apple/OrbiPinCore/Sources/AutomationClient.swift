import Foundation

extension ManagementClient {
    public func programs() async throws -> [AutomationProgram] {
        struct List: Decodable { let programs: [AutomationProgram] }
        let list: List = try await get("programs")
        return list.programs
    }

    public func program(id: String) async throws -> AutomationProgram {
        try await get(resource("programs", id))
    }

    public func setEnabled(id: String, enabled: Bool, expectedUpdatedAt: String) async throws {
        struct Update: Encodable {
            let enabled: Bool
            let expectedUpdatedAt: String
        }
        try await change("PATCH", resource("programs", id),
                         Update(enabled: enabled, expectedUpdatedAt: expectedUpdatedAt))
    }

    public func run(id: String) async throws -> String {
        struct Response: Decodable { let jobId: String }
        let response: Response = try await post(resource("programs", id) + "/run")
        return response.jobId
    }

    public func deleteProgram(id: String) async throws {
        try await delete(resource("programs", id))
    }

    /// Restore code and requested permissions only. The server preserves the
    /// current triggers, enabled state and user-selected presentation policy.
    public func rollback(id: String, to version: AutomationVersion, expectedUpdatedAt: String) async throws {
        struct Update: Encodable {
            let source: String
            let permissions: CardPermissions
            let expectedUpdatedAt: String
        }
        let body = Update(source: version.source, permissions: version.permissions, expectedUpdatedAt: expectedUpdatedAt)
        try await change("PUT", resource("programs", id), body)
    }

    public func grants(id: String) async throws -> CredentialGrants {
        try await get(resource("programs", id) + "/grants")
    }

    public func saveGrants(id: String, version: Int, secrets: [String]) async throws {
        struct Update: Encodable {
            let version: Int
            let secrets: [String]
        }
        try await change("PUT", resource("programs", id) + "/grants", Update(version: version, secrets: secrets))
    }

    public func events(programID: String? = nil, before: String? = nil,
                       type: String? = nil, limit: Int = 50) async throws -> [Event] {
        struct List: Decodable { let events: [Event] }
        var query = [URLQueryItem(name: "limit", value: String(limit))]
        if let programID { query.append(URLQueryItem(name: "programId", value: programID)) }
        if let before { query.append(URLQueryItem(name: "before", value: before)) }
        if let type { query.append(URLQueryItem(name: "type", value: type)) }
        let list: List = try await get("events", query: query)
        return list.events
    }

    public func removedCards() async throws -> [Surface] {
        struct List: Decodable { let surfaces: [Surface] }
        let list: List = try await get("cards/removed")
        return list.surfaces
    }

    public func restoreCard(id: String) async throws {
        try await change("PATCH", resource("cards", id), ["removed": false])
    }
}
