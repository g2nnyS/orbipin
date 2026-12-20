import ActivityKit
import Foundation
import OrbiPinCore

/// Keeps local Live Activities in sync with active surfaces while the app is online,
/// reports push tokens to the server and observes activities started by push-to-start.
@MainActor
final class LiveActivityManager {
    private let store: SharedStore
    private var pushToStartTask: Task<Void, Never>?
    private var newActivitiesTask: Task<Void, Never>?
    private var tokenTasks: [String: Task<Void, Never>] = [:]
    private var stateTasks: [String: Task<Void, Never>] = [:]
    private var endedReported: Set<String> = []
    private var registrations = ActivityRegistrations()
    private var started = false

    init(store: SharedStore = .shared) {
        self.store = store
    }

    // MARK: - Observers

    func start() {
        guard !started else { return }
        started = true
        observePushToStartTokens()
        observeNewActivities()
        for activity in Activity<OrbiPinActivityAttributes>.activities {
            observe(activity: activity)
        }
    }

    private func observePushToStartTokens() {
        guard #available(iOS 17.2, *) else { return }
        pushToStartTask = Task { [weak self] in
            for await tokenData in Activity<OrbiPinActivityAttributes>.pushToStartTokenUpdates {
                guard !Task.isCancelled else { break }
                let hex = tokenData.hexString
                await self?.registerPushToken(kind: .liveActivityStart, token: hex)
            }
        }
    }

    private func observeNewActivities() {
        newActivitiesTask = Task { [weak self] in
            for await activity in Activity<OrbiPinActivityAttributes>.activityUpdates {
                guard !Task.isCancelled else { break }
                self?.observe(activity: activity)
            }
        }
    }

    private func observe(activity: Activity<OrbiPinActivityAttributes>) {
        let id = activity.id
        let surfaceId = activity.attributes.surfaceId

        if let token = activity.pushToken {
            registerLiveActivity(surfaceId: surfaceId, activityId: id, pushToken: token.hexString)
        }
        if tokenTasks[id] == nil {
            tokenTasks[id] = Task { [weak self] in
                for await tokenData in activity.pushTokenUpdates {
                    guard !Task.isCancelled else { break }
                    let hex = tokenData.hexString
                    self?.registerLiveActivity(surfaceId: surfaceId, activityId: id, pushToken: hex)
                }
            }
        }

        if stateTasks[id] == nil {
            stateTasks[id] = Task { [weak self] in
                for await state in activity.activityStateUpdates {
                    guard !Task.isCancelled else { break }
                    if state == .ended || state == .dismissed {
                        await self?.finish(activityId: id)
                        break
                    }
                }
            }
        }
    }

    /// Registers tokens that already exist when connectivity becomes available.
    func registerCurrentTokensIfNeeded() async {
        if #available(iOS 17.2, *) {
            if let token = Activity<OrbiPinActivityAttributes>.pushToStartToken {
                await registerPushToken(kind: .liveActivityStart, token: token.hexString)
            }
        }
        for activity in Activity<OrbiPinActivityAttributes>.activities {
            observe(activity: activity)
        }
    }

    // MARK: - Reconcile

    func reconcile(activeSurfaces: [Surface]) {
        guard ActivityAuthorizationInfo().areActivitiesEnabled else { return }
        start()

        let active = activeSurfaces.filter { $0.isActive && $0.supportsLiveActivity }
        let activeIds = Set(active.map(\.id))
        let existing = Activity<OrbiPinActivityAttributes>.activities

        for activity in existing where !activeIds.contains(activity.attributes.surfaceId) {
            end(activity)
        }

        for surface in active {
            let matches = existing.filter { $0.attributes.surfaceId == surface.id }
            let state = makeState(from: surface)
            if let current = matches.first {
                for duplicate in matches.dropFirst() {
                    end(duplicate)
                }
                observe(activity: current)
                if current.content.state.version <= state.version, current.content.state != state {
                    Task {
                        await current.update(ActivityContent(state: state, staleDate: nil))
                    }
                }
            } else {
                requestActivity(surfaceId: surface.id, state: state)
            }
        }
    }

    func stopAndEndAll() async {
        let previous = Activity<OrbiPinActivityAttributes>.activities
        pushToStartTask?.cancel()
        pushToStartTask = nil
        newActivitiesTask?.cancel()
        newActivitiesTask = nil

        for task in tokenTasks.values { task.cancel() }
        for task in stateTasks.values { task.cancel() }
        tokenTasks.removeAll()
        stateTasks.removeAll()
        endedReported.removeAll()
        registrations = ActivityRegistrations()
        started = false

        // Tear down observers before suspending. A new pairing can then start
        // safely while the previous activities are being dismissed.
        for activity in previous {
            await activity.end(nil, dismissalPolicy: .immediate)
        }
    }

    // MARK: - Private

    private func requestActivity(surfaceId: String, state: OrbiPinActivityAttributes.ContentState) {
        let attributes = OrbiPinActivityAttributes(surfaceId: surfaceId)
        if let activity = try? Activity<OrbiPinActivityAttributes>.request(
            attributes: attributes,
            content: ActivityContent(state: state, staleDate: nil),
            pushType: .token
        ) {
            observe(activity: activity)
        }
    }

    private func end(_ activity: Activity<OrbiPinActivityAttributes>) {
        Task { [weak self] in
            await activity.end(nil, dismissalPolicy: .immediate)
            await self?.finish(activityId: activity.id)
        }
    }

    private func finish(activityId: String) async {
        guard tokenTasks[activityId] != nil || stateTasks[activityId] != nil else { return }
        registrations.release(activityId)
        tokenTasks[activityId]?.cancel()
        tokenTasks[activityId] = nil
        stateTasks[activityId]?.cancel()
        stateTasks[activityId] = nil
        await reportEnded(activityId: activityId)
    }

    private func reportEnded(activityId: String) async {
        guard !endedReported.contains(activityId) else { return }
        endedReported.insert(activityId)
        guard let client = makeClient() else { return }
        try? await client.deleteLiveActivity(activityId: activityId)
    }

    private func makeState(from surface: Surface) -> OrbiPinActivityAttributes.ContentState {
        OrbiPinActivityAttributes.ContentState(
            surfaceId: surface.id,
            version: surface.version,
            title: surface.title,
            view: surface.view.liveActivityView,
            updatedAt: surface.updatedAt
        )
    }

    private func makeClient() -> OrbiPinClient? {
        guard let baseURL = store.serverURL, let token = store.deviceToken else { return nil }
        return OrbiPinClient(baseURL: baseURL, token: token, timeout: 8)
    }

    private func registerPushToken(kind: PushTokenKind, token: String) async {
        guard let client = makeClient(), registrations.claim(kind.rawValue, token: token) else { return }
        do {
            try await client.registerPushToken(kind: kind, token: token)
        } catch {
            registrations.release(kind.rawValue, failedToken: token)
        }
    }

    private func registerLiveActivity(surfaceId: String, activityId: String, pushToken: String) {
        guard let client = makeClient(), registrations.claim(activityId, token: pushToken) else { return }
        Task { [weak self] in
            do {
                try await client.registerLiveActivity(surfaceId: surfaceId, activityId: activityId, pushToken: pushToken)
            } catch {
                self?.registrations.release(activityId, failedToken: pushToken)
            }
        }
    }
}
