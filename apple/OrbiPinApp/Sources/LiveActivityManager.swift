import ActivityKit
import OrbiPinCore
import UIKit

/// Observe ActivityKit for the signed-in lifetime of this process. Only a
/// foreground device can create or reconcile activities from server snapshots.
@MainActor
final class LiveActivityManager {
    private typealias Live = Activity<OrbiPinActivityAttributes>
    private let store: SharedStore
    private var pushToStartTask: Task<Void, Never>?
    private var newActivitiesTask: Task<Void, Never>?
    private var tokenTasks: [String: Task<Void, Never>] = [:]
    private var stateTasks: [String: Task<Void, Never>] = [:]
    private var activities: [String: Live] = [:]
    private var localIDs = Set<String>()
    private var ending = Set<String>()
    private var registrations = ActivityRegistrations()
    private var launchScan: RegistrationWork?
    private var uploads: [String: RegistrationWork] = [:]
    private var starts: [String: Task<Void, Never>] = [:]
    private var removalCheck: Task<Void, Never>?
    private var plan = ActivityReconciliation()
    private var foreground = false

    init(store: SharedStore = .shared) {
        self.store = store
    }

    private var canReconcile: Bool {
        foreground && UIApplication.shared.applicationState == .active && store.isSignedIn
    }

    func start() {
        guard store.isSignedIn else { return }
        if newActivitiesTask == nil {
            // Acquire time before returning from a windowless launch. The new
            // activity or its first token can appear just after the first scan.
            if UIApplication.shared.applicationState == .background {
                let scan = RegistrationWork()
                launchScan = scan
                scan.begin { [weak self] in
                    do { try await Task.sleep(for: .seconds(1)) } catch { return }
                    guard let self, !Task.isCancelled else { return }
                    self.scanTokens()
                    self.launchScan = nil
                }
            }
            newActivitiesTask = Task { [weak self] in
                for await activity in Live.activityUpdates {
                    guard !Task.isCancelled else { return }
                    self?.observe(activity)
                }
            }
        }
        if #available(iOS 17.2, *) {
            if pushToStartTask == nil {
                pushToStartTask = Task { [weak self] in
                    for await token in Live.pushToStartTokenUpdates {
                        guard !Task.isCancelled else { return }
                        self?.registerStart(token.hexString)
                    }
                }
            }
        }
        scanTokens()
    }

    private func scanTokens() {
        if #available(iOS 17.2, *), let token = Live.pushToStartToken {
            registerStart(token.hexString)
        }
        for activity in Live.activities { observe(activity) }
    }

    private func observe(_ activity: Live) {
        let id = activity.id
        let surfaceId = activity.attributes.surfaceId
        guard activity.activityState != .ended, activity.activityState != .dismissed, !ending.contains(id) else { return }
        activities[id] = activity
        starts.removeValue(forKey: surfaceId)?.cancel()
        if let token = activity.pushToken { register(activity, token: token.hexString) }

        if tokenTasks[id] == nil {
            tokenTasks[id] = Task { [weak self] in
                for await token in activity.pushTokenUpdates {
                    guard !Task.isCancelled else { return }
                    self?.register(activity, token: token.hexString)
                }
            }
            stateTasks[id] = Task { [weak self] in
                for await state in activity.activityStateUpdates {
                    guard !Task.isCancelled else { return }
                    if state == .ended || state == .dismissed {
                        self?.finish(id)
                        return
                    }
                }
            }
        }
        // A push may arrive just after the local fallback. Never dismiss
        // the system-observed activity in favor of our own duplicate.
        if canReconcile && !localIDs.contains(id) {
            for other in activities.values where localIDs.contains(other.id) && other.attributes.surfaceId == surfaceId {
                end(other)
            }
        }
    }

    func enterForeground() { foreground = true }

    func enterBackground() {
        foreground = false
        removalCheck?.cancel()
        removalCheck = nil
        for task in starts.values { task.cancel() }
        starts.removeAll()
    }

    func reconcile(activeSurfaces: [Surface]) {
        guard canReconcile, ActivityAuthorizationInfo().areActivitiesEnabled else { return }
        plan.refresh(activeSurfaces)
        for activity in Live.activities { observe(activity) }
        for id in starts.keys where plan.visible[id] == nil {
            starts.removeValue(forKey: id)?.cancel()
        }
        var missing: [String: Int] = [:]
        for activity in activities.values where !ending.contains(activity.id) {
            let surfaceID = activity.attributes.surfaceId
            if plan.shouldEnd(activityID: activity.id, surfaceID: surfaceID, version: activity.content.state.version) {
                end(activity)
            } else if let surface = plan.visible[surfaceID] {
                let state = makeState(from: surface)
                if activity.content.state.version <= state.version && activity.content.state != state {
                    Task { [weak self] in
                        guard self?.canReconcile == true, self?.plan.visible[surfaceID]?.version == state.version,
                              activity.content.state.version <= state.version else { return }
                        await activity.update(ActivityContent(state: state, staleDate: nil))
                    }
                }
            } else {
                missing[activity.id] = activity.content.state.version
            }
        }
        verifyMissing(missing)
        for id in plan.visible.keys where !hasActivity(id) && starts[id] == nil {
            starts[id] = Task { [weak self] in
                // APNs acceptance does not guarantee delivery. Allow a real
                // push to materialize before rechecking system state.
                do { try await Task.sleep(for: .seconds(2)) } catch { return }
                guard !Task.isCancelled else { return }
                self?.startIfStillNeeded(id)
            }
        }
    }

    // A cold launch can also rediscover activities that expired while this
    // process was gone. Batch those checks and never act on a failed fetch.
    private func verifyMissing(_ missing: [String: Int]) {
        guard !missing.isEmpty, removalCheck == nil else { return }
        removalCheck = Task { [weak self] in
            do { try await Task.sleep(for: .seconds(3)) } catch { return }
            guard let self, !Task.isCancelled else { return }
            defer { if !Task.isCancelled { self.removalCheck = nil } }
            guard self.canReconcile, let client = self.makeClient(),
                  let snapshot = try? await client.deviceState(),
                  !Task.isCancelled, self.canReconcile, snapshot.device.id == self.store.deviceId else { return }
            for (id, version) in missing {
                guard let activity = self.activities[id],
                      self.plan.verifiedRemoval(surfaceID: activity.attributes.surfaceId, missingVersion: version,
                                                currentVersion: activity.content.state.version,
                                                snapshot: snapshot.surfaces) else { continue }
                self.end(activity)
            }
        }
    }

    private func hasActivity(_ surfaceID: String) -> Bool {
        activities.values.contains { $0.attributes.surfaceId == surfaceID && !ending.contains($0.id) }
    }

    private func startIfStillNeeded(_ surfaceID: String) {
        starts[surfaceID] = nil
        guard canReconcile, ActivityAuthorizationInfo().areActivitiesEnabled else { return }
        for activity in Live.activities where activity.attributes.surfaceId == surfaceID { observe(activity) }
        guard let surface = plan.fallback(surfaceID, foreground: canReconcile, alreadyRunning: hasActivity(surfaceID)) else { return }
        if let activity = try? Live.request(
            attributes: OrbiPinActivityAttributes(surfaceId: surfaceID),
            content: ActivityContent(state: makeState(from: surface), staleDate: nil),
            pushType: .token
        ) {
            localIDs.insert(activity.id)
            _ = plan.shouldEnd(activityID: activity.id, surfaceID: surfaceID, version: surface.version)
            observe(activity)
        }
    }

    func stopAndEndAll() async {
        enterBackground()
        let previous = Live.activities
        pushToStartTask?.cancel()
        pushToStartTask = nil
        newActivitiesTask?.cancel()
        newActivitiesTask = nil
        launchScan?.cancel()
        launchScan = nil
        for task in tokenTasks.values { task.cancel() }
        for task in stateTasks.values { task.cancel() }
        for upload in uploads.values { upload.cancel() }
        tokenTasks.removeAll()
        stateTasks.removeAll()
        uploads.removeAll()
        activities.removeAll()
        localIDs.removeAll()
        ending.removeAll()
        registrations = ActivityRegistrations()
        plan = ActivityReconciliation()
        for activity in previous { await activity.end(nil, dismissalPolicy: .immediate) }
    }

    private func end(_ activity: Live) {
        guard ending.insert(activity.id).inserted else { return }
        Task { [weak self] in
            await activity.end(nil, dismissalPolicy: .immediate)
            self?.finish(activity.id)
        }
    }

    private func finish(_ id: String) {
        guard activities.removeValue(forKey: id) != nil else { return }
        plan.forget(id)
        ending.remove(id)
        localIDs.remove(id)
        uploads.removeValue(forKey: id)?.cancel()
        registrations.release(id)
        tokenTasks.removeValue(forKey: id)?.cancel()
        stateTasks.removeValue(forKey: id)?.cancel()
        guard let client = makeClient() else { return }
        Task { try? await client.deleteLiveActivity(activityId: id) }
    }

    private func makeState(from surface: Surface) -> OrbiPinActivityAttributes.ContentState {
        OrbiPinActivityAttributes.ContentState(
            surfaceId: surface.id, version: surface.version, title: surface.title,
            view: surface.view.liveActivityView, updatedAt: surface.updatedAt
        )
    }

    private func makeClient() -> OrbiPinClient? {
        guard let token = store.deviceToken else { return nil }
        return OrbiPinClient(baseURL: OrbiPinClient.serviceURL, token: token, timeout: 6)
    }

    private func registerStart(_ token: String) {
        upload(id: PushTokenKind.liveActivityStart.rawValue, token: token) { client in
            try await client.registerPushToken(kind: .liveActivityStart, token: token)
        }
    }

    private func register(_ activity: Live, token: String) {
        let id = activity.id
        guard activities[id] != nil, !ending.contains(id) else { return }
        let origin: ActivityOrigin = localIDs.contains(id) ? .local : .observed
        upload(id: id, token: token) { client in
            try await client.registerLiveActivity(surfaceId: activity.attributes.surfaceId,
                                                  activityId: id, pushToken: token, origin: origin)
        }
    }

    private func upload(id: String, token: String, send: @escaping (OrbiPinClient) async throws -> Void) {
        guard registrations.claim(id, token: token) else { return }
        guard let client = makeClient() else {
            registrations.release(id, failedToken: token)
            return
        }
        uploads[id]?.cancel()
        let upload = RegistrationWork()
        uploads[id] = upload
        upload.begin { [weak self, weak upload] in
            let succeeded: Bool
            do {
                try await ActivityRegistrations.send { try await send(client) }
                succeeded = true
            } catch {
                succeeded = false
            }
            guard let self, let upload, self.uploads[id] === upload else { return }
            self.uploads[id] = nil
            if !succeeded { self.registrations.release(id, failedToken: token) }
        }
    }
}

/// Extend only the finite launch scan or token POST, not the lifetime of observers.
@MainActor
private final class RegistrationWork {
    private var ticket: UIBackgroundTaskIdentifier = .invalid
    private var task: Task<Void, Never>?

    func begin(_ operation: @escaping @MainActor () async -> Void) {
        ticket = UIApplication.shared.beginBackgroundTask(withName: "OrbiPin ActivityKit registration") {
            [weak self] in self?.cancel()
        }
        task = Task {
            defer { finish() }
            await operation()
        }
    }

    func cancel() {
        task?.cancel()
        finish()
    }

    private func finish() {
        if ticket != .invalid {
            UIApplication.shared.endBackgroundTask(ticket)
            ticket = .invalid
        }
        task = nil
    }
}
