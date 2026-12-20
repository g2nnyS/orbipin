import Foundation

/// Metadata is descriptive only. The device never receives credentials or code.
public struct CardPermissions: Codable, Equatable, Hashable, Sendable {
    public let http: [String]?
    public let state: Bool?
    public let surfaces: Bool?
    public let notifications: Bool?
    public let secrets: [String]?

    public var isEmpty: Bool {
        state != true && surfaces != true && notifications != true &&
            http?.isEmpty != false && secrets?.isEmpty != false
    }
}

public enum CardLocation: String, CaseIterable, Sendable {
    case widget
    case liveActivity = "live_activity"
    case menuBar = "menu_bar"
}

/// Omitted fields leave the other settings intact. An empty list means in-app only.
public struct CardChange: Encodable, Sendable {
    public let paused: Bool?
    public let locations: [String]?

    public init(paused: Bool? = nil, locations: [String]? = nil) {
        self.paused = paused
        self.locations = locations
    }
}

public extension Surface {
    var cardIdentity: String { cardId ?? id }
    var isPaused: Bool { paused == true || programDisabled == true }

    func isVisible(in location: CardLocation) -> Bool {
        isActive && !isPaused && (locations?.contains(location.rawValue) ?? true)
    }
}

/// One user-facing card can have several variants with distinct action targets.
/// Prefer a persistent widget over the temporary Live Activity, without conflating
/// independent cards produced by the same program.
public struct Card: Identifiable, Equatable, Sendable {
    public let primary: Surface
    public let members: [Surface]

    public var id: String { primary.cardIdentity }
    public var title: String { primary.cardTitle ?? primary.title }
    public var paused: Bool { primary.isPaused }
    public var isLive: Bool { members.contains(where: \.supportsLiveActivity) }
    public var canManage: Bool { primary.cardId != nil }
    public var locations: [String] { primary.locations ?? CardLocation.allCases.map(\.rawValue) }
    public var widget: Surface? { members.first { $0.supportsWidget } }
    public var menuItem: Surface? {
        guard primary.isVisible(in: .menuBar) else { return nil }
        return members.first { $0.view.variants?.menuBar != nil } ?? primary
    }

    public var appVariant: ViewVariant { primary.presentations.contains(.widget) ? .widgetMedium : .lockScreen }

    /// Avoid repeating the heading above a document that already leads with
    /// that exact title. The original document remains intact for system views.
    public var appNode: ViewNode {
        var node = primary.view.node(for: appVariant) ?? primary.view.root
        if case .vstack(var stack) = node.kind, stack.children.count > 1,
           case .text(let first) = stack.children.first?.kind, first.text == title {
            stack.children.removeFirst()
            node.kind = .vstack(stack)
        }
        return node
    }

    public func changing(_ location: CardLocation, to enabled: Bool) -> CardChange {
        var edited = locations.filter { $0 != location.rawValue }
        if enabled { edited.append(location.rawValue) }
        return CardChange(locations: edited)
    }

    public static func group(_ surfaces: [Surface]) -> [Card] {
        let grouped = Dictionary(grouping: surfaces.filter(\.isActive), by: \.cardIdentity)
        return grouped.values.compactMap { entries -> Card? in
            let members = entries.sorted { left, right in
                let leftWidget = left.presentations.contains(.widget)
                let rightWidget = right.presentations.contains(.widget)
                if leftWidget != rightWidget { return leftWidget }
                if left.createdAt != right.createdAt { return left.createdAt < right.createdAt }
                return left.id < right.id
            }
            guard let primary = members.first else { return nil }
            return Card(primary: primary, members: members)
        }.sorted {
            // Prioritize live cards without moving them for each content update.
            if $0.isLive != $1.isLive { return $0.isLive }
            if $0.primary.createdAt != $1.primary.createdAt { return $0.primary.createdAt < $1.primary.createdAt }
            return $0.id < $1.id
        }
    }

    public func matches(_ selection: String) -> Bool {
        id == selection || members.contains { $0.id == selection }
    }

    /// Resolve both the current card ID and old surface-ID widget selections.
    public static func resolveWidget(_ selection: String?, in surfaces: [Surface]) -> Surface? {
        let cards = group(surfaces)
        guard let selection else { return cards.lazy.compactMap(\.widget).first }
        return cards.first { $0.matches(selection) }?.widget
    }
}
