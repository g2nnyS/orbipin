import Foundation

/// Submits interaction actions using credentials stored in the shared App Group
/// container. Used by widget and Live Activity intents, which do not own a session.
public enum OrbiPinActionRunner {
    @discardableResult
    public static func submit(
        surfaceId: String,
        actionId: String,
        payload: String = "",
        store: SharedStore = .shared,
        timeout: TimeInterval = 8,
        requestId: String = UUID().uuidString
    ) async throws -> ActionResponse {
        guard let baseURL = store.serverURL, let token = store.deviceToken else {
            throw OrbiPinError.missingCredentials
        }
        let client = OrbiPinClient(baseURL: baseURL, token: token, timeout: timeout)
        let action = ActionRequest(
            surfaceId: surfaceId,
            actionId: actionId,
            params: ActionPayload.decode(payload),
            requestId: requestId
        )
        return try await client.submitAction(action)
    }
}
