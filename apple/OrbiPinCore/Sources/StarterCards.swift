import Foundation

/// A bundled snapshot is display data only. Installation sends the selected
/// example ID and language, never source code or an arbitrary client document.
public struct StarterCard: Identifiable, Sendable {
    public enum Kind: String, Decodable, CaseIterable, Sendable {
        case focus, counter, checklist
    }

    public enum Language: String, Sendable {
        case en, zh

        public init(localization: String?) {
            self = Locale.Language(identifier: localization ?? "en").languageCode?.identifier == "zh" ? .zh : .en
        }
    }

    public let id: Kind
    public let card: Card
    public let language: Language

    public static func load(_ data: Data, language: Language, now: Date = Date()) throws -> [StarterCard] {
        struct Template: Decodable {
            let id: Kind
            let surface: JSONValue
        }
        let decoder = JSONDecoder()
        let templates = try decoder.decode([String: [Template]].self, from: data)
        guard let entries = templates[language.rawValue], !entries.isEmpty,
              Set(entries.map(\.id)).count == entries.count else { throw OrbiPinError.invalidResponse }

        return try entries.map { entry in
            guard case let .object(fields) = entry.surface,
                  case let .string(stamp) = fields["createdAt"],
                  let reference = ServerDate.parse(stamp) else { throw OrbiPinError.invalidResponse }

            let shifted = entry.surface.shiftingDates(by: now.timeIntervalSince(reference))
            let surface = try decoder.decode(Surface.self, from: JSONEncoder().encode(shifted))
            guard surface.presentations.contains(.widget) else { throw OrbiPinError.invalidResponse }
            let card = Card(primary: surface, members: [surface])
            return StarterCard(id: entry.id, card: card, language: language)
        }
    }
}

private extension JSONValue {
    /// Keep the original duration across widgets, the Lock Screen and the
    /// island. Literal text (even a date-shaped string) must not be rewritten.
    func shiftingDates(by offset: TimeInterval) -> JSONValue {
        switch self {
        case .array(let values):
            return .array(values.map { $0.shiftingDates(by: offset) })
        case .object(let object):
            var result = object
            for (key, value) in object {
                if ["createdAt", "updatedAt", "expiresAt", "date", "target"].contains(key),
                   case let .string(raw) = value, let date = ServerDate.parse(raw) {
                    result[key] = .string(ServerDate.string(from: date.addingTimeInterval(offset)))
                } else {
                    result[key] = value.shiftingDates(by: offset)
                }
            }
            return .object(result)
        default:
            return self
        }
    }
}

public struct StarterReceipt: Decodable, Sendable {
    public let programId: String
    public let jobId: String?

    /// Only show the card published by the acknowledged program, even if
    /// another program writes an identically named card in the meantime.
    public func cardID(in cards: [Card]) -> String? {
        cards.first { $0.primary.programId == programId }?.id
    }

    public func failed(in events: [Event]) -> Bool {
        guard let jobId else { return false }
        return events.contains { event in
            guard event.programId == programId, event.type == "program.failed" || event.type == "job.skipped",
                  case let .object(fields) = event.data else { return false }
            return fields["jobId"] == .string(jobId)
        }
    }
}

extension ManagementClient {
    public func installStarter(_ kind: StarterCard.Kind, language: StarterCard.Language) async throws -> StarterReceipt {
        let receipt: StarterReceipt = try await post("examples/" + kind.rawValue,
            body: JSONEncoder().encode(["language": language.rawValue]))
        guard !receipt.programId.isEmpty, receipt.jobId?.isEmpty != true else { throw OrbiPinError.invalidResponse }
        return receipt
    }
}
