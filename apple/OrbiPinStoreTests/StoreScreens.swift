import XCTest

/// Opt-in screenshot scheme. Only run this on a fresh simulator. The journey
/// never signs in, installs examples, or needs a special build of the app.
final class StoreScreens: XCTestCase {
    @MainActor
    func testEnglish() throws {
        try record(language: "en", locale: "en_US", widget: "Home Screen widget",
                   island: "Dynamic Island", expanded: "Expanded")
    }

    @MainActor
    func testChinese() throws {
        try record(language: "zh-Hans", locale: "zh_CN", widget: "桌面小组件",
                   island: "灵动岛", expanded: "展开")
    }

    @MainActor
    private func record(language: String, locale: String, widget: String, island: String, expanded: String) throws {
        continueAfterFailure = false
        let app = XCUIApplication()
        app.launchArguments = ["-AppleLanguages", "(\(language))", "-AppleLocale", locale]
        app.launch()
        defer { app.terminate() }
        func element(_ name: String) -> XCUIElement {
            app.descendants(matching: .any).matching(identifier: name).firstMatch
        }
        func tap(_ name: String) {
            let target = element(name)
            XCTAssertTrue(target.waitForExistence(timeout: 8), name)
            target.tap()
        }
        func capture(_ name: String) {
            let attachment = XCTAttachment(data: XCUIScreen.main.screenshot().pngRepresentation, uniformTypeIdentifier: "public.png")
            attachment.name = "\(language)-\(name)"
            attachment.lifetime = .keepAlways
            add(attachment)
        }
        tap("welcome.examples")
        for id in ["focus", "counter", "checklist"] {
            XCTAssertTrue(element("example.\(id)").waitForExistence(timeout: 6))
        }
        capture("01-examples")
        tap("example.focus")
        let display = element("preview.display")
        XCTAssertTrue(display.waitForExistence(timeout: 6))
        // Verify the selected language on a real control, not just the locale setting.
        XCTAssertTrue(display.label == widget || display.value as? String == widget || element(widget).exists || element(language == "en" ? "Medium" : "中号").exists)
        display.tap()
        tap(island)
        tap(expanded)
        XCTAssertTrue(element(expanded).isSelected)
        capture("02-island")
    }
}
