/// ActivityKit delivers both an initial token and an asynchronous stream.
/// Claim a token before starting the request to coalesce both sources. Failed
/// requests release their claim so the next reconciliation can retry them.
public struct ActivityRegistrations {
    private var tokens: [String: String] = [:]

    public init() {}

    /// Use the short wake window for one retry of a transient failure. A
    /// later observation can retry again after the failed claim is released.
    @MainActor
    public static func send(_ operation: () async throws -> Void) async throws {
        try Task.checkCancellation()
        do {
            try await operation()
        } catch let error as OrbiPinError {
            switch error {
            case .transport: break
            case .server(let status, _, _) where status >= 500: break
            default: throw error
            }
            try await Task.sleep(for: .milliseconds(500))
            try await operation()
        }
    }

    public mutating func claim(_ id: String, token: String) -> Bool {
        guard !token.isEmpty, tokens[id] != token else { return false }
        tokens[id] = token
        return true
    }

    public mutating func release(_ id: String, failedToken: String? = nil) {
        if let failedToken, tokens[id] != failedToken { return }
        tokens[id] = nil
    }
}

/// A just-observed system start may precede the first foreground snapshot.
/// Require a second fresh snapshot before removing an unconfirmed activity.
public struct ActivityReconciliation {
    private var confirmed: [String: Int] = [:]
    public private(set) var visible: [String: Surface] = [:]

    public init() {}

    public mutating func refresh(_ surfaces: [Surface]) {
        visible.removeAll(keepingCapacity: true)
        for surface in surfaces where surface.supportsLiveActivity {
            visible[surface.id] = surface
        }
    }

    public mutating func shouldEnd(activityID: String, surfaceID: String, version: Int) -> Bool {
        if let wanted = visible[surfaceID] {
            confirmed[activityID] = wanted.version
            return false
        }
        guard let last = confirmed.removeValue(forKey: activityID) else { return false }
        return version <= last
    }

    public mutating func forget(_ activityID: String) {
        confirmed.removeValue(forKey: activityID)
    }

    public func verifiedRemoval(
        surfaceID: String, missingVersion: Int, currentVersion: Int, snapshot: [Surface]
    ) -> Bool {
        guard missingVersion == currentVersion, visible[surfaceID] == nil else { return false }
        return !snapshot.contains { $0.id == surfaceID && ($0.supportsLiveActivity || $0.version < currentVersion) }
    }

    /// Evaluate again at the end of the grace period, including expiration.
    public func fallback(_ id: String, foreground: Bool, alreadyRunning: Bool) -> Surface? {
        guard foreground, !alreadyRunning, let surface = visible[id], surface.supportsLiveActivity else { return nil }
        return surface
    }
}
