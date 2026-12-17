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

        if tokenTasks[id] == nil {
            tokenTasks[id] = Task { [weak self] in
                for await tokenData in activity.pushTokenUpdates {
                    guard !Task.isCancelled else { break }
                    let hex = tokenData.hexString
                    await self?.registerLiveActivity(surfaceId: surfaceId, activityId: id, pushToken: hex)
                }
            }
        }

        if stateTasks[id] == nil {
            stateTasks[id] = Task { [weak self] in
                for await state in activity.activityStateUpdates {
                    if state == .ended || state == .dismissed {
                        await self?.finish(activityId: id)
                        break
                    }
                }
            }
        }

        if let token = activity.pushToken {
            let hex = token.hexString
            Task { [weak self] in
                await self?.registerLiveActivity(surfaceId: surfaceId, activityId: id, pushToken: hex)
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
            if let token = activity.pushToken {
                await registerLiveActivity(
                    surfaceId: activity.attributes.surfaceId,
                    activityId: activity.id,
                    pushToken: token.hexString
                )
            }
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
            end(activity, finalState: nil, dismissal: .immediate)
        }

        for surface in active {
            let matches = existing.filter { $0.attributes.surfaceId == surface.id }
            let state = makeState(from: surface)
            if let current = matches.first {
                for duplicate in matches.dropFirst() {
                    end(duplicate, finalState: nil, dismissal: .immediate)
                }
                observe(activity: current)
                if current.content.state != state {
                    Task {
                        await current.update(ActivityContent(state: state, staleDate: nil))
                    }
                }
            } else {
                requestActivity(surfaceId: surface.id, state: state)
            }
        }
    }

    func handleUpdated(_ surface: Surface) {
        if surface.status == .ended {
            handleEnded(surface)
            return
        }
        guard surface.isActive, surface.supportsLiveActivity else { return }
        guard ActivityAuthorizationInfo().areActivitiesEnabled else { return }
        start()

        let state = makeState(from: surface)
        let matches = Activity<OrbiPinActivityAttributes>.activities.filter {
            $0.attributes.surfaceId == surface.id
        }
        if let current = matches.first {
            for duplicate in matches.dropFirst() {
                end(duplicate, finalState: nil, dismissal: .immediate)
            }
            observe(activity: current)
            if current.content.state != state {
                Task {
                    await current.update(ActivityContent(state: state, staleDate: nil))
                }
            }
        } else {
            requestActivity(surfaceId: surface.id, state: state)
        }
    }

    func handleEnded(_ surface: Surface) {
        let finalState = makeState(from: surface)
        for activity in Activity<OrbiPinActivityAttributes>.activities
        where activity.attributes.surfaceId == surface.id {
            end(activity, finalState: finalState, dismissal: .default)
        }
    }

    func stopAndEndAll() async {
        pushToStartTask?.cancel()
        pushToStartTask = nil
        newActivitiesTask?.cancel()
        newActivitiesTask = nil

        for activity in Activity<OrbiPinActivityAttributes>.activities {
            await activity.end(nil, dismissalPolicy: .immediate)
            await finish(activityId: activity.id)
        }
        for task in tokenTasks.values { task.cancel() }
        for task in stateTasks.values { task.cancel() }
        tokenTasks.removeAll()
        stateTasks.removeAll()
        endedReported.removeAll()
        started = false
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

    private func end(
        _ activity: Activity<OrbiPinActivityAttributes>,
        finalState: OrbiPinActivityAttributes.ContentState?,
        dismissal: ActivityUIDismissalPolicy
    ) {
        let id = activity.id
        Task { [weak self] in
            if let finalState {
                await activity.end(
                    ActivityContent(state: finalState, staleDate: nil),
                    dismissalPolicy: dismissal
                )
            } else {
                await activity.end(nil, dismissalPolicy: dismissal)
            }
            await self?.finish(activityId: id)
        }
    }

    private func finish(activityId: String) async {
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
        guard let client = makeClient() else { return }
        try? await client.registerPushToken(kind: kind, token: token)
    }

    private func registerLiveActivity(surfaceId: String, activityId: String, pushToken: String) async {
        guard let client = makeClient() else { return }
        try? await client.registerLiveActivity(surfaceId: surfaceId, activityId: activityId, pushToken: pushToken)
    }
}
