import XCTest
@testable import OrbiPinCore

final class ScheduleDescriptionTests: XCTestCase {
    func testDailyAndWeekdaysPreserveServerWallTime() throws {
        let daily = try XCTUnwrap(ScheduleDescription.cron("  30  9 * * *\n"))
        let weekdays = try XCTUnwrap(ScheduleDescription.cron("30 9 * * 1-5"))
        XCTAssertNotEqual(daily, weekdays)
        XCTAssertEqual(weekdays, ScheduleDescription.cron("30 09 * * 1,2,3,4,5"))
        for label in [daily, weekdays] {
            XCTAssertTrue(label.contains("09:30"))
            XCTAssertTrue(label.contains("server time") || label.contains("服务器时间"))
        }
        XCTAssertTrue(try XCTUnwrap(ScheduleDescription.cron("0 0 * * *")).contains("00:00"))
        XCTAssertTrue(try XCTUnwrap(ScheduleDescription.cron("59 23 * * *")).contains("23:59"))
    }

    func testSundayAliasesAndWeekendRangesMatchTheServer() throws {
        let sunday = try XCTUnwrap(ScheduleDescription.cron("0 14 * * 0"))
        XCTAssertEqual(sunday, ScheduleDescription.cron("0 14 * * 7"))
        XCTAssertNotEqual(sunday, ScheduleDescription.cron("0 14 * * 1"))
        let weekend = try XCTUnwrap(ScheduleDescription.cron("0 14 * * 6-7"))
        XCTAssertEqual(weekend, ScheduleDescription.cron("0 14 * * 6,0"))
        XCTAssertNotEqual(weekend, sunday)
    }

    func testHourlyAndUniformMinuteSteps() throws {
        let hourly = try XCTUnwrap(ScheduleDescription.cron("0 * * * *"))
        let halfPast = try XCTUnwrap(ScheduleDescription.cron("30 * * * *"))
        XCTAssertNotEqual(hourly, halfPast)
        XCTAssertTrue(halfPast.contains("30"))
        let everyMinute = try XCTUnwrap(ScheduleDescription.cron("* * * * *"))
        XCTAssertEqual(everyMinute, ScheduleDescription.cron("*/1 * * * *"))
        XCTAssertTrue(try XCTUnwrap(ScheduleDescription.cron("*/10 * * * *")).contains("10"))
        XCTAssertTrue(try XCTUnwrap(ScheduleDescription.cron("*/15 * * * *")).contains("15"))
    }

    func testComplexSchedulesNeverBecomeMisleadingFixedTimes() {
        for expression in [
            "5 0 1 1 *", "30 9 1 * 1-5", "0 12 * 2 *", "0 9,17 * * 1-5",
            "30 8 * * 1,3,5", "*/7 * * * *", "5/10 * * * *", "0 */4 * * *",
            "*/15 9-17 * * 1-5", "0 9 */2 * *",
        ] {
            XCTAssertNil(ScheduleDescription.cron(expression), expression)
        }
    }

    func testInvalidFieldsAndOtherKindsFallBackToTheCaller() {
        for expression in [
            "", "Webhook", "Every 30s", "* * * *", "0 0 * * * *", "*/0 * * * *",
            "60 9 * * *", "0 24 * * *", "-1 9 * * *", "0 12 * * 8", "0 9 * * MON",
            "0 9 * * 999999999999999999999999999999999",
        ] {
            XCTAssertNil(ScheduleDescription.cron(expression), expression)
        }
    }
}
