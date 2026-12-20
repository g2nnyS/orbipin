/// ActivityKit delivers both an initial token and an asynchronous stream.
/// Claim a token before starting the request to coalesce both sources. Failed
/// requests release their claim so the next reconciliation can retry them.
public struct ActivityRegistrations {
    private var tokens: [String: String] = [:]

    public init() {}

    public mutating func claim(_ id: String, token: String) -> Bool {
        guard tokens[id] != token else { return false }
        tokens[id] = token
        return true
    }

    public mutating func release(_ id: String, failedToken: String? = nil) {
        if let failedToken, tokens[id] != failedToken { return }
        tokens[id] = nil
    }
}
