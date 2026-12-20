import XCTest
@testable import OrbiPinCore

private final class MemoryVault: ManagementCredentialStore {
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

final class ManagementSessionTests: XCTestCase {
    private let base = URL(string: "https://server.example.org/base")!
    private let credential = "private-management-proof"

    private func device(admin: Bool) -> Device {
        Device(id: "this-device", name: "Primary", platform: "ios", isAdmin: admin, canManage: true)
    }

    private func response(admin: Bool) -> PairResponse {
        PairResponse(device: device(admin: admin), token: "ordinary-device-token", managementToken: credential)
    }

    func testSetupAndInvitationCodeTypesCannotBeInterchanged() throws {
        let raw = "orbipin://setup?server=https%3A%2F%2Fserver.example.org%2Fbase&code=op_setup_A8U-l1_0"
        let setup = try XCTUnwrap(PairingLink(raw))
        XCTAssertEqual(setup.server, base)
        XCTAssertTrue(setup.isSetup)
        XCTAssertNil(PairingLink(raw.replacingOccurrences(of: "//setup", with: "//pair")))
        XCTAssertNil(PairingLink(raw.replacingOccurrences(of: "op_setup_A8U-l1_0", with: "123456")))
        XCTAssertFalse(PairingLink.validCode("op_setup_"))
        XCTAssertFalse(PairingLink.validCode("op_setup_bad?"))
        XCTAssertNil(PairingLink.invitation(server: base, code: setup.code))
        let link = try XCTUnwrap(PairingLink.invitation(server: base, code: "001234"))
        let invitation = try XCTUnwrap(PairingLink(link.absoluteString))
        XCTAssertEqual(invitation.server, base)
        XCTAssertEqual(invitation.code, "001234")
        XCTAssertFalse(invitation.isSetup)
    }

    func testInvitationDestinationRejectsCredentialsAndPrivateLinks() throws {
        for raw in ["https://user:password@server.example", "https://server.example/?token=secret",
                    "https://server.example/#private", "https://server.example/s/op_private/SKILL.md"] {
            XCTAssertNil(OrbiPinClient.normalizeBaseURL(raw))
            XCTAssertNil(PairingLink.invitation(server: try XCTUnwrap(URL(string: raw)), code: "123456"))
        }
    }

    func testLegacyPairResponseDecodesAsUnprivileged() throws {
        let raw = #"{"device":{"id":"old","name":"Legacy","platform":"ios"},"token":"device"}"#
        let decoded = try JSONDecoder().decode(PairResponse.self, from: Data(raw.utf8))
        XCTAssertNil(decoded.device.isAdmin)
        XCTAssertNil(decoded.device.canManage)
        XCTAssertNil(decoded.managementToken)
    }

    @MainActor
    func testRoleDemotionAndPromotionUseOnlyThePrivateCredential() async throws {
        let vault = MemoryVault()
        let suite = "pairing-\(UUID().uuidString)"
        let defaults = try XCTUnwrap(UserDefaults(suiteName: suite))
        defer { defaults.removePersistentDomain(forName: suite) }
        let store = SharedStore(defaults: defaults)
        let session = DeviceSession(store: store, credentials: vault)
        try session.acceptPairing(response(admin: false), serverURL: base)
        XCTAssertNil(session.management)
        XCTAssertThrowsError(try session.acceptPairing(response(admin: true), serverURL: base))
        XCTAssertNil(session.management)
        XCTAssertEqual(store.deviceToken, "ordinary-device-token")
        XCTAssertEqual(Array(vault.items.values), [credential])
        XCTAssertFalse(String(describing: defaults.persistentDomain(forName: suite)).contains(credential))
        session.handle(.deviceUpdated(device(admin: true)))
        XCTAssertEqual(session.management?.baseURL, base)
        session.handle(.deviceUpdated(device(admin: false)))
        XCTAssertNil(session.management)
        XCTAssertEqual(vault.items.count, 1)
        session.handle(.deviceUpdated(device(admin: true)))
        XCTAssertNotNil(session.management)
        var revoked = device(admin: true)
        revoked.revokedAt = "2026-12-01T00:00:00Z"
        session.handle(.deviceUpdated(revoked))
        XCTAssertNil(session.management)
        XCTAssertTrue(vault.items.isEmpty)
        XCTAssertFalse(session.isPaired)
    }

    @MainActor
    func testRestartRequiresAuthoritativeRoleAndMatchingServer() async throws {
        let vault = MemoryVault()
        let store = SharedStore(suiteName: "pairing-\(UUID().uuidString)")
        let initial = DeviceSession(store: store, credentials: vault)
        try initial.acceptPairing(response(admin: true), serverURL: base)
        defer { initial.disconnect() }
        let snapshot = ActiveSurface(device: device(admin: true), surfaces: [])
        let restarted = DeviceSession(store: store, credentials: vault) { _ in snapshot }
        XCTAssertNil(restarted.management)
        await restarted.refresh()
        XCTAssertNotNil(restarted.management)
        store.serverURL = URL(string: "https://different.example.org")
        let unrelated = DeviceSession(store: store, credentials: vault) { _ in snapshot }
        await unrelated.refresh()
        XCTAssertNil(unrelated.management)
        XCTAssertTrue(unrelated.managementStorageFailed)
        store.serverURL = base
    }

    @MainActor
    func testDemotionDuringSnapshotIsNotOverwrittenByStaleAdminRole() async throws {
        let store = SharedStore(suiteName: "pairing-\(UUID().uuidString)")
        var pending: CheckedContinuation<ActiveSurface, Never>?
        let session = DeviceSession(store: store, credentials: MemoryVault()) { _ in
            await withCheckedContinuation { pending = $0 }
        }
        try session.acceptPairing(response(admin: true), serverURL: base)
        defer { session.disconnect() }
        let refresh = Task { await session.refresh() }
        while pending == nil { await Task.yield() }
        session.handle(.deviceUpdated(device(admin: false)))
        pending?.resume(returning: ActiveSurface(device: device(admin: true), surfaces: []))
        await refresh.value
        XCTAssertEqual(session.device?.isAdmin, false)
        XCTAssertNil(session.management)
    }

    @MainActor
    func testUnpairUsesDeviceCredentialAndPreservesAccessWhenRejected() async throws {
        let vault = MemoryVault()
        let store = SharedStore(suiteName: "pairing-\(UUID().uuidString)")
        let session = DeviceSession(store: store, credentials: vault)
        try session.acceptPairing(response(admin: true), serverURL: base)
        defer { session.disconnect() }
        for failure in [OrbiPinError.transport("offline"), .server(status: 409, code: "last_admin", message: "")] {
            do {
                try await session.unpair { client in
                    XCTAssertEqual(client.token, "ordinary-device-token")
                    throw failure
                }
                XCTFail("A failed request cannot silently unpair the device")
            } catch { XCTAssertEqual(error as? OrbiPinError, failure) }
            XCTAssertTrue(session.isPaired)
            XCTAssertNotNil(session.management)
            XCTAssertEqual(vault.items.count, 1)
        }
        try await session.unpair { _ in }
        XCTAssertFalse(session.isPaired)
        XCTAssertNil(session.management)
        XCTAssertTrue(vault.items.isEmpty)
    }

    @MainActor
    func testMissingKeychainCannotLeakManagementTokenToSharedStore() async throws {
        let vault = MemoryVault()
        vault.acceptsWrites = false
        let store = SharedStore(suiteName: "pairing-\(UUID().uuidString)")
        let session = DeviceSession(store: store, credentials: vault)
        try session.acceptPairing(response(admin: true), serverURL: base)
        XCTAssertTrue(session.managementStorageFailed)
        XCTAssertNotNil(session.management)
        XCTAssertEqual(store.deviceToken, "ordinary-device-token")
        XCTAssertTrue(vault.items.isEmpty)
        session.disconnect()
        XCTAssertNil(session.management)
    }

    @MainActor
    func testRecoveryRejectsOtherServersAndOrdinaryCodesBeforeRequesting() async throws {
        let store = SharedStore(suiteName: "pairing-\(UUID().uuidString)")
        let vault = MemoryVault()
        let session = DeviceSession(store: store, credentials: vault)
        try session.acceptPairing(response(admin: true), serverURL: base)
        defer { session.disconnect() }
        for raw in [
            "orbipin://setup?server=https://different.example.org/base&code=op_setup_link",
            "orbipin://setup?server=https://server.example.org/another&code=op_setup_link",
            "orbipin://pair?server=https://server.example.org/base&code=123456"
        ] {
            let link = try XCTUnwrap(PairingLink(raw))
            do {
                try await session.replaceAdministrator(link) { _, _ in
                    XCTFail("Different origins and ordinary codes must never be submitted")
                    throw OrbiPinError.invalidResponse
                }
                XCTFail("Unexpected success")
            } catch { XCTAssertEqual(error as? OrbiPinError, .invalidURL) }
        }
        XCTAssertNotNil(session.management)
        XCTAssertEqual(Array(vault.items.values), [credential])
    }

    @MainActor
    func testFailedRecoveryLeavesTheOriginalPairingIntact() async throws {
        let store = SharedStore(suiteName: "pairing-\(UUID().uuidString)")
        let vault = MemoryVault()
        let session = DeviceSession(store: store, credentials: vault)
        try session.acceptPairing(response(admin: true), serverURL: base)
        defer { session.disconnect() }
        let link = try XCTUnwrap(PairingLink("orbipin://setup?server=https://server.example.org/base&code=op_setup_recover"))
        do {
            try await session.replaceAdministrator(link) { _, _ in throw OrbiPinError.transport("offline") }
            XCTFail("Unexpected success")
        } catch { XCTAssertEqual(error as? OrbiPinError, .transport("offline")) }
        do {
            try await session.replaceAdministrator(link) { _, _ in self.response(admin: false) }
            XCTFail("An unprivileged response cannot replace the current administrator")
        } catch { XCTAssertEqual(error as? OrbiPinError, .invalidResponse) }
        XCTAssertEqual(store.deviceId, "this-device")
        XCTAssertEqual(store.deviceToken, "ordinary-device-token")
        XCTAssertEqual(Array(vault.items.values), [credential])
        XCTAssertNotNil(session.management)
    }

    @MainActor
    func testRecoveryConsumesOnlySetupCodeAndRotatesBothCredentialsAfterSuccess() async throws {
        let store = SharedStore(suiteName: "pairing-\(UUID().uuidString)")
        let vault = MemoryVault()
        let session = DeviceSession(store: store, credentials: vault)
        try session.acceptPairing(response(admin: true), serverURL: base)
        defer { session.disconnect() }
        let link = try XCTUnwrap(PairingLink("orbipin://setup?server=https://server.example.org/base&code=op_setup_recover"))
        var replacement = device(admin: true)
        replacement.id = "recovered-device"
        let recovered = PairResponse(device: replacement, token: "new-device-token", managementToken: "new-proof")
        try await session.replaceAdministrator(link) { client, request in
            XCTAssertNil(client.token)
            XCTAssertEqual(client.baseURL, self.base)
            XCTAssertEqual(request.code, link.code)
            var retired = self.device(admin: true)
            retired.revokedAt = "2026-12-01T00:00:00Z"
            session.handle(.deviceUpdated(retired))
            XCTAssertTrue(session.isPaired)
            return recovered
        }
        XCTAssertEqual(store.deviceId, "recovered-device")
        XCTAssertEqual(store.deviceToken, "new-device-token")
        XCTAssertEqual(Array(vault.items.values), ["new-proof"])
        XCTAssertNotNil(session.management)
        XCTAssertTrue(session.isPaired)
    }
}
