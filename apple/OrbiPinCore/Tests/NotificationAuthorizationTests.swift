#if os(iOS)
import UserNotifications
import XCTest
@testable import OrbiPin

@MainActor
final class NotificationAuthorizationTests: XCTestCase {
    func testReturningUserReceivesOnlyOnePromptEvenWithTwoScenes() async {
        var status = UNAuthorizationStatus.notDetermined
        var requests: [UNAuthorizationOptions] = []
        weak var secondScene: NotificationAuthorization?
        let authorization = NotificationAuthorization(status: { status }, request: { options in
            requests.append(options)
            if requests.count == 1 { await secondScene?.requestIfNeeded { true } }
            status = .denied
            return false
        })
        secondScene = authorization
        await authorization.requestIfNeeded { true }
        await authorization.requestIfNeeded { true }
        XCTAssertEqual(requests, [[.alert, .sound]])
    }

    func testPreservesExistingUserChoices() async {
        for status in [UNAuthorizationStatus.denied, .authorized, .provisional, .ephemeral] {
            let authorization = NotificationAuthorization(status: { status }, request: { _ in
                XCTFail("already determined")
                return false
            })
            await authorization.requestIfNeeded { true }
        }
    }

    func testBackgroundLaunchAndSignOutDuringCheckDoNotPrompt() async {
        var eligible = false
        var reads = 0
        let authorization = NotificationAuthorization(status: {
            reads += 1
            eligible = false
            return .notDetermined
        }, request: { _ in
            XCTFail("no eligible session")
            return false
        })
        await authorization.requestIfNeeded { eligible }
        XCTAssertEqual(reads, 0)
        eligible = true
        await authorization.requestIfNeeded { eligible }
        XCTAssertEqual(reads, 1)
    }
}
#endif
