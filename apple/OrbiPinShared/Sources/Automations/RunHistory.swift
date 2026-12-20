import OrbiPinCore
import SwiftUI

extension Event {
    var isRun: Bool { type == "program.run" || type == "program.failed" || type == "job.skipped" }

    var jobID: String? {
        guard case .object(let fields) = data, case .string(let id) = fields["jobId"] else { return nil }
        return id
    }

    var title: String {
        switch type {
        case "program.run":
            return message == "retry scheduled" ? automationText("run.retrying") : automationText("run.completed")
        case "program.failed": return automationText("run.failed")
        case "program.log": return automationText("log")
        case "job.skipped": return automationText("run.skipped")
        case "surface.published": return automationText("card.created")
        case "surface.updated": return automationText("card.updated")
        case "surface.expired": return automationText("card.expired")
        case "surface.ended": return automationText("card.ended")
        case "action.received": return automationText("action.received")
        case "delivery": return automationText("delivery")
        case "device.signed_in": return automationText("signedIn")
        case "device.token_updated": return automationText("push.updated")
        case "live_activity.started": return automationText("activity.started")
        case "live_activity.ended": return automationText("activity.ended")
        default: return type
        }
    }

    var detail: String? {
        if case .object(let fields) = data, case .string(let reason) = fields["error"] { return reason }
        if isRun, ["completed", "retry scheduled", "run failed"].contains(message ?? "") { return nil }
        return message?.isEmpty == false ? message : nil
    }

    var indicator: (symbol: String, color: Color) {
        if level == "error" || type == "program.failed" { return ("xmark.circle.fill", .red) }
        if level == "warn" { return ("exclamationmark.triangle.fill", .orange) }
        return type == "program.run" ? ("checkmark.circle.fill", AppStyle.brand) : ("circle.fill", .secondary)
    }

    var diagnosticData: String? {
        guard let data, data != .null, data != .object([:]) else { return nil }
        let encoder = JSONEncoder()
        encoder.outputFormatting = [.prettyPrinted, .sortedKeys, .withoutEscapingSlashes]
        guard let bytes = try? encoder.encode(data) else { return nil }
        return String(decoding: bytes, as: UTF8.self)
    }
}

private enum HistoryFilter: String, CaseIterable, Identifiable {
    case all, failures, logs, actions, delivery

    var id: Self { self }

    var type: String? {
        switch self {
        case .all: nil
        case .failures: "program.failed"
        case .logs: "program.log"
        case .actions: "action.received"
        case .delivery: "delivery"
        }
    }

    var label: String {
        switch self {
        case .all: automationText("history.all")
        case .failures: automationText("history.failures")
        case .logs: automationText("log")
        case .actions: automationText("history.actions")
        case .delivery: automationText("delivery")
        }
    }
}

private struct EventPage {
    var events: [Event] = []
    var programNames: [String: String] = [:]
    var hasMore = false
}

struct RunHistory: View {
    let client: ManagementClient
    let programID: String?
    @State private var filter: HistoryFilter = .all

    var body: some View {
        VStack(spacing: 0) {
            Picker(automationText("filter"), selection: $filter) {
                ForEach(HistoryFilter.allCases) { option in Text(verbatim: option.label).tag(option) }
            }
            .pickerStyle(.menu)
            .padding(.vertical, 8)
            EventFeed(client: client, programID: programID, filter: filter)
                .id(filter)
        }
        .navigationTitle(automationText("history.title"))
    }
}

private struct EventFeed: View {
    let client: ManagementClient
    let programID: String?
    let filter: HistoryFilter
    @StateObject private var request = AutomationRequest<EventPage>()

    var body: some View {
        AutomationPage(request: request, refresh: { await fetch() }) { page in
            if page.events.isEmpty {
                ContentUnavailableView {
                    Label(automationText("history.empty"), systemImage: "clock")
                }
            } else {
                List {
                    ForEach(page.events) { event in
                        DisclosureGroup {
                            EventDetail(event: event)
                        } label: {
                            EventRow(event: event, name: event.programId.flatMap { page.programNames[$0] })
                        }
                    }
                    if page.hasMore {
                        Button(automationText("history.more")) {
                            Task { await fetch(after: page) }
                        }
                        .disabled(request.loading)
                    }
                }
            }
        }
    }

    private func fetch(after previous: EventPage? = nil) async {
        await request.load {
            let limit = 50
            var page = previous ?? EventPage()
            let next = try await client.events(programID: programID, before: previous?.events.last?.id,
                                               type: filter.type, limit: limit)
            if programID == nil, previous == nil, let programs = try? await client.programs() {
                for program in programs { page.programNames[program.id] = program.name }
            }
            var ids = Set(page.events.map(\.id))
            let distinct = next.filter { ids.insert($0.id).inserted }
            page.events.append(contentsOf: distinct)
            page.hasMore = next.count == limit && !distinct.isEmpty
            return page
        }
    }
}

struct EventRow: View {
    let event: Event
    var name: String?

    var body: some View {
        HStack(alignment: .top, spacing: 10) {
            Image(systemName: event.indicator.symbol)
                .font(event.indicator.symbol == "circle.fill" ? .caption2 : .body)
                .foregroundStyle(event.indicator.color)
                .frame(width: 18, height: 22)
            VStack(alignment: .leading, spacing: 4) {
                Text(verbatim: event.title).font(.body.weight(.medium))
                if let detail = event.detail {
                    Text(verbatim: detail).font(.callout).lineLimit(2)
                }
                Text(verbatim: [name, automationDate(event.createdAt)].compactMap { $0 }.joined(separator: " · "))
                    .font(.footnote).foregroundStyle(.secondary)
            }
        }
        .padding(.vertical, 4)
        .accessibilityElement(children: .combine)
    }
}

private struct EventDetail: View {
    let event: Event

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            Text(verbatim: [event.level, event.type, event.id].compactMap { $0 }.joined(separator: " · "))
            if let timestamp = event.createdAt { Text(verbatim: timestamp) }
            if let program = event.programId { LabeledContent(automationText("program.id"), value: program) }
            if let surface = event.surfaceId { LabeledContent(automationText("surface.id"), value: surface) }
            if let device = event.deviceId { LabeledContent(automationText("device.id"), value: device) }
            if let message = event.message, !message.isEmpty { Text(verbatim: message) }
            if let details = event.diagnosticData { Text(verbatim: details) }
        }
        .font(.system(.footnote, design: .monospaced))
        .textSelection(.enabled)
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(.vertical, 8)
    }
}
