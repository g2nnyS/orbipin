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
        XCTAssertEqual(fixture.view.version, 2)

        guard case .vstack(let root) = fixture.view.root.kind else {
            return XCTFail("root should be a vstack")
        }
        XCTAssertEqual(root.resolvedGap, 8)
        // The conditional location note is hidden (showLocationChange = false).
        XCTAssertEqual(root.children.count, 5)

        // Header row: symbol, bound text, spacer, badge.
        guard case .hstack(let header) = root.children[0].kind else {
            return XCTFail("first child should be an hstack")
        }
        XCTAssertEqual(header.resolvedAlign, .center)
        XCTAssertEqual(header.children.count, 4)
        guard case .text(let headerText) = header.children[1].kind else {
            return XCTFail("expected bound header text")
        }
        XCTAssertEqual(headerText.text, "人工智能技术基础")
        guard case .badge(let location) = header.children[3].kind else {
            return XCTFail("expected location badge")
        }
        XCTAssertEqual(location.text, "A302")

        // Timer row: label, timer, spacer, bound date.
        guard case .hstack(let timerRow) = root.children[1].kind,
              case .timer(let timer) = timerRow.children[1].kind
        else {
            return XCTFail("expected timer node")
        }
        XCTAssertNotNil(timer.targetDate)
        XCTAssertEqual(timer.resolvedDirection, .down)
        XCTAssertEqual(timer.resolvedStyle, .title)
        XCTAssertEqual(timer.weight, .semibold)
        XCTAssertEqual(timer.design, .rounded)
        guard case .date(let dateNode) = timerRow.children[3].kind else {
            return XCTFail("expected date node")
        }
        XCTAssertEqual(dateNode.resolvedFormat, .time)
        XCTAssertNotNil(dateNode.dateValue)

        // Progress and sparkline use values bound from data.
        guard case .progress(let progress) = root.children[2].kind else {
            return XCTFail("expected progress node")
        }
        XCTAssertEqual(progress.value, 0.35, accuracy: 0.0001)
        guard case .sparkline(let sparkline) = root.children[3].kind else {
            return XCTFail("expected sparkline node")
        }
        XCTAssertEqual(sparkline.values.count, 7)
        XCTAssertEqual(sparkline.resolvedStyle, .line)

        // Arrived = false keeps the button and drops the arrived badge.
        guard case .hstack(let actions) = root.children[4].kind else {
            return XCTFail("expected action row")
        }
        let kinds = actions.children.map { child -> String in
            switch child.kind {
            case .button: return "button"
            case .badge: return "badge"
            case .spacer: return "spacer"
            case .link: return "link"
            default: return "other"
            }
        }
        XCTAssertEqual(kinds, ["button", "spacer", "link"])
        guard case .button(let button) = actions.children[0].kind else {
            return XCTFail("expected arrive button")
        }
        XCTAssertEqual(button.actionId, "mark-arrived")

        // Independent per-surface variants.
        guard case .vstack(let small) = fixture.view.node(for: .widgetSmall)?.kind else {
            return XCTFail("widgetSmall variant should be a vstack")
        }
        XCTAssertEqual(small.children.count, 3)
        guard case .hstack(let smallTimerRow) = small.children[2].kind,
              case .shape(let dot) = smallTimerRow.children[0].kind
        else {
            return XCTFail("widgetSmall should contain a dot shape and timer")
        }
        XCTAssertEqual(dot.resolvedKind, .circle)
        XCTAssertEqual(smallTimerRow.children[0].common.frame?.width, .points(8))
        XCTAssertEqual(smallTimerRow.children[0].common.frame?.height, .points(8))

        guard case .gauge(let circularGauge) = fixture.view.node(for: .lockScreenCircular)?.kind else {
            return XCTFail("lockScreenCircular variant should be a gauge")
        }
        XCTAssertEqual(circularGauge.value, 0.35, accuracy: 0.0001)
        XCTAssertEqual(fixture.view.node(for: .lockScreenRectangular)?.kind.isVStack, true)

        guard case .symbol = fixture.view.node(for: .islandMinimal)?.kind else {
            return XCTFail("islandMinimal variant should be a symbol")
        }
        guard case .symbol = fixture.view.node(for: .islandCompactLeading)?.kind else {
            return XCTFail("islandCompactLeading should exist")
        }
        guard case .timer = fixture.view.node(for: .islandCompactTrailing)?.kind else {
            return XCTFail("islandCompactTrailing should be a timer")
        }
        guard case .hstack(let expandedLeading) = fixture.view.node(for: .islandExpandedLeading)?.kind else {
            return XCTFail("islandExpandedLeading should exist")
        }
        XCTAssertEqual(expandedLeading.children.count, 2)
        guard case .date = fixture.view.node(for: .islandExpandedTrailing)?.kind else {
            return XCTFail("islandExpandedTrailing should be a date")
        }
        guard case .hstack(let expandedBottom) = fixture.view.node(for: .islandExpandedBottom)?.kind else {
            return XCTFail("islandExpandedBottom should exist")
        }
        // 距上课, timer, spacer, button (arrived = false drops the badge)
        XCTAssertEqual(expandedBottom.children.count, 4)

        guard case .hstack(let menuBar) = fixture.view.node(for: .menuBar)?.kind else {
            return XCTFail("menuBar variant should be an hstack")
        }
        XCTAssertEqual(menuBar.children.count, 2)
    }

    // MARK: - Data binding & conditions

    func testDataBindingConditionResolutionAndMissingRef() throws {
        let json = """
        {
          "version": 2,
          "data": {
            "title": "Hello",
            "progress": 0.5,
            "tone": "success",
            "trend": [1, 2, 3],
            "room": "A302",
            "flag": true,
            "count": 3
          },
          "root": {
            "type": "vstack",
            "children": [
              { "type": "text", "text": { "$ref": "title" }, "color": { "$ref": "tone" } },
              { "type": "progress", "value": { "$ref": "progress" } },
              { "type": "sparkline", "values": { "$ref": "trend" }, "frame": { "width": "fill", "height": 32 } },
              { "type": "button", "label": "Go", "actionId": "go", "params": { "room": { "$ref": "room" } }, "disabled": { "$ref": "flag" } },
              { "type": "badge", "text": "always" },
              { "type": "text", "text": "hidden", "when": { "ref": "flag", "op": "eq", "value": false } },
              { "type": "text", "text": "shown", "when": { "all": [{ "ref": "count", "op": "gte", "value": 3 }, { "not": { "ref": "missing" } }] } }
            ]
          }
        }
        """
        let document = try JSONDecoder().decode(ViewDocument.self, from: Data(json.utf8))
        guard case .vstack(let root) = document.root.kind else { return XCTFail("root vstack expected") }
        XCTAssertEqual(root.children.count, 6)
        guard case .text(let text) = root.children[0].kind else { return XCTFail("text expected") }
        XCTAssertEqual(text.text, "Hello")
        XCTAssertEqual(text.resolvedColor, .success)
        guard case .progress(let progress) = root.children[1].kind else { return XCTFail("progress expected") }
        XCTAssertEqual(progress.value, 0.5, accuracy: 0.0001)
        guard case .sparkline(let sparkline) = root.children[2].kind else { return XCTFail("sparkline expected") }
        XCTAssertEqual(sparkline.values, [1, 2, 3])
        guard case .button(let button) = root.children[3].kind else { return XCTFail("button expected") }
        XCTAssertEqual(button.params, ["room": "A302"])
        XCTAssertEqual(button.disabled, true)
        guard case .text(let shown) = root.children[5].kind else { return XCTFail("conditionally shown text expected") }
        XCTAssertEqual(shown.text, "shown")

        let missingRef = Data(#"{"version":2,"root":{"type":"text","text":{"$ref":"nope"}}}"#.utf8)
        XCTAssertThrowsError(try JSONDecoder().decode(ViewDocument.self, from: missingRef))

        let hiddenRoot = Data(#"{"version":2,"data":{"on":false},"root":{"type":"vstack","children":[{"type":"text","text":"x","when":{"ref":"on"}}]}}"#.utf8)
        let hiddenDoc = try JSONDecoder().decode(ViewDocument.self, from: hiddenRoot)
        guard case .vstack(let emptyRoot) = hiddenDoc.root.kind else { return XCTFail("vstack expected") }
        XCTAssertTrue(emptyRoot.children.isEmpty)
    }

    func testVariantFallbackRules() throws {
        let lock = ViewNode(kind: .text(TextNode(text: "Lock")))
        let minimal = ViewNode(kind: .symbol(SymbolNode(name: "graduationcap.fill")))
        let document = ViewDocument(
            root: ViewNode(kind: .text(TextNode(text: "Root"))),
            variants: ViewVariants(lockScreen: lock, islandMinimal: minimal)
        )
        // Compact leading falls back to islandMinimal, trailing is omitted.
        XCTAssertEqual(document.node(for: .islandCompactLeading), minimal)
        XCTAssertNil(document.node(for: .islandCompactTrailing))
        // No expanded regions defined: bottom falls back to lockScreen, others nil.
        XCTAssertEqual(document.node(for: .islandExpandedBottom), lock)
        XCTAssertNil(document.node(for: .islandExpandedLeading))
        XCTAssertNil(document.node(for: .islandExpandedCenter))
        // Widget variants and lock screen widget variants fall back to root.
        XCTAssertEqual(document.node(for: .widgetSmall), document.root)
        XCTAssertEqual(document.node(for: .lockScreenInline), document.root)
        XCTAssertEqual(document.node(for: .menuBar), document.root)

        // Once any expanded region exists, other regions are omitted instead of falling back.
        let custom = ViewNode(kind: .text(TextNode(text: "Custom")))
        let withRegion = ViewDocument(
            root: document.root,
            variants: ViewVariants(lockScreen: lock, islandExpandedCenter: custom)
        )
        XCTAssertEqual(withRegion.node(for: .islandExpandedCenter), custom)
        XCTAssertNil(withRegion.node(for: .islandExpandedBottom))
        XCTAssertNil(withRegion.node(for: .islandExpandedLeading))
    }

    // MARK: - Round trip

    func testViewDocumentRoundTripAllNodeTypes() throws {
        let frame = FrameSpec(width: .points(32), height: .points(32))
        let fillFrame = FrameSpec(width: .fill, height: .points(28), maxWidth: 200)
        let children: [ViewNode] = [
            ViewNode(kind: .hstack(HStackNode(gap: 8, align: .center, children: [
                ViewNode(kind: .text(TextNode(text: "Title", style: .headline, weight: .semibold, design: .rounded, color: .brand, align: .center, maxLines: 2))),
                ViewNode(kind: .symbol(SymbolNode(name: "graduationcap.fill", size: .small, weight: .medium, color: .muted))),
            ]))),
            ViewNode(kind: .vstack(VStackNode(gap: 4, align: .leading, children: [ViewNode(kind: .spacer(SpacerNode(minLength: 4)))])), padding: 8),
            ViewNode(kind: .zstack(ZStackNode(align: .bottomTrailing, children: [
                ViewNode(kind: .shape(ShapeNode(kind: .roundedRectangle, color: .brand, opacity: 0.1, cornerRadius: .medium)), frame: fillFrame),
            ]))),
            ViewNode(kind: .grid(GridNode(columns: 2, gap: 8, align: .center, children: [
                ViewNode(kind: .badge(BadgeNode(text: "A302", tone: .brand))),
                ViewNode(kind: .divider),
            ]))),
            ViewNode(kind: .image(ImageNode(source: .url("https://example.com/a.png"), fit: .fill, cornerRadius: .medium, alt: "Alt")), frame: frame),
            ViewNode(kind: .timer(TimerNode(target: "2026-12-17T14:00:00+08:00", direction: .down, style: .title, weight: .bold, design: .monospaced, color: .accent))),
            ViewNode(kind: .date(DateNode(date: "2026-12-17T14:00:00+08:00", format: .relative, style: .callout, weight: .regular, design: .serif, color: .success))),
            ViewNode(kind: .progress(ProgressNode(value: 0.35, color: .brand))),
            ViewNode(kind: .gauge(GaugeNode(value: 0.5, style: .circular, color: .warning))),
            ViewNode(kind: .sparkline(SparklineNode(values: [0.1, 0.4, 0.2], style: .bar, color: .accent)), frame: fillFrame),
            ViewNode(kind: .button(ButtonNode(label: "我到了", actionId: "mark-arrived", params: ["room": "A302"], style: .primary, symbol: "checkmark", disabled: false))),
            ViewNode(kind: .toggle(ToggleNode(label: "通知", isOn: true, actionId: "toggle-notify", params: ["scope": "class"], symbol: "bell"))),
            ViewNode(kind: .link(LinkNode(label: "详情", url: "orbipin://surface/ai-class-next", symbol: "arrow.up.right"))),
        ]
        var variants = ViewVariants()
        variants.widgetSmall = ViewNode(kind: .vstack(VStackNode(children: [ViewNode(kind: .badge(BadgeNode(text: "A302")))])))
        variants.widgetMedium = ViewNode(kind: .text(TextNode(text: "medium")))
        variants.widgetLarge = ViewNode(kind: .text(TextNode(text: "large")))
        variants.widgetExtraLarge = ViewNode(kind: .text(TextNode(text: "extraLarge")))
        variants.lockScreen = ViewNode(kind: .vstack(VStackNode(children: [ViewNode(kind: .divider)])))
        variants.lockScreenCircular = ViewNode(kind: .gauge(GaugeNode(value: 0.2)))
        variants.lockScreenRectangular = ViewNode(kind: .text(TextNode(text: "rect")))
        variants.lockScreenInline = ViewNode(kind: .text(TextNode(text: "inline")))
        variants.islandMinimal = ViewNode(kind: .symbol(SymbolNode(name: "graduationcap.fill")))
        variants.islandCompactLeading = ViewNode(kind: .symbol(SymbolNode(name: "graduationcap.fill")))
        variants.islandCompactTrailing = ViewNode(kind: .text(TextNode(text: "00:10")))
        variants.islandExpandedLeading = ViewNode(kind: .text(TextNode(text: "lead")))
        variants.islandExpandedTrailing = ViewNode(kind: .date(DateNode(date: "2026-12-17T14:00:00Z")))
        variants.islandExpandedCenter = ViewNode(kind: .text(TextNode(text: "center")))
        variants.islandExpandedBottom = ViewNode(kind: .hstack(HStackNode(children: [ViewNode(kind: .progress(ProgressNode(value: 0.1)))])))
        variants.menuBar = ViewNode(kind: .text(TextNode(text: "A302", style: .caption)))

        let document = ViewDocument(
            version: 2,
            root: ViewNode(kind: .vstack(VStackNode(gap: 8, align: .leading, children: children))),
            variants: variants
        )

        let encoder = JSONEncoder()
        encoder.outputFormatting = [.sortedKeys]
        let data = try encoder.encode(document)

        let jsonObject = try XCTUnwrap(JSONSerialization.jsonObject(with: data) as? [String: Any])
        let root = try XCTUnwrap(jsonObject["root"] as? [String: Any])
        XCTAssertEqual(root["type"] as? String, "vstack")
        let rootChildren = try XCTUnwrap(root["children"] as? [[String: Any]])
        let types = rootChildren.compactMap { $0["type"] as? String }
        XCTAssertEqual(types, [
            "hstack", "vstack", "zstack", "grid", "image", "timer", "date",
            "progress", "gauge", "sparkline", "button", "toggle", "link",
        ])
        let firstRow = try XCTUnwrap(rootChildren[0]["children"] as? [[String: Any]])
        XCTAssertEqual(firstRow.compactMap { $0["type"] as? String }, ["text", "symbol"])
        let gridChildren = try XCTUnwrap(rootChildren[3]["children"] as? [[String: Any]])
        XCTAssertEqual(gridChildren.compactMap { $0["type"] as? String }, ["badge", "divider"])
        XCTAssertEqual(rootChildren[4]["frame"] as? [String: Any] != nil, true)

        let decoded = try JSONDecoder().decode(ViewDocument.self, from: data)
        XCTAssertEqual(decoded, document)

        guard case .vstack(let decodedRoot) = decoded.root.kind,
              case .button(let button) = decodedRoot.children[10].kind,
              case .image(let image) = decodedRoot.children[4].kind
        else {
            return XCTFail("expected decoded payloads")
        }
        XCTAssertEqual(button.params, ["room": "A302"])
        XCTAssertEqual(button.resolvedStyle, .primary)
        XCTAssertEqual(image.source, .url("https://example.com/a.png"))
        XCTAssertEqual(image.resolvedCornerRadius, .medium)

        let variantsObject = try XCTUnwrap(jsonObject["variants"] as? [String: Any])
        XCTAssertEqual(variantsObject.count, 16)
        XCTAssertNotNil(variantsObject["islandCompactLeading"])
        XCTAssertNotNil(variantsObject["lockScreenCircular"])
    }

    func testViewDocumentRejectsUnsupportedTypeAndEnum() {
        let unknownType = Data(#"{"version":2,"root":{"type":"script","code":"x"}}"#.utf8)
        XCTAssertThrowsError(try JSONDecoder().decode(ViewDocument.self, from: unknownType))

        let badEnum = Data(#"{"version":2,"root":{"type":"text","text":"x","color":"magenta"}}"#.utf8)
        XCTAssertThrowsError(try JSONDecoder().decode(ViewDocument.self, from: badEnum))

        let missingChildren = Data(#"{"version":2,"root":{"type":"vstack"}}"#.utf8)
        XCTAssertThrowsError(try JSONDecoder().decode(ViewDocument.self, from: missingChildren))

        let badImage = Data(#"{"version":2,"root":{"type":"image","source":{"kind":"remote","url":"x"},"frame":{"width":8,"height":8}}}"#.utf8)
        XCTAssertThrowsError(try JSONDecoder().decode(ViewDocument.self, from: badImage))
    }

    func testLockScreenFilteredViewSubsetDecodes() throws {
        // Server filters content-state.view for Live Activities to root + data + lockScreen/island variants.
        let json = """
        {
          "version": 2,
          "data": { "room": "A302", "target": "2026-12-17T14:00:00+08:00" },
          "root": { "type": "text", "text": "Root" },
          "variants": {
            "lockScreen": { "type": "text", "text": { "$ref": "room" } },
            "islandMinimal": { "type": "symbol", "name": "graduationcap.fill" },
            "islandCompactLeading": { "type": "hstack", "gap": 4, "children": [
              { "type": "symbol", "name": "graduationcap.fill" },
              { "type": "text", "text": { "$ref": "room" }, "style": "body", "weight": "semibold" }
            ] },
            "islandCompactTrailing": { "type": "timer", "target": { "$ref": "target" } },
            "islandExpandedBottom": { "type": "progress", "value": 0.25 }
          }
        }
        """
        let document = try JSONDecoder().decode(ViewDocument.self, from: Data(json.utf8))
        XCTAssertNil(document.variants?.widgetSmall)
        XCTAssertEqual(document.node(for: .lockScreen), ViewNode(kind: .text(TextNode(text: "A302"))))
        XCTAssertNil(document.node(for: .islandExpandedLeading))
        XCTAssertNotNil(document.node(for: .islandExpandedBottom))
        XCTAssertEqual(document.node(for: .islandCompactTrailing)?.kind.isTimer, true)
        XCTAssertEqual(document.node(for: .widgetSmall), document.root)
    }

    private struct ActivityContentStateEnvelope: Encodable {
        let surfaceId: String
        let version: Int
        let title: String
        let view: ViewDocument
        let updatedAt: String
    }

    func testLiveActivityViewDropsWidgetAndMenuBarVariants() throws {
        let url = try XCTUnwrap(
            Bundle(for: OrbiPinCoreTests.self).url(forResource: "sample-surface", withExtension: "json")
        )
        let fixture = try JSONDecoder().decode(SampleFixture.self, from: Data(contentsOf: url))
        let filtered = fixture.view.liveActivityView

        XCTAssertNotNil(filtered.variants?.lockScreen)
        XCTAssertNotNil(filtered.variants?.islandCompactLeading)
        XCTAssertNotNil(filtered.variants?.islandCompactTrailing)
        XCTAssertNotNil(filtered.variants?.islandExpandedBottom)
        XCTAssertNil(filtered.variants?.widgetSmall)
        XCTAssertNil(filtered.variants?.widgetMedium)
        XCTAssertNil(filtered.variants?.widgetLarge)
        XCTAssertNil(filtered.variants?.widgetExtraLarge)
        XCTAssertNil(filtered.variants?.lockScreenCircular)
        XCTAssertNil(filtered.variants?.lockScreenRectangular)
        XCTAssertNil(filtered.variants?.lockScreenInline)
        XCTAssertNil(filtered.variants?.menuBar)
        XCTAssertEqual(filtered.root, fixture.view.root)

        // The encoded ContentState payload must fit Apple's 4 KB limit.
        let envelope = ActivityContentStateEnvelope(
            surfaceId: "srf_abc",
            version: 1,
            title: fixture.title,
            view: filtered,
            updatedAt: "2026-12-17T06:10:00Z"
        )
        let encoded = try JSONEncoder().encode(envelope)
        XCTAssertLessThanOrEqual(encoded.count, 4096, "Live Activity content state is \(encoded.count) bytes")
    }

    func testLiveActivityViewReencodesRawDocumentWithoutExpandingBindings() throws {
        let long = String(repeating: "x", count: 400)
        let children = Array(repeating: #"{"type":"text","text":{"$ref":"long"}}"#, count: 12).joined(separator: ",")
        let json = """
        {
          "version": 2,
          "data": { "long": "\(long)" },
          "root": { "type": "vstack", "children": [\(children)] },
          "variants": {
            "lockScreen": { "type": "text", "text": { "$ref": "long" } },
            "widgetSmall": { "type": "text", "text": "drop" }
          }
        }
        """
        let document = try JSONDecoder().decode(ViewDocument.self, from: Data(json.utf8))
        guard case .vstack(let root) = document.root.kind else {
            return XCTFail("root should be a vstack")
        }
        XCTAssertEqual(root.children.count, 12)
        XCTAssertEqual(document.liveActivityView.root, document.root)

        let filtered = document.liveActivityView
        let encoded = try JSONEncoder().encode(filtered)
        let object = try XCTUnwrap(JSONSerialization.jsonObject(with: encoded) as? [String: Any])
        XCTAssertNotNil(object["data"])
        let variants = try XCTUnwrap(object["variants"] as? [String: Any])
        XCTAssertEqual(Set(variants.keys), ["lockScreen"])
        let firstChild = try XCTUnwrap((object["root"] as? [String: Any])?["children"] as? [[String: Any]])
        let boundText = try XCTUnwrap(firstChild.first?["text"] as? [String: Any])
        XCTAssertEqual(boundText["$ref"] as? String, "long")
        XCTAssertLessThan(encoded.count, 2000, "raw filtered view should not expand bound values")
    }

    func testImageURLCollection() {
        let doc = ViewDocument(
            root: ViewNode(kind: .hstack(HStackNode(children: [
                ViewNode(kind: .image(ImageNode(source: .url("https://example.com/a.png"))), frame: FrameSpec(width: .points(20), height: .points(20))),
                ViewNode(kind: .image(ImageNode(source: .asset("logo"))), frame: FrameSpec(width: .points(20), height: .points(20))),
            ]))),
            variants: ViewVariants(lockScreen: ViewNode(kind: .image(ImageNode(source: .url("https://example.com/a.png"))), frame: FrameSpec(width: .fill, height: .points(40))))
        )
        XCTAssertEqual(doc.imageURLs(), ["https://example.com/a.png"])
    }

    func testCapabilitiesPerVariant() {
        for variant in [ViewVariant.widgetSmall, .widgetMedium, .widgetLarge, .widgetExtraLarge] {
            let widget = OrbiViewCapabilities.capabilities(for: variant, context: .widget)
            XCTAssertTrue(widget.interactive)
            XCTAssertTrue(widget.links)
            XCTAssertTrue(widget.remoteImages)
            XCTAssertFalse(widget.asyncImageLoading)
            XCTAssertFalse(widget.singleLine)
            let app = OrbiViewCapabilities.capabilities(for: variant, context: .app)
            XCTAssertTrue(app.asyncImageLoading)
        }
        let circular = OrbiViewCapabilities.capabilities(for: .lockScreenCircular)
        XCTAssertTrue(circular.interactive)
        XCTAssertFalse(circular.links)
        XCTAssertTrue(circular.singleLine)

        let rect = OrbiViewCapabilities.capabilities(for: .lockScreenRectangular)
        XCTAssertTrue(rect.interactive)
        XCTAssertTrue(rect.links)
        XCTAssertFalse(rect.singleLine)

        let inline = OrbiViewCapabilities.capabilities(for: .lockScreenInline)
        XCTAssertFalse(inline.interactive)
        XCTAssertFalse(inline.links)
        XCTAssertFalse(inline.remoteImages)
        XCTAssertTrue(inline.singleLine)
        XCTAssertTrue(inline.inlineSummary)

        let lock = OrbiViewCapabilities.capabilities(for: .lockScreen, context: .app)
        XCTAssertTrue(lock.interactive)
        XCTAssertTrue(lock.links)
        XCTAssertFalse(lock.remoteImages)
        XCTAssertFalse(lock.asyncImageLoading)

        for variant in [ViewVariant.islandMinimal, .islandCompactLeading, .islandCompactTrailing] {
            let caps = OrbiViewCapabilities.capabilities(for: variant)
            XCTAssertFalse(caps.interactive)
            XCTAssertFalse(caps.links)
            XCTAssertFalse(caps.remoteImages)
            XCTAssertTrue(caps.singleLine)
        }
        for variant in [ViewVariant.islandExpandedLeading, .islandExpandedTrailing, .islandExpandedCenter, .islandExpandedBottom] {
            let caps = OrbiViewCapabilities.capabilities(for: variant)
            XCTAssertTrue(caps.interactive)
            XCTAssertTrue(caps.links)
            XCTAssertFalse(caps.remoteImages)
            XCTAssertFalse(caps.singleLine)
        }
        let menuBar = OrbiViewCapabilities.capabilities(for: .menuBar)
        XCTAssertFalse(menuBar.interactive)
        XCTAssertFalse(menuBar.links)
        XCTAssertFalse(menuBar.remoteImages)
        XCTAssertTrue(menuBar.singleLine)
    }

    // MARK: - Live Activity content state

    #if os(iOS)
    func testContentStateJSONKeysAreExact() throws {
        let document = ViewDocument(
            version: 2,
            root: ViewNode(kind: .text(TextNode(text: "Hello", style: .body))),
            variants: ViewVariants(lockScreen: ViewNode(kind: .text(TextNode(text: "Lock"))))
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
          "view": { "version": 2, "data": {"x": "Hello"}, "root": { "type": "text", "text": { "$ref": "x" }, "style": "body" }, "variants": { "lockScreen": { "type": "text", "text": "Lock" } } },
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
            view: ViewDocument(root: ViewNode(kind: .text(TextNode(text: "Hi")))),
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

private extension NodeKind {
    var isVStack: Bool {
        if case .vstack = self { return true }
        return false
    }

    var isTimer: Bool {
        if case .timer = self { return true }
        return false
    }
}
