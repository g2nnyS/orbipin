import Foundation

/// RFC 3339 parsing helpers for protocol timestamps (UTC or offset, with or without
/// fractional seconds).
public enum ServerDate {
    private static let fractionalFormatter: ISO8601DateFormatter = {
        let formatter = ISO8601DateFormatter()
        formatter.formatOptions = [.withInternetDateTime, .withFractionalSeconds]
        return formatter
    }()

    private static let plainFormatter: ISO8601DateFormatter = {
        let formatter = ISO8601DateFormatter()
        formatter.formatOptions = [.withInternetDateTime]
        return formatter
    }()

    public static func parse(_ string: String) -> Date? {
        let trimmed = string.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else { return nil }
        if let date = fractionalFormatter.date(from: trimmed) { return date }
        if let date = plainFormatter.date(from: trimmed) { return date }
        return nil
    }

    public static func string(from date: Date) -> String {
        fractionalFormatter.string(from: date)
    }
}

public extension Data {
    /// Lowercase hexadecimal representation used for APNs device / push tokens.
    var hexString: String {
        map { String(format: "%02x", $0) }.joined()
    }
}

public enum ActionPayload {
    /// Serializes a `params` dictionary into the JSON string carried through App Intent
    /// parameters (App Intent parameters are limited to property-list types).
    public static func encode(_ params: [String: String]?) -> String {
        guard let params, !params.isEmpty else { return "{}" }
        let encoder = JSONEncoder()
        encoder.outputFormatting = [.sortedKeys]
        guard let data = try? encoder.encode(params),
              let string = String(data: data, encoding: .utf8)
        else { return "{}" }
        return string
    }

    /// Parses the JSON string produced by `encode(_:)`. Returns `nil` when there are no
    /// params or the payload is not a string dictionary.
    public static func decode(_ payload: String) -> [String: String]? {
        let trimmed = payload.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty, let data = trimmed.data(using: .utf8) else { return nil }
        guard let params = try? JSONDecoder().decode([String: String].self, from: data),
              !params.isEmpty
        else { return nil }
        return params
    }
}
