import XCTest
@testable import OrbiPinCore

final class CardTests: XCTestCase {
    private let address = URL(string: "https://pair.example.org/base")!

    private func sample(id: String = "widget-1", card: String? = "one", version: Int = 1, widget: Bool = true) -> Surface {
        var item = Surface(
            id: id, programId: "shared", title: "Content",
            presentations: [widget ? .widget : .liveActivity],
            view: ViewDocument(root: ViewNode(kind: .text(TextNode(text: "Headline")))),
            status: .active, version: version,
            createdAt: "2026-06-12T12:00:00Z", updatedAt: "2026-06-12T12:00:00Z"
        )
        item.cardId = card
        item.cardTitle = "Card title"
        return item
    }

    func testGroupingPreservesActionTargetsAndLegacyWidgetSelections() throws {
        let widget = sample()
        let live = sample(id: "live", widget: false)
        let another = sample(id: "widget-2", card: "two")
        let all = [live, another, widget]
        let cards = Card.group(all)
        XCTAssertEqual(cards.map(\.id), ["one", "two"])
        XCTAssertEqual(cards.first?.primary.id, widget.id)
        XCTAssertEqual(cards.first?.members.count, 2)
        XCTAssertEqual(cards.first?.title, "Card title")
        XCTAssertEqual(Card.resolveWidget(nil, in: all), widget)
        XCTAssertEqual(Card.resolveWidget("one", in: all), widget)
        XCTAssertEqual(Card.resolveWidget(widget.id, in: all), widget)
        XCTAssertNil(Card.resolveWidget("no-longer-present", in: all))
        XCTAssertNil(Card.resolveWidget(nil, in: [live]))
    }

    func testOldCacheDecodesWithoutCardMetadata() throws {
        var old = sample(card: nil)
        old.cardTitle = nil
        let encoded = try JSONEncoder().encode(old)
        let decoded = try JSONDecoder().decode(Surface.self, from: encoded)
        let card = try XCTUnwrap(Card.group([decoded]).first)
        XCTAssertEqual(card.id, old.id)
        XCTAssertEqual(card.title, old.title)
        XCTAssertFalse(card.canManage)
        XCTAssertTrue(decoded.supportsWidget)
    }

    func testPresentationFiltersAndRemoval() throws {
        var item = sample()
        item.presentations = [.widget, .liveActivity]
        item.locations = []
        XCTAssertFalse(item.supportsWidget)
        XCTAssertFalse(item.supportsLiveActivity)
        XCTAssertNil(Card.group([item]).first?.menuItem)
        let appOnly = try XCTUnwrap(Card.group([item]).first)
        XCTAssertEqual(appOnly.changing(.widget, to: true).locations, ["widget"])
        item.locations = ["widget", "live_activity", "menu_bar"]
        XCTAssertEqual(Card.group([item]).first?.menuItem, item)
        item.paused = true
        XCTAssertEqual(Card.group([item]).count, 1)
        XCTAssertNil(Card.resolveWidget("one", in: [item]))
        XCTAssertFalse(item.supportsLiveActivity)
        XCTAssertNil(Card.group([item]).first?.menuItem)
        item.paused = false
        item.programDisabled = true
        XCTAssertTrue(item.isPaused)
        XCTAssertNil(Card.resolveWidget(nil, in: [item]))
        item.removed = true
        XCTAssertTrue(Card.group([item]).isEmpty)
    }

    func testPartialChangesOmitUnchangedPreferences() throws {
        let pause = try JSONSerialization.jsonObject(with: JSONEncoder().encode(CardChange(paused: false)))
        XCTAssertEqual(pause as? [String: Bool], ["paused": false])
        let locations = try JSONSerialization.jsonObject(with: JSONEncoder().encode(CardChange(locations: [])))
        XCTAssertEqual(locations as? [String: [String]], ["locations": []])
        let message = try JSONDecoder().decode(ServerMessage.self, from: Data(#"{"type":"cards.changed"}"#.utf8))
        XCTAssertEqual(message, .cardsChanged)
    }

    func testNewerUpdatesDuringSnapshotWinOverOlderValuesAndAbsences() {
        var state = SurfaceState([sample()])
        state.beginRefresh()
        let updated = sample(version: 2)
        let extra = sample(id: "new", card: "new")
        XCTAssertTrue(state.apply(updated))
        XCTAssertTrue(state.apply(extra))
        state.replace(with: [sample()])
        XCTAssertEqual(state.surfaces, [updated, extra])
        XCTAssertFalse(state.apply(sample()))
        state.beginRefresh()
        state.replace(with: [updated])
        XCTAssertEqual(state.surfaces, [updated])
        XCTAssertFalse(state.apply(extra))
    }

    func testAnEndDuringRefreshCannotBeUndoneByAStaleSnapshot() {
        var state = SurfaceState([sample()])
        state.beginRefresh()
        XCTAssertTrue(state.apply(sample(version: 2), ended: true))
        state.replace(with: [sample()])
        XCTAssertTrue(state.surfaces.isEmpty)
        XCTAssertFalse(state.apply(sample(version: 2)))
        XCTAssertTrue(state.apply(sample(version: 3)))
        XCTAssertFalse(state.apply(sample(version: 2), ended: true))
        XCTAssertEqual(state.surfaces, [sample(version: 3)])
    }

    func testCardPreferencesCanChangeWithoutContentVersion() {
        var state = SurfaceState([sample()])
        var paused = sample()
        paused.paused = true
        state.beginRefresh()
        XCTAssertTrue(state.apply(paused))
        state.replace(with: [sample()])
        XCTAssertEqual(state.surfaces, [paused])
        state.beginRefresh()
        state.replace(with: [sample()])
        XCTAssertEqual(state.surfaces, [sample()])
    }

    func testPairingLinksRejectForeignOrAmbiguousDestinations() throws {
        let valid = "orbipin://pair?server=https%3A%2F%2Fpair.example.org%2Fbase&code=012345"
        let link = try XCTUnwrap(PairingLink(valid))
        XCTAssertEqual(link.server, address)
        XCTAssertEqual(link.code, "012345")
        XCTAssertNil(PairingLink(valid + "&code=987654"))
        XCTAssertNil(PairingLink("orbipin://pair?server=file:///tmp&code=123456"))
        XCTAssertNil(PairingLink("orbipin://pair?server=https://user:password@site.example&code=123456"))
        XCTAssertNil(PairingLink("orbipin://pair?server=https://site.example&code=12345"))
        XCTAssertNil(PairingLink("https://pair?server=https://site.example&code=123456"))
        XCTAssertFalse(PairingLink.validCode("１２３４５６"))
    }

    func testSocketUsesBearerHeaderAndPreservesBasePath() throws {
        let client = OrbiPinClient(baseURL: address, token: "device")
        let request = try client.socketRequest()
        XCTAssertEqual(request.url?.absoluteString, "wss://pair.example.org/base/api/v1/ws")
        XCTAssertEqual(request.value(forHTTPHeaderField: "Authorization"), "Bearer device")
    }

    func testCompactLayoutUsesSingleSymbolAndLiveMetricAndKeepsAction() throws {
        let button = ButtonNode(label: "Update", actionId: "refresh", params: ["key": "value"])
        let document = ViewDocument(root: ViewNode(kind: .vstack(VStackNode(children: [
            ViewNode(kind: .text(TextNode(text: String(repeating: "Long text", count: 40)))),
            ViewNode(kind: .symbol(SymbolNode(name: "flag"))),
            ViewNode(kind: .timer(TimerNode(target: "2030-01-01T00:00:00Z"))),
            ViewNode(kind: .button(button))
        ]))))
        guard case .symbol(let symbol) = document.compactNode(for: .islandMinimal)?.kind else {
            return XCTFail("Minimal mode must not return a full stack")
        }
        XCTAssertEqual(symbol.name, "flag")
        guard case .timer = document.compactNode(for: .islandCompactTrailing)?.kind else {
            return XCTFail("Keep the live timer in the trailing slot")
        }
        let summary = CompactLayout(document.root).summary(title: "Card", includeControl: true)
        XCTAssertEqual(summary.kind.children.last?.kind, .button(button))
        var explicit = document
        let text = ViewNode(kind: .text(TextNode(text: "Explicit")))
        explicit.variants = ViewVariants(islandCompactLeading: text)
        XCTAssertEqual(explicit.compactNode(for: .islandCompactLeading), text)
        XCTAssertNil(explicit.compactNode(for: .islandCompactTrailing))
    }

    func testViewRejectsRootConditionsEvenWhenTrue() {
        let root = #"{"version":2,"data":{"visible":true},"root":{"type":"text","text":"x","when":{"ref":"visible"}}}"#
        let variant = #"{"version":2,"data":{"visible":true},"root":{"type":"text","text":"x"},"variants":{"widgetSmall":{"type":"text","text":"x","when":{"ref":"visible"}}}}"#
        for document in [root, variant] {
            XCTAssertThrowsError(try JSONDecoder().decode(ViewDocument.self, from: Data(document.utf8)))
        }
    }

    @MainActor
    func testOtherDeviceUpdatesCannotReplaceOrRevokeTheCurrentPairing() async {
        let store = pairedStore()
        defer { store.clearAll() }
        let other = Device(id: "other", name: "Another device", platform: "ios", revokedAt: "2026-06-12T12:00:00Z")
        let session = DeviceSession(store: store) { _ in ActiveSurface(device: other, surfaces: []) }
        session.handle(.deviceUpdated(other))
        XCTAssertTrue(session.isPaired)
        XCTAssertNil(session.device)
        await session.refresh()
        XCTAssertTrue(session.syncFailed)
        XCTAssertTrue(session.isPaired)
        session.handle(.deviceUpdated(Device(id: "local", name: "This device", platform: "ios", revokedAt: "2026-06-12T12:00:00Z")))
        XCTAssertFalse(session.isPaired)
        XCTAssertFalse(store.isPaired)
    }

    @MainActor
    func testOldSnapshotAfterDisconnectCannotPublishOrRefillTheCache() async {
        let store = pairedStore()
        defer { store.clearAll() }
        var pending: CheckedContinuation<ActiveSurface, Never>?
        let session = DeviceSession(store: store) { _ in
            await withCheckedContinuation { pending = $0 }
        }
        let task = Task { await session.refresh() }
        while pending == nil { await Task.yield() }
        session.disconnect()
        pending?.resume(returning: ActiveSurface(
            device: Device(id: "local", name: "This device", platform: "ios"), surfaces: [sample()]
        ))
        await task.value
        XCTAssertTrue(session.surfaces.isEmpty)
        XCTAssertTrue(store.loadSurfaces().isEmpty)
        XCTAssertNil(session.device)
        XCTAssertNil(session.lastSyncAt)
    }

    func testReplacingPairingDropsPriorCacheAndPushRegistration() {
        let store = pairedStore()
        defer { store.clearAll() }
        store.saveSurfaces([sample()])
        store.uploadedAppPushToken = "previous"
        store.savePairing(serverURL: address, token: "replacement", deviceId: "different")
        XCTAssertTrue(store.isPaired)
        XCTAssertTrue(store.loadSurfaces().isEmpty)
        XCTAssertNil(store.uploadedAppPushToken)
        store.deviceId = nil
        XCTAssertFalse(store.isPaired)
    }

    func testConfirmedPreferencesAffectEveryVariantDespiteOldInFlightSnapshot() {
        let items = [sample(), sample(id: "live", widget: false)]
        var state = SurfaceState(items)
        state.beginRefresh()
        state.applyConfirmedChange(to: "one", change: CardChange(paused: true, locations: []))
        state.replace(with: items)
        XCTAssertEqual(state.surfaces.count, 2)
        XCTAssertTrue(state.surfaces.allSatisfy { $0.isPaused && $0.locations == [] })
        state.beginRefresh()
        state.applyConfirmedChange(to: "one", change: nil)
        state.replace(with: items)
        XCTAssertTrue(state.surfaces.isEmpty)
    }

    func testDuplicateHeadingIsRemovedOnlyFromAppPreview() throws {
        var item = sample()
        let action = ViewNode(kind: .button(ButtonNode(label: "Refresh", actionId: "update")))
        item.view = ViewDocument(root: ViewNode(kind: .vstack(VStackNode(children: [
            ViewNode(kind: .text(TextNode(text: "Card title"))), action
        ]))))
        let card = try XCTUnwrap(Card.group([item]).first)
        XCTAssertEqual(card.appNode.kind.children, [action])
        XCTAssertEqual(card.primary.view.root.kind.children.count, 2)
    }

    func testActivityTokensAreRegisteredOncePerActivityAndRetriedAfterFailure() {
        var registration = ActivityRegistrations()
        XCTAssertTrue(registration.claim("activity-1", token: "initial"))
        XCTAssertFalse(registration.claim("activity-1", token: "initial"))
        XCTAssertTrue(registration.claim("activity-1", token: "rotated"))
        registration.release("activity-1", failedToken: "initial")
        XCTAssertFalse(registration.claim("activity-1", token: "rotated"))
        registration.release("activity-1", failedToken: "rotated")
        XCTAssertTrue(registration.claim("activity-1", token: "rotated"))
        XCTAssertTrue(registration.claim("activity-2", token: "rotated"))
    }

    func testLiveCardsPrecedeOrdinaryCardsWithoutReorderingEveryUpdate() {
        let regular = sample(id: "regular", card: "a")
        var live = sample(id: "live", card: "z", widget: false)
        XCTAssertEqual(Card.group([regular, live]).map(\.id), ["z", "a"])
        live.version += 1
        live.updatedAt = "2026-06-12T14:00:00Z"
        XCTAssertEqual(Card.group([live, regular]).map(\.id), ["z", "a"])
    }

    @MainActor
    func testUnauthorizedStateAfterSocketLossClearsTheDeviceAndCache() async {
        let store = pairedStore()
        store.saveSurfaces([sample()])
        let session = DeviceSession(store: store) { _ in
            throw OrbiPinError.server(status: 401, code: "unauthorized", message: "Revoked")
        }
        var revoked = false
        session.onRevoked = { revoked = true }
        await session.refresh()
        XCTAssertTrue(revoked)
        XCTAssertFalse(store.isPaired)
        XCTAssertTrue(store.loadSurfaces().isEmpty)
        XCTAssertTrue(session.surfaces.isEmpty)
    }

    private func pairedStore() -> SharedStore {
        let store = SharedStore(suiteName: "test.orbipin.\(UUID().uuidString)")
        store.savePairing(serverURL: address, token: "token", deviceId: "local")
        return store
    }
}
