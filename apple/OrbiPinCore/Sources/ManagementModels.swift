import Foundation

/// Private values exist only in the sign-in response or the one-time
/// Agent prompt. The management lists contain metadata and never carry secrets.
public struct AgentAccess: Identifiable, Decodable, Equatable, Sendable {
    public let id, name, createdAt: String
    public let lastUsedAt, revokedAt: String?
}

public struct CredentialInfo: Identifiable, Decodable, Equatable, Sendable {
    public var id: String { name }
    public let name, updatedAt: String
}

public struct AutomationProgram: Identifiable, Decodable, Hashable, Sendable {
    public let id, name, createdAt, updatedAt: String
    public let enabled: Bool
    public let latestVersion: Int
    public let permissions: CardPermissions
    public let triggers: [AutomationTrigger]
    // Optional, author-supplied presentation. Scheduling and permissions are
    // always taken from the actual program, never inferred from these notes.
    public let displayName: String?
    public let symbol: String?
    public let behaviors: [String]?
    public let actions: [String: String]?

    public func cards(in cards: [Card]) -> [Card] {
        cards.filter { $0.primary.programId == id && $0.primary.isActive }
    }

    public var nextRun: Date? {
        guard enabled else { return nil }
        return triggers.lazy.filter {
            $0.enabled && ($0.kind == "cron" || $0.kind == "interval")
        }.compactMap { $0.nextRunAt.flatMap(ServerDate.parse) }.min()
    }

    /// Match one description to one action, even when several widget sizes
    /// repeat it. An action reused for multiple controls has no single label.
    public func actionNotes(in cards: [Card]) -> [ProgramActionNote] {
        guard let actions, !actions.isEmpty else { return [] }
        var labels: [String: Set<String>] = [:]
        var order: [String] = []
        func visit(_ node: ViewNode) {
            let id: String
            let label: String
            switch node.kind {
            case .button(let button): (id, label) = (button.actionId, button.label)
            case .toggle(let toggle): (id, label) = (toggle.actionId, toggle.label)
            default:
                node.kind.children.forEach(visit)
                return
            }
            guard actions[id] != nil else { return }
            if labels[id] == nil { order.append(id) }
            labels[id, default: []].insert(label)
        }
        for card in self.cards(in: cards) {
            for member in card.members where member.programId == id && member.isActive {
                visit(member.view.root)
                if let variants = member.view.variants {
                    for variant in ViewVariant.allCases {
                        if let node = variants[variant] { visit(node) }
                    }
                }
            }
        }
        order += actions.keys.filter { labels[$0] == nil }.sorted()
        return order.compactMap { key in
            guard let note = actions[key], !note.isEmpty else { return nil }
            let label = labels[key]?.count == 1 ? labels[key]?.first : nil
            return ProgramActionNote(id: key, label: label, text: note)
        }
    }
}

public struct ProgramActionNote: Identifiable, Sendable {
    public let id: String
    public let label: String?
    public let text: String
}

public extension Notification.Name {
    static let orbiProgramsChanged = Notification.Name("OrbiPin.programsChanged")
}

public struct AutomationTrigger: Identifiable, Decodable, Hashable, Sendable {
    public let id, kind: String
    public let enabled: Bool
    public let config: [String: JSONValue]
    public let nextRunAt, webhookUrl: String?
}

public struct CredentialGrants: Decodable, Equatable, Sendable {
    public let version: Int
    public let secrets: [String]
}
