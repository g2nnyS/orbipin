import Combine
import Foundation

/// Shared app session. Card grouping, snapshot ordering, HTTP transport and
/// socket reconnection live outside this object and are testable independently.
@MainActor
public final class DeviceSession: ObservableObject {
    public enum Connection: Equatable, Sendable {
        case disconnected, connecting, connected, waiting
    }

    public let store: SharedStore

    @Published public private(set) var surfaces: [Surface] = []
    @Published public private(set) var device: Device?
    @Published public private(set) var management: ManagementClient?
    @Published public private(set) var managementStorageFailed = false
    @Published public private(set) var connection: Connection = .disconnected
    @Published public private(set) var lastSyncAt: Date?
    @Published public private(set) var isPaired: Bool = false
    @Published public private(set) var syncFailed = false
    public var cards: [Card] { Card.group(surfaces) }

    public var onSurfacesReplaced: (([Surface]) -> Void)?
    public var onRevoked: (() -> Void)?
    public var onPairingReplaced: (() async -> Void)?

    private let socket = OrbiPinWebSocket()
    private let credentials: ManagementCredentialStore
    private var memoryOnlyCredential: (account: String, token: String)?
    private var deviceRevision = 0
    private var unpairing = false
    private var recovering = false
    private var account: String? {
        guard let server = store.serverURL, let id = store.deviceId else { return nil }
        return server.absoluteString + "#" + id
    }

    private var generation = UUID()
    private var refreshInFlight = false
    private var needsRefresh = false
    private var state: SurfaceState
    private let snapshotLoader: (OrbiPinClient) async throws -> ActiveSurface

    public init(
        store: SharedStore = .shared,
        credentials: ManagementCredentialStore = ManagementKeychain(),
        snapshotLoader: @escaping (OrbiPinClient) async throws -> ActiveSurface = { try await $0.deviceState() }
    ) {
        self.store = store
        self.credentials = credentials
        self.snapshotLoader = snapshotLoader
        state = SurfaceState(store.isPaired ? store.loadSurfaces() : [])
        surfaces = state.surfaces
        lastSyncAt = store.lastSyncAt
        isPaired = store.isPaired
        socket.onStateChange = { [weak self] status in self?.handleSocketState(status) }
        socket.onMessage = { [weak self] message in self?.handle(message) }
    }

    public func makeClient(timeout: TimeInterval = 12) -> OrbiPinClient? {
        guard let baseURL = store.serverURL, let token = store.deviceToken else { return nil }
        return OrbiPinClient(baseURL: baseURL, token: token, timeout: timeout)
    }

    public func start() {
        guard isPaired else { return }
        if connection == .disconnected { connectSocket() }
        Task { await refresh() }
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
        guard !isPaired, PairingLink.validCode(code),
              let serverURL = OrbiPinClient.normalizeBaseURL(serverURL.absoluteString) else {
            throw OrbiPinError.invalidURL
        }
        let session = generation
        let client = OrbiPinClient(baseURL: serverURL, token: nil, timeout: 15)
        let response = try await client.pair(
            PairRequest(code: code, name: name, platform: platform, model: model,
                        osVersion: osVersion, capabilities: capabilities)
        )
        guard generation == session else { throw CancellationError() }
        try acceptPairing(response, serverURL: serverURL)
        connectSocket()
        await refresh()
    }

    func acceptPairing(_ response: PairResponse, serverURL: URL) throws {
        guard !response.token.isEmpty, !response.device.id.isEmpty else { throw OrbiPinError.invalidResponse }
        guard !isPaired else { throw OrbiPinError.invalidResponse }
        generation = UUID()
        store.savePairing(serverURL: serverURL, token: response.token, deviceId: response.device.id)
        if let account, let secret = response.managementToken, !secret.isEmpty {
            if !credentials.save(secret, account: account) {
                // A one-time setup code was already consumed. Keep the credential
                // in this process only and disclose the persistence failure.
                memoryOnlyCredential = (account, secret)
                managementStorageFailed = true
            }
        }
        isPaired = true
        applyDevice(response.device)
    }

    private func applyDevice(_ updated: Device) {
        guard updated.id == store.deviceId else { return }
        if updated.revokedAt?.isEmpty == false { revoke(); return }
        deviceRevision += 1
        device = updated
        guard updated.isAdmin == true, let account, let server = store.serverURL else {
            management = nil
            return
        }
        if management?.baseURL == server { return }
        management = nil
        let temporary = memoryOnlyCredential?.account == account ? memoryOnlyCredential?.token : nil
        guard let secret = temporary ?? credentials.read(account: account), !secret.isEmpty else {
            managementStorageFailed = true
            return
        }
        managementStorageFailed = temporary != nil
        management = ManagementClient(baseURL: server, token: secret)
    }

    /// The caller must obtain explicit confirmation before redeeming a
    /// recovery link. Only the current server can replace this pairing.
    public func recover(_ link: PairingLink) async throws {
        try await replaceAdministrator(link) { client, request in try await client.pair(request) }
        let session = generation
        await onPairingReplaced?()
        guard session == generation else { return }
        connectSocket()
        await refresh()
    }

    func replaceAdministrator(
        _ link: PairingLink,
        submit: (OrbiPinClient, PairRequest) async throws -> PairResponse
    ) async throws {
        guard isPaired, !recovering, !unpairing, link.isSetup, link.server == store.serverURL,
              let current = device, current.isAdmin == true, current.id == store.deviceId
        else { throw OrbiPinError.invalidURL }
        let session = generation
        recovering = true
        defer { recovering = false }
        let request = PairRequest(code: link.code, name: current.name, platform: current.platform,
                                  model: current.model, osVersion: current.osVersion,
                                  capabilities: current.capabilities)
        // The recovery endpoint needs only the setup code. Do not attach
        // either existing credential to the request.
        let result = try await submit(OrbiPinClient(baseURL: link.server, timeout: 15), request)
        guard generation == session else { throw CancellationError() }
        guard result.device.isAdmin == true, result.device.id != current.id,
              result.device.revokedAt?.isEmpty != false,
              !result.device.id.isEmpty, !result.token.isEmpty,
              result.managementToken?.isEmpty == false else { throw OrbiPinError.invalidResponse }
        disconnect()
        try acceptPairing(result, serverURL: link.server)
    }

    /// A failed request must leave the user paired until they explicitly
    /// choose local-only removal. A previously revoked device is already out.
    public func unpair() async throws {
        try await unpair { try await $0.unpairCurrentDevice() }
    }

    func unpair(using operation: (OrbiPinClient) async throws -> Void) async throws {
        guard !unpairing, !recovering, let client = makeClient(timeout: 8) else { throw OrbiPinError.missingCredentials }
        let session = generation
        unpairing = true
        defer { unpairing = false }
        do {
            try await operation(client)
        } catch OrbiPinError.server(status: 401, code: _, message: _) {
            // The server no longer accepts this device token.
        }
        guard generation == session else { throw CancellationError() }
        disconnect()
    }

    public func refresh() async {
        guard isPaired, let client = makeClient() else { return }
        if refreshInFlight {
            needsRefresh = true
            return
        }
        let session = generation
        refreshInFlight = true
        repeat {
            needsRefresh = false
            state.beginRefresh()
            let revision = deviceRevision
            do {
                let snapshot = try await snapshotLoader(client)
                guard generation == session else { return }
                guard snapshot.device.id == store.deviceId else { throw OrbiPinError.invalidResponse }
                // A socket demotion received during the pull takes precedence.
                if revision == deviceRevision { applyDevice(snapshot.device) }
                guard generation == session else { return }
                state.replace(with: snapshot.surfaces)
                syncFailed = false
                publishState()
            } catch {
                guard generation == session else { return }
                state.cancelRefresh()
                if case OrbiPinError.server(status: 401, code: _, message: _) = error {
                    refreshInFlight = false
                    revoke()
                    return
                }
                syncFailed = true
            }
        } while needsRefresh
        refreshInFlight = false
    }

    @discardableResult
    public func submitAction(surfaceId: String, actionId: String, params: [String: String]? = nil) async throws -> ActionResponse {
        guard let client = makeClient(timeout: 10) else { throw OrbiPinError.missingCredentials }
        let session = generation
        let response = try await client.submitAction(
            ActionRequest(surfaceId: surfaceId, actionId: actionId, params: params, requestId: UUID().uuidString)
        )
        guard session == generation else { throw CancellationError() }
        // A 202 acknowledges the event. Reconcile the actual result via WS or a fallback pull.
        if connection != .connected {
            Task {
                try? await Task.sleep(for: .seconds(1))
                guard generation == session else { return }
                await refresh()
            }
        }
        return response
    }

    public func changeCard(id: String, change: CardChange) async throws {
        guard let client = makeClient() else { throw OrbiPinError.missingCredentials }
        let session = generation
        try await client.changeCard(id, change: change)
        guard generation == session else { throw CancellationError() }
        state.applyConfirmedChange(to: id, change: change)
        publishState()
        await refresh()
    }

    public func removeCard(id: String) async throws {
        guard let client = makeClient() else { throw OrbiPinError.missingCredentials }
        let session = generation
        try await client.removeCard(id)
        guard generation == session else { throw CancellationError() }
        state.applyConfirmedChange(to: id, change: nil)
        publishState()
        await refresh()
    }

    public func disconnect() {
        generation = UUID()
        refreshInFlight = false
        needsRefresh = false
        hasPublished = false
        socket.stop()
        if let account { credentials.clear(account: account) }
        memoryOnlyCredential = nil
        management = nil
        managementStorageFailed = false
        state = SurfaceState()
        surfaces = []
        device = nil
        connection = .disconnected
        lastSyncAt = nil
        syncFailed = false
        store.clearAll()
        isPaired = false
    }

    private func connectSocket() {
        guard let request = try? makeClient()?.socketRequest() else { return }
        socket.connect(request: request)
    }

    private func revoke() {
        // DELETE and recovery can revoke the old token before the HTTP
        // response arrives. Only the initiating operation may tear it down.
        guard !unpairing, !recovering else { return }
        disconnect()
        onRevoked?()
    }

    private func publishState() {
        let now = Date()
        lastSyncAt = now
        store.lastSyncAt = now
        guard surfaces != state.surfaces || !hasPublished else { return }
        hasPublished = true
        surfaces = state.surfaces
        store.saveSurfaces(surfaces)
        onSurfacesReplaced?(surfaces)
    }

    private var hasPublished = false

    private func handleSocketState(_ status: OrbiPinWebSocket.ConnectionState) {
        switch status {
        case .idle: connection = .disconnected
        case .connecting: connection = .connecting
        case .connected:
            connection = .connected
            Task { await refresh() }
        case .waiting:
            connection = .waiting
            // A revoked server credential can close the socket before hello.
            // The authenticated state endpoint distinguishes 401 from an outage.
            Task { await refresh() }
        }
    }

    func handle(_ message: ServerMessage) {
        guard isPaired else { return }
        switch message {
        case .hello, .event, .other:
            break
        case .surfaceUpdated(let surface):
            if state.apply(surface) { publishState() }
        case .surfaceEnded(let surface):
            if state.apply(surface, ended: true) { publishState() }
        case .deviceUpdated(let updated):
            applyDevice(updated)
        case .cardsChanged:
            Task { await refresh() }
        }
    }
}
