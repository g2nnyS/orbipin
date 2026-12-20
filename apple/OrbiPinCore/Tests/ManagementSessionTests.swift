import XCTest
@testable import OrbiPinCore

final class MemoryVault: CredentialStore {
    var items: [String: String] = [:]
    var acceptsWrites = true

    func read(account: String) -> String? { items[account] }
    func save(_ credential: String, account: String) -> Bool {
        guard acceptsWrites else { return false }
        items[account] = credential
        return true
    }
    func clear(account: String) { items[account] = nil }
}

@MainActor
final class ManagementSessionTests: XCTestCase {
    private let credential = "private-management-proof"
    private let shared = MemoryVault()
    private let vault = MemoryVault()

    private func device(admin: Bool) -> Device {
        Device(id: "this-device", name: "Primary", platform: "ios", isAdmin: admin, canManage: true)
    }

    private func response() -> AccountSession {
        AccountSession(device: device(admin: true), token: "ordinary-device-token", managementToken: credential)
    }

    private func preferences() throws -> UserDefaults {
        let suite = "account-\(UUID().uuidString)"
        let defaults = try XCTUnwrap(UserDefaults(suiteName: suite))
        addTeardownBlock { UserDefaults(suiteName: suite)?.removePersistentDomain(forName: suite) }
        return defaults
    }

    private func newStore() throws -> SharedStore {
        SharedStore(defaults: try preferences(), credentials: shared)
    }

    func testHostedSignInDiscardsPriorServerAndNeverMigratesBearerTokens() async throws {
        let defaults = try preferences()
        defaults.set("https://self-hosted.example", forKey: "orbipin.serverURL")
        defaults.set("old", forKey: "orbipin.deviceId")
        defaults.set("legacy", forKey: "orbipin.deviceToken")
        vault.items["https://self-hosted.example#old"] = "legacy"
        let session = DeviceSession(store: SharedStore(defaults: defaults, credentials: shared), credentials: vault)
        XCTAssertFalse(session.isSignedIn)
        XCTAssertNil(session.makeClient())
        XCTAssertNil(defaults.string(forKey: "orbipin.serverURL"))
        XCTAssertNil(defaults.string(forKey: "orbipin.deviceToken"))
        XCTAssertTrue(vault.items.isEmpty)
        try session.acceptSession(response())
        XCTAssertEqual(session.makeClient()?.baseURL, OrbiPinClient.serviceURL)
        XCTAssertEqual(session.management?.baseURL, OrbiPinClient.serviceURL)
        let persisted = String(describing: defaults.dictionaryRepresentation())
        XCTAssertFalse(persisted.contains(credential))
        XCTAssertFalse(persisted.contains(response().token))
        XCTAssertEqual(shared.items, ["this-device": response().token])
        XCTAssertEqual(vault.items, ["this-device": credential])
    }

    func testInvalidResponseCannotReplaceOrElevateASession() async throws {
        let session = DeviceSession(store: try newStore(), credentials: vault)
        for result in [
            AccountSession(device: device(admin: false), token: "device", managementToken: credential),
            AccountSession(device: device(admin: true), token: credential, managementToken: credential),
            AccountSession(device: device(admin: true), token: "device", managementToken: "")
        ] {
            XCTAssertThrowsError(try session.acceptSession(result))
        }
        XCTAssertFalse(session.isSignedIn)
        XCTAssertTrue(vault.items.isEmpty)
        XCTAssertTrue(shared.items.isEmpty)
        try session.acceptSession(response())
        XCTAssertThrowsError(try session.acceptSession(response()))
    }

    func testRestartRequiresAuthoritativeRoleAndMatchingManagementCredential() async throws {
        let store = try newStore()
        let initial = DeviceSession(store: store, credentials: vault)
        try initial.acceptSession(response())
        let snapshot = ActiveSurface(device: device(admin: true), surfaces: [])
        let restarted = DeviceSession(store: store, credentials: vault) { _ in snapshot }
        XCTAssertNil(restarted.management)
        await restarted.refresh()
        XCTAssertNotNil(restarted.management)
        let unrelated = DeviceSession(store: store, credentials: MemoryVault()) { _ in snapshot }
        await unrelated.refresh()
        XCTAssertNil(unrelated.management)
        XCTAssertTrue(unrelated.managementStorageFailed)
    }

    func testDemotionDuringSnapshotIsNotOverwrittenByStaleAdminRole() async throws {
        var pending: CheckedContinuation<ActiveSurface, Never>?
        let session = DeviceSession(store: try newStore(), credentials: vault) { _ in
            await withCheckedContinuation { pending = $0 }
        }
        try session.acceptSession(response())
        let refresh = Task { await session.refresh() }
        while pending == nil { await Task.yield() }
        session.handle(.deviceUpdated(device(admin: false)))
        pending?.resume(returning: ActiveSurface(device: device(admin: true), surfaces: []))
        await refresh.value
        XCTAssertEqual(session.device?.isAdmin, false)
        XCTAssertNil(session.management)
    }

    func testSignOutAndDeletionOnlyClearCredentialsAfterConfirmation() async throws {
        let session = DeviceSession(store: try newStore(), credentials: vault)
        try session.acceptSession(response())
        for failure in [OrbiPinError.transport("offline"), .server(status: 401, code: "wrong_user", message: "")] {
            do {
                try await session.endSession { throw failure }
                XCTFail("A failed request must keep the session intact")
            } catch { XCTAssertEqual(error as? OrbiPinError, failure) }
            XCTAssertTrue(session.isSignedIn)
            XCTAssertNotNil(session.management)
            XCTAssertEqual(vault.items.count, 1)
            XCTAssertEqual(shared.items.count, 1)
        }
        try await session.endSession {
            var revoked = self.device(admin: true)
            revoked.revokedAt = "2026-12-01T00:00:00Z"
            session.handle(.deviceUpdated(revoked))
            XCTAssertTrue(session.isSignedIn)
        }
        XCTAssertFalse(session.isSignedIn)
        XCTAssertNil(session.management)
        XCTAssertTrue(vault.items.isEmpty)
        XCTAssertTrue(shared.items.isEmpty)
    }

    func testKeychainWriteFailureCannotLeaveAPartialSignIn() async throws {
        for rejected in [vault, shared] {
            rejected.acceptsWrites = false
            let session = DeviceSession(store: try newStore(), credentials: vault)
            XCTAssertThrowsError(try session.acceptSession(response())) { error in
                XCTAssertEqual(error as? OrbiPinError, .credentialStorage)
            }
            XCTAssertNil(session.management)
            XCTAssertFalse(session.isSignedIn)
            XCTAssertNil(session.store.deviceId)
            XCTAssertTrue(vault.items.isEmpty)
            XCTAssertTrue(shared.items.isEmpty)
            rejected.acceptsWrites = true
        }
    }

    func testImageCacheIsScopedToOneDeviceAndClearedOnSignOut() async throws {
        let folder = FileManager.default.temporaryDirectory.appendingPathComponent(UUID().uuidString)
        defer { try? FileManager.default.removeItem(at: folder) }
        let cache = ImageCache(directory: folder, device: { "current" })
        let store = SharedStore(defaults: try preferences(), credentials: shared, images: cache)
        let session = DeviceSession(store: store, credentials: vault)
        try session.acceptSession(response())
        let url = "https://example.test/image"
        let file = cache.fileURL(for: url, deviceID: "current")
        XCTAssertNotEqual(file, cache.fileURL(for: url, deviceID: "previous"))
        try Data([1]).write(to: file)
        session.disconnect()
        XCTAssertFalse(FileManager.default.fileExists(atPath: file.path))
        for unsafe in ["http://example.test/thumb", "https://name:pass@example.test/thumb", "file:///image"] {
            let image = await cache.load(unsafe)
            XCTAssertNil(image)
        }
    }

    func testRevokedDeviceLosesBothCredentials() async throws {
        let session = DeviceSession(store: try newStore(), credentials: vault)
        try session.acceptSession(response())
        var revoked = device(admin: true)
        revoked.revokedAt = "2026-12-01T00:00:00Z"
        session.handle(.deviceUpdated(revoked))
        XCTAssertFalse(session.isSignedIn)
        XCTAssertNil(session.management)
        XCTAssertTrue(vault.items.isEmpty)
        XCTAssertTrue(shared.items.isEmpty)
    }
}
