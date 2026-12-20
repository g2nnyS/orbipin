import XCTest
@testable import OrbiPinCore

final class StarterCardsTests: XCTestCase {
    private func catalog() throws -> Data {
        #if os(iOS)
        let url = try XCTUnwrap(Bundle.main.url(forResource: "StarterCards", withExtension: "json"))
        #else
        // macOS uses an unhosted unit-test bundle.
        let url = URL(fileURLWithPath: #filePath)
            .deletingLastPathComponent().deletingLastPathComponent().deletingLastPathComponent()
            .appending(path: "OrbiPinShared/Resources/StarterCards.json")
        #endif
        return try Data(contentsOf: url)
    }

    func testRealBundledExamplesAreAvailableOfflineInBothLanguages() throws {
        XCTAssertEqual(StarterCard.Language(localization: "zh-Hans-CN"), .zh)
        XCTAssertEqual(StarterCard.Language(localization: "zh_CN"), .zh)
        XCTAssertEqual(StarterCard.Language(localization: "de-DE"), .en)
        let data = try catalog()
        let english = try StarterCard.load(data, language: .en)
        let chinese = try StarterCard.load(data, language: .zh)
        XCTAssertNotEqual(chinese.map { $0.card.title }, english.map { $0.card.title })
        for examples in [english, chinese] {
            XCTAssertEqual(examples.map(\.id), [.focus, .counter, .checklist])
            for example in examples {
                let surface = example.card.primary
                XCTAssertEqual(surface.programName, "starter-" + example.id.rawValue)
                XCTAssertEqual(surface.key, example.id.rawValue)
                XCTAssertNotNil(example.card.widget)
                XCTAssertEqual(example.card.isLive, example.id == .focus)
                XCTAssertTrue(surface.view.imageURLs().isEmpty)
                XCTAssertTrue(surface.permissions?.http?.isEmpty == true)
                XCTAssertTrue(surface.permissions?.secrets?.isEmpty == true)
                XCTAssertNotEqual(surface.permissions?.notifications, true)
            }
        }
    }

    func testFocusPreviewUsesOneClockAcrossSizes() throws {
        let now = try XCTUnwrap(ServerDate.parse("2034-12-31T23:50:00Z"))
        let end = now.addingTimeInterval(25 * 60)
        let first = try XCTUnwrap(StarterCard.load(catalog(), language: .en, now: now).first)
        let surface = first.card.primary
        XCTAssertEqual(surface.expiresAtDate, end)
        XCTAssertEqual(surface.updatedAtDate, now)
        for variant in [ViewVariant.widgetSmall, .widgetMedium, .lockScreen, .islandCompactTrailing] {
            var targets: [Date?] = []
            func check(_ node: ViewNode) {
                switch node.kind {
                case .timer(let timer): targets.append(ServerDate.parse(timer.target))
                case .date(let date): targets.append(ServerDate.parse(date.date))
                default: break
                }
                node.kind.children.forEach(check)
            }
            check(try XCTUnwrap(surface.view.node(for: variant)))
            XCTAssertFalse(targets.isEmpty, "No clock in \(variant)")
            XCTAssertTrue(targets.allSatisfy { $0 == end })
        }
    }

    func testInstallTracksTheCorrectProgramAndJob() throws {
        let first = try XCTUnwrap(StarterCard.load(catalog(), language: .zh).first)
        let receipt = StarterReceipt(programId: "new", jobId: "second")
        var surface = first.card.primary
        XCTAssertNil(receipt.cardID(in: [first.card]))
        surface.programId = "new"
        XCTAssertEqual(receipt.cardID(in: Card.group([surface])), first.card.id)
        let older = Event(id: "e1", type: "program.failed", programId: "new", data: .object(["jobId": .string("first")]))
        let retry = Event(id: "e2", type: "program.run", programId: "new", data: .object(["jobId": .string("second")]))
        let failed = Event(id: "e3", type: "job.skipped", programId: "new", data: .object(["jobId": .string("second")]))
        XCTAssertFalse(receipt.failed(in: [older, retry]))
        XCTAssertTrue(receipt.failed(in: [failed]))
    }
}
