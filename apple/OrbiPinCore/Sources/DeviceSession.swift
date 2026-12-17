import Combine
import Foundation

/// Pairing state, active surfaces, realtime WebSocket sync and action submission.
/// Shared by the iOS and macOS apps; platform glue (widget reloads, Live Activities,
/// push registration) lives in the app targets and hooks into the callbacks below.
@MainActor
public final class DeviceSession: ObservableObject {
    public enum Connection: Equatable, Sendable {
        case disconnected
        case connecting
        case connected
        case waiting
    }

    public let store: SharedStore

    @Published public private(set) var surfaces: [Surface] = []
    @Published public private(set) var device: Device?
    @Published public private(set) var connection: Connection = .disconnected
    @Published public private(set) var lastSyncAt: Date?
    @Published public private(set) var isPaired: Bool = false

    public var onSurfacesReplaced: (([Surface]) -> Void)?
    public var onSurfaceUpdated: ((Surface) -> Void)?
    public var onSurfaceEnded: ((Surface) -> Void)?
    public var onDeviceUpdated: ((Device) -> Void)?

    private let socket = OrbiPinWebSocket()
    private var refreshInFlight = false

    public init(store: SharedStore = .shared) {
        self.store = store
        self.surfaces = store.loadSurfaces().filter { $0.isActive }
        self.lastSyncAt = store.lastSyncAt
        self.isPaired = store.isPaired
        socket.onStateChange = { [weak self] state in
            Task { @MainActor [weak self] in
                self?.handleSocketState(state)
            }
        }
        socket.onMessage = { [weak self] message in
            Task { @MainActor [weak self] in
                self?.handle(message)
            }
        }
    }

    deinit {
        socket.stop(notify: false)
    }

    // MARK: - Client

    public func makeClient(timeout: TimeInterval = 12) -> OrbiPinClient? {
        guard let baseURL = store.serverURL, let token = store.deviceToken else { return nil }
        return OrbiPinClient(baseURL: baseURL, token: token, timeout: timeout)
    }

    // MARK: - Lifecycle

    /// Begins realtime sync and refreshes state for an already paired device.
    public func start() {
        guard isPaired else { return }
        connectSocket()
        Task { [weak self] in
            await self?.refresh()
        }
    }

    public func pair(
        serverURL: URL,
        code: String,
        name: String,
        platform: String,
        model: String?,
        osVersion: String?,
        capabilities: DeviceCapabilities?
    ) async throws {
        let client = OrbiPinClient(baseURL: serverURL, token: nil, timeout: 15)
        let response = try await client.pair(
            PairRequest(
                code: code,
                name: name,
                platform: platform,
                model: model,
                osVersion: osVersion,
                capabilities: capabilities
            )
        )
        store.savePairing(serverURL: serverURL, token: response.token, deviceId: response.device.id)
        device = response.device
        isPaired = true
        connectSocket()
        await refresh()
    }

    public func refresh() async {
        guard isPaired, let client = makeClient() else { return }
        guard !refreshInFlight else { return }
        refreshInFlight = true
        defer { refreshInFlight = false }
        do {
            let snapshot = try await client.deviceState()
            apply(snapshot: snapshot)
        } catch {
            // Keep cached state; connection status communicates reachability.
        }
    }

    public func submitAction(surfaceId: String, actionId: String, params: [String: String]? = nil) async throws {
        guard let client = makeClient(timeout: 10) else { throw OrbiPinError.missingCredentials }
        _ = try await client.submitAction(
            ActionRequest(
                surfaceId: surfaceId,
                actionId: actionId,
                params: params,
                requestId: UUID().uuidString
            )
        )
        await refresh()
    }

    public func disconnect() {
        socket.stop()
        surfaces = []
        device = nil
        connection = .disconnected
        lastSyncAt = nil
        store.clearAll()
        isPaired = false
    }

    // MARK: - Private

    private func connectSocket() {
        guard let baseURL = store.serverURL,
              let token = store.deviceToken,
              let url = OrbiPinClient.webSocketURL(baseURL: baseURL, token: token)
        else { return }
        socket.connect(url: url)
    }

    private func apply(snapshot: ActiveSurface) {
        let active = snapshot.surfaces.filter { $0.isActive }
        surfaces = active
        device = snapshot.device
        let now = Date()
        lastSyncAt = now
        store.saveSurfaces(active)
        store.lastSyncAt = now
        onDeviceUpdated?(snapshot.device)
        onSurfacesReplaced?(active)
    }

    private func handleSocketState(_ state: OrbiPinWebSocket.ConnectionState) {
        switch state {
        case .idle:
            connection = .disconnected
        case .connecting:
            connection = .connecting
        case .connected:
            connection = .connected
            // Resync after every (re)connect; delivery is not guaranteed.
            Task { [weak self] in
                await self?.refresh()
            }
        case .waiting:
            connection = .waiting
        }
    }

    private func handle(_ message: ServerMessage) {
        switch message {
        case .hello:
            break
        case .surfaceUpdated(let surface):
            if surface.status == .active {
                upsert(surface)
                store.upsertSurface(surface)
                onSurfaceUpdated?(surface)
            } else {
                end(surface)
            }
        case .surfaceEnded(let surface):
            end(surface)
        case .deviceUpdated(let updated):
            device = updated
            onDeviceUpdated?(updated)
        case .event, .other:
            break
        }
    }

    private func upsert(_ surface: Surface) {
        if let index = surfaces.firstIndex(where: { $0.id == surface.id }) {
            surfaces[index] = surface
        } else {
            surfaces.append(surface)
        }
    }

    private func end(_ surface: Surface) {
        surfaces.removeAll { $0.id == surface.id }
        store.removeSurface(id: surface.id)
        onSurfaceEnded?(surface)
    }
}
