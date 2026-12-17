import XCTest
@testable import OrbiPinCore

final class OrbiPinCoreTests: XCTestCase {

    // MARK: - Sample fixture

    private struct SampleFixture: Decodable {
        let key: String?
        let title: String
        let presentations: [Presentation]
        let view: ViewDocument
    }

    func testDecodeSampleSurfaceFixture() throws {
        let url = try XCTUnwrap(
            Bundle(for: OrbiPinCoreTests.self).url(forResource: "sample-surface", withExtension: "json"),
            "sample-surface.json fixture missing from test bundle"
        )
        let data = try Data(contentsOf: url)
        let fixture = try JSONDecoder().decode(SampleFixture.self, from: data)

        XCTAssertEqual(fixture.key, "ai-class-next")
        XCTAssertEqual(fixture.title, "人工智能技术基础")
        XCTAssertEqual(fixture.presentations, [.widget, .liveActivity])
        XCTAssertEqual(fixture.view.version, 1)

        guard case .stack(let root) = fixture.view.root else {
            return XCTFail("root should be a stack")
        }
        XCTAssertEqual(root.resolvedDirection, .vertical)
        XCTAssertEqual(root.resolvedGap, 8)
        XCTAssertEqual(root.children.count, 4)

        // First row: symbol, text, spacer, badge
        guard case .stack(let row) = root.children[0] else {
            return XCTFail("first child should be a horizontal stack")
        }
        XCTAssertEqual(row.resolvedDirection, .horizontal)
        XCTAssertEqual(row.resolvedAlign, .center)
        XCTAssertEqual(row.children.count, 4)

        // Timer node target parses RFC 3339 with offset.
        guard case .stack(let timerRow) = root.children[1],
              case .timer(let timer) = timerRow.children[1]
        else {
            return XCTFail("expected timer node")
        }
        XCTAssertNotNil(timer.targetDate)
        XCTAssertEqual(timer.resolvedDirection, .down)
        XCTAssertEqual(timer.resolvedStyle, .title)

        // Variant resolution and root fallback.
        guard case .stack(let small) = fixture.view.node(for: .widgetSmall) else {
            return XCTFail("widgetSmall variant should be a stack")
        }
        XCTAssertEqual(small.children.count, 3)
        XCTAssertEqual(fixture.view.node(for: .lockScreen), fixture.view.root)
        XCTAssertEqual(fixture.view.node(for: .menuBar), fixture.view.variants?.menuBar)
    }

    // MARK: - Round trip

    func testViewDocumentRoundTripAllNodeTypes() throws {
        let children: [ViewNode] = [
            .text(TextNode(text: "Title", style: .title, weight: .semibold, color: .brand, align: .center, maxLines: 2)),
            .symbol(SymbolNode(name: "graduationcap.fill", size: .small, color: .muted)),
            .spacer,
            .divider,
            .timer(TimerNode(target: "2026-12-17T14:00:00+08:00", direction: .down, style: .title, weight: .medium, color: .text)),
            .progress(ProgressNode(value: 0.35, color: .brand)),
            .gauge(GaugeNode(value: 0.5, style: .circular, color: .success)),
            .badge(BadgeNode(text: "A302", tone: .brand)),
            .button(ButtonNode(label: "我到了", actionId: "mark-arrived", params: ["room": "A302"], style: .primary, symbol: "checkmark", disabled: false)),
            .toggle(ToggleNode(label: "通知", isOn: true, actionId: "toggle-notify", params: ["scope": "class"], symbol: "bell")),
            .link(LinkNode(label: "详情", url: "orbipin://surface/ai-class-next", symbol: "arrow.up.right"))
        ]
        let variants = ViewVariants(
            widgetSmall: .stack(StackNode(direction: .vertical, gap: 4, align: .leading, children: [.badge(BadgeNode(text: "A302"))])),
            widgetMedium: .text(TextNode(text: "medium")),
            widgetLarge: .text(TextNode(text: "large")),
            widgetExtraLarge: .text(TextNode(text: "extraLarge")),
            lockScreen: .stack(StackNode(children: [.divider])),
            islandMinimal: .symbol(SymbolNode(name: "graduationcap.fill")),
            islandCompact: .stack(StackNode(direction: .horizontal, gap: 4, align: .center, children: [.text(TextNode(text: "A302"))])),
            islandExpanded: .stack(StackNode(children: [.progress(ProgressNode(value: 0.1))])),
            menuBar: .text(TextNode(text: "A302", style: .caption))
        )
        let document = ViewDocument(
            version: 1,
            root: .stack(StackNode(direction: .vertical, gap: 8, align: .leading, children: children)),
            variants: variants
        )

        let encoder = JSONEncoder()
        encoder.outputFormatting = [.sortedKeys]
        let data = try encoder.encode(document)

        // Ensure discriminator keys are present.
        let jsonObject = try XCTUnwrap(JSONSerialization.jsonObject(with: data) as? [String: Any])
        let root = try XCTUnwrap(jsonObject["root"] as? [String: Any])
        XCTAssertEqual(root["type"] as? String, "stack")
        let rootChildren = try XCTUnwrap(root["children"] as? [[String: Any]])
        let types = rootChildren.compactMap { $0["type"] as? String }
        XCTAssertEqual(types, [
            "text", "symbol", "spacer", "divider", "timer", "progress",
            "gauge", "badge", "button", "toggle", "link"
        ])

        let decoded = try JSONDecoder().decode(ViewDocument.self, from: data)
        XCTAssertEqual(decoded, document)

        // Button params and round-tripped defaults survive.
        guard case .stack(let decodedRoot) = decoded.root,
              case .button(let button) = decodedRoot.children[8]
        else {
            return XCTFail("expected button node")
        }
        XCTAssertEqual(button.params, ["room": "A302"])
        XCTAssertEqual(button.resolvedStyle, .primary)

        // Variant encode uses object keys, not an array.
        let variantsObject = try XCTUnwrap(jsonObject["variants"] as? [String: Any])
        XCTAssertEqual(variantsObject.count, 9)
        XCTAssertNotNil(variantsObject["islandCompact"])
    }

    func testViewDocumentRejectsUnsupportedTypeAndEnum() {
        let unknownType = Data(#"{"version":1,"root":{"type":"script","code":"x"}}"#.utf8)
        XCTAssertThrowsError(try JSONDecoder().decode(ViewDocument.self, from: unknownType))

        let badEnum = Data(#"{"version":1,"root":{"type":"text","text":"x","color":"magenta"}}"#.utf8)
        XCTAssertThrowsError(try JSONDecoder().decode(ViewDocument.self, from: badEnum))

        let missingChildren = Data(#"{"version":1,"root":{"type":"stack"}}"#.utf8)
        XCTAssertThrowsError(try JSONDecoder().decode(ViewDocument.self, from: missingChildren))
    }

    func testLockScreenFilteredViewSubsetDecodes() throws {
        // Server filters content-state.view for Live Activities to root + lockScreen/island variants.
        let json = """
        {
          "version": 1,
          "root": { "type": "text", "text": "Root" },
          "variants": {
            "lockScreen": { "type": "text", "text": "Lock" },
            "islandMinimal": { "type": "symbol", "name": "graduationcap.fill" },
            "islandCompact": { "type": "stack", "direction": "horizontal", "gap": 4, "children": [
              { "type": "symbol", "name": "graduationcap.fill" },
              { "type": "text", "text": "A302", "style": "body", "weight": "semibold" }
            ] },
            "islandExpanded": { "type": "text", "text": "Expanded" }
          }
        }
        """
        let document = try JSONDecoder().decode(ViewDocument.self, from: Data(json.utf8))
        XCTAssertEqual(document.variants?.widgetSmall, nil)
        XCTAssertEqual(document.node(for: .lockScreen), .text(TextNode(text: "Lock")))
        XCTAssertEqual(document.node(for: .islandExpanded), .text(TextNode(text: "Expanded")))
        XCTAssertEqual(document.node(for: .widgetSmall), .text(TextNode(text: "Root")))
    }

    // MARK: - Live Activity content state

    #if os(iOS)
    func testContentStateJSONKeysAreExact() throws {
        let document = ViewDocument(
            version: 1,
            root: .text(TextNode(text: "Hello", style: .body)),
            variants: ViewVariants(lockScreen: .text(TextNode(text: "Lock")))
        )
        let state = OrbiPinActivityAttributes.ContentState(
            surfaceId: "srf_abc",
            version: 3,
            title: "人工智能技术基础",
            view: document,
            updatedAt: "2026-12-17T06:10:00Z"
        )

        // Default encoder, no custom strategies (matches server APNs content-state).
        let data = try JSONEncoder().encode(state)
        let object = try XCTUnwrap(JSONSerialization.jsonObject(with: data) as? [String: Any])
        XCTAssertEqual(Set(object.keys), ["surfaceId", "version", "title", "view", "updatedAt"])
        XCTAssertEqual(object["surfaceId"] as? String, "srf_abc")
        XCTAssertEqual(object["version"] as? Int, 3)
        XCTAssertEqual(object["title"] as? String, "人工智能技术基础")
        XCTAssertEqual(object["updatedAt"] as? String, "2026-12-17T06:10:00Z")
        XCTAssertTrue(object["view"] is [String: Any])

        // Attributes encode with only surfaceId.
        let attributesData = try JSONEncoder().encode(OrbiPinActivityAttributes(surfaceId: "srf_abc"))
        let attributesObject = try XCTUnwrap(JSONSerialization.jsonObject(with: attributesData) as? [String: Any])
        XCTAssertEqual(Set(attributesObject.keys), ["surfaceId"])

        // Decoding a server-shaped content-state.
        let serverJSON = """
        {
          "surfaceId": "srf_abc",
          "version": 3,
          "title": "人工智能技术基础",
          "view": { "version": 1, "root": { "type": "text", "text": "Hello", "style": "body" }, "variants": { "lockScreen": { "type": "text", "text": "Lock" } } },
          "updatedAt": "2026-12-17T06:10:00Z"
        }
        """
        let decoded = try JSONDecoder().decode(OrbiPinActivityAttributes.ContentState.self, from: Data(serverJSON.utf8))
        XCTAssertEqual(decoded, state)
    }
    #endif

    // MARK: - Client request building

    func testNormalizeBaseURL() {
        XCTAssertEqual(OrbiPinClient.normalizeBaseURL("https://orbipin.example.com/")?.absoluteString, "https://orbipin.example.com")
        XCTAssertEqual(OrbiPinClient.normalizeBaseURL("  orbipin.example.com//  ")?.absoluteString, "https://orbipin.example.com")
        XCTAssertEqual(OrbiPinClient.normalizeBaseURL("http://192.168.1.5:8080")?.absoluteString, "http://192.168.1.5:8080")
        XCTAssertNil(OrbiPinClient.normalizeBaseURL("   "))
        XCTAssertNil(OrbiPinClient.normalizeBaseURL("ftp://example.com"))
    }

    func testEndpointAndWebSocketURL() {
        let base = URL(string: "https://example.com/orbipin/")!
        XCTAssertEqual(
            OrbiPinClient.endpoint(baseURL: base, path: "/api/v1/actions")?.absoluteString,
            "https://example.com/orbipin/api/v1/actions"
        )
        XCTAssertEqual(
            OrbiPinClient.webSocketURL(baseURL: base, token: "op_dev_abc")?.absoluteString,
            "wss://example.com/orbipin/api/v1/ws?token=op_dev_abc"
        )
        XCTAssertEqual(
            OrbiPinClient.webSocketURL(baseURL: URL(string: "http://192.168.1.5:8080")!, token: "t")?.absoluteString,
            "ws://192.168.1.5:8080/api/v1/ws?token=t"
        )
    }

    func testMakeActionRequestBodyAndHeaders() throws {
        let base = URL(string: "https://example.com")!
        let request = try OrbiPinClient.makeActionRequest(
            baseURL: base,
            token: "op_dev_test",
            surfaceId: "srf_1",
            actionId: "mark-arrived",
            payload: ActionPayload.encode(["room": "A302", "seat": "3"]),
            requestId: "req_1"
        )
        XCTAssertEqual(request.url?.absoluteString, "https://example.com/api/v1/actions")
        XCTAssertEqual(request.httpMethod, "POST")
        XCTAssertEqual(request.value(forHTTPHeaderField: "Authorization"), "Bearer op_dev_test")
        XCTAssertEqual(request.value(forHTTPHeaderField: "Content-Type"), "application/json; charset=utf-8")

        let body = try XCTUnwrap(request.httpBody)
        let action = try JSONDecoder().decode(ActionRequest.self, from: body)
        XCTAssertEqual(action.surfaceId, "srf_1")
        XCTAssertEqual(action.actionId, "mark-arrived")
        XCTAssertEqual(action.params, ["room": "A302", "seat": "3"])
        XCTAssertEqual(action.requestId, "req_1")

        // Without params the payload is still valid JSON without params/requestId keys.
        let bare = try OrbiPinClient.makeActionRequest(
            baseURL: base,
            token: "op_dev_test",
            surfaceId: "srf_1",
            actionId: "toggle",
            payload: "{}",
            requestId: nil
        )
        let bareObject = try XCTUnwrap(
            JSONSerialization.jsonObject(with: try XCTUnwrap(bare.httpBody)) as? [String: Any]
        )
        XCTAssertEqual(Set(bareObject.keys), ["surfaceId", "actionId"])
    }

    func testActionPayloadRoundTrip() {
        XCTAssertEqual(ActionPayload.encode(nil), "{}")
        XCTAssertEqual(ActionPayload.encode([:]), "{}")
        XCTAssertEqual(ActionPayload.encode(["b": "2", "a": "1"]), #"{"a":"1","b":"2"}"#)
        XCTAssertEqual(ActionPayload.decode(#"{"a":"1","b":"2"}"#), ["a": "1", "b": "2"])
        XCTAssertNil(ActionPayload.decode(""))
        XCTAssertNil(ActionPayload.decode("{}"))
        XCTAssertNil(ActionPayload.decode("not-json"))
    }

    func testPairRequestEncodingUsesCamelCaseKeys() throws {
        let request = PairRequest(
            code: "123456",
            name: "iPhone",
            platform: "ios",
            model: "iPhone",
            osVersion: "26.0",
            capabilities: DeviceCapabilities(widgets: true, liveActivities: true, dynamicIsland: true, lockScreen: true, menuBar: false)
        )
        let data = try JSONEncoder().encode(request)
        let object = try XCTUnwrap(JSONSerialization.jsonObject(with: data) as? [String: Any])
        XCTAssertEqual(object["code"] as? String, "123456")
        XCTAssertEqual(object["osVersion"] as? String, "26.0")
        let capabilities = try XCTUnwrap(object["capabilities"] as? [String: Any])
        XCTAssertEqual(capabilities["liveActivities"] as? Bool, true)
    }

    func testSharedStoreCacheAndPendingPushTokens() {
        let suite = "orbipin.tests.\(UUID().uuidString)"
        let defaults = UserDefaults(suiteName: suite)!
        defer { defaults.removePersistentDomain(forName: suite) }
        let store = SharedStore(defaults: defaults)

        XCTAssertFalse(store.isPaired)
        let surface = Surface(
            id: "srf_1",
            title: "Test",
            presentations: [.widget],
            view: ViewDocument(root: .text(TextNode(text: "Hi"))),
            status: .active,
            version: 1,
            createdAt: "2026-12-17T06:00:00Z",
            updatedAt: "2026-12-17T06:00:00Z"
        )
        store.upsertSurface(surface)
        XCTAssertEqual(store.activeSurfaces().map(\.id), ["srf_1"])
        store.removeSurface(id: "srf_1")
        XCTAssertTrue(store.loadSurfaces().isEmpty)

        store.widgetPushToken = "abcdef"
        XCTAssertEqual(store.pendingWidgetPushToken(), "abcdef")
        store.uploadedWidgetPushToken = "abcdef"
        XCTAssertNil(store.pendingWidgetPushToken())
    }
}
