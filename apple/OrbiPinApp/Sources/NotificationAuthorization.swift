import UserNotifications

/// The system owns this choice for the installation, across sign-outs and upgrades.
@MainActor
final class NotificationAuthorization {
    private var inFlight = false
    private let status: () async -> UNAuthorizationStatus
    private let request: (UNAuthorizationOptions) async throws -> Bool

    init(
        status: @escaping () async -> UNAuthorizationStatus = {
            await UNUserNotificationCenter.current().notificationSettings().authorizationStatus
        },
        request: @escaping (UNAuthorizationOptions) async throws -> Bool = {
            try await UNUserNotificationCenter.current().requestAuthorization(options: $0)
        }
    ) {
        self.status = status
        self.request = request
    }

    func requestIfNeeded(while eligible: () -> Bool) async {
        guard !inFlight, eligible() else { return }
        inFlight = true
        defer { inFlight = false }

        // The app may have left the foreground or signed out during the read.
        guard await status() == .notDetermined, !Task.isCancelled, eligible() else { return }
        // A transient system failure can be retried on the next foreground entry.
        _ = try? await request([.alert, .sound])
    }
}
