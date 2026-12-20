import Foundation

/// Private values exist only in the initial pairing response or the one-time
/// Agent prompt. The management lists contain metadata and never carry secrets.
public struct AgentAccess: Identifiable, Decodable, Equatable, Sendable {
    public let id, name, createdAt: String
    public let lastUsedAt, revokedAt: String?
}

public struct DeviceInvitation: Decodable, Sendable {
    public let code, expiresAt: String
}

public struct CredentialInfo: Identifiable, Decodable, Equatable, Sendable {
    public var id: String { name }
    public let name, updatedAt: String
}

public struct ServerSettings: Decodable, Sendable {
    public struct Push: Decodable, Sendable {
        public let configured: Bool
        public let environment: String
        public let topic: String?
    }
    public let version, publicUrl: String
    public let apns: Push
}

public struct AutomationProgram: Identifiable, Decodable, Hashable, Sendable {
    public let id, name, createdAt, updatedAt: String
    public let enabled: Bool
    public let latestVersion: Int
    public let permissions: CardPermissions
    public let triggers: [AutomationTrigger]
    // Only the detail endpoint returns code and version history.
    public let source: String?
    public let versions: [AutomationVersion]?
}

public struct AutomationTrigger: Identifiable, Decodable, Hashable, Sendable {
    public let id, kind: String
    public let enabled: Bool
    public let config: [String: JSONValue]
    public let nextRunAt, webhookUrl: String?
}

public struct AutomationVersion: Identifiable, Decodable, Hashable, Sendable {
    public var id: Int { version }
    public let version: Int
    public let source, createdAt: String
    public let permissions: CardPermissions
}

public struct CredentialGrants: Decodable, Equatable, Sendable {
    public let version: Int
    public let secrets: [String]
}
