import Foundation

/// Recognizes a small, unambiguous subset of the server's five-field cron.
/// The server evaluates wall-clock fields in its own location. Never interpret
/// these numbers in the device's time zone or calculate a next run from them.
public enum ScheduleDescription {
    public static func cron(_ expression: String) -> String? {
        let fields = expression.split(whereSeparator: \.isWhitespace)
        // With both day fields restricted, the server matches either one.
        // Do not describe a subset of that schedule as the whole rule.
        guard fields.count == 5, fields[2] == "*", fields[3] == "*" else { return nil }

        if fields[1] == "*", fields[4] == "*" {
            return hourly(minutes: fields[0])
        }

        guard let minute = number(fields[0], in: 0...59),
              let hour = number(fields[1], in: 0...23) else { return nil }
        let time = String(format: "%02d:%02d", hour, minute)
        switch fields[4] {
        case "*":
            return String(localized: "cron.daily", defaultValue: "Daily at \(time) (server time)", table: "Automations")
        case "1-5", "1,2,3,4,5":
            return String(localized: "cron.weekdays", defaultValue: "Mon–Fri at \(time) (server time)", table: "Automations")
        case "6,0", "0,6", "6,7", "6-7":
            return String(localized: "cron.weekend", defaultValue: "Sat–Sun at \(time) (server time)", table: "Automations")
        default:
            guard let day = number(fields[4], in: 0...7) else { return nil }
            var calendar = Calendar(identifier: .gregorian)
            calendar.locale = .autoupdatingCurrent
            // Cron uses both 0 and 7 for Sunday.
            let weekday = calendar.weekdaySymbols[day % 7]
            return String(localized: "cron.weekly", defaultValue: "Every \(weekday) at \(time) (server time)", table: "Automations")
        }
    }

    private static func hourly(minutes: Substring) -> String? {
        if minutes == "*" || minutes == "*/1" {
            return String(localized: "cron.minute", defaultValue: "Every minute", table: "Automations")
        }
        if minutes.hasPrefix("*/") {
            // A step resets at each hour. */7 is not a constant 7-minute interval.
            guard let step = number(minutes.dropFirst(2), in: 2...59), 60.isMultiple(of: step) else { return nil }
            return String(localized: "cron.minutes", defaultValue: "Every \(String(step)) minutes", table: "Automations")
        }
        guard let minute = number(minutes, in: 0...59) else { return nil }
        if minute == 0 {
            return String(localized: "cron.hour", defaultValue: "Every hour on the hour (server time)", table: "Automations")
        }
        let offset = String(format: "%02d", minute)
        return String(localized: "cron.hour.minute", defaultValue: "Hourly at :\(offset) (server time)", table: "Automations")
    }

    private static func number(_ field: Substring, in range: ClosedRange<Int>) -> Int? {
        guard field.utf8.allSatisfy({ (48...57).contains($0) }),
              let value = Int(field), range.contains(value) else { return nil }
        return value
    }
}
