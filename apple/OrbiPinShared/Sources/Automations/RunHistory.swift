import OrbiPinCore
import SwiftUI

extension Event {
    var isRun: Bool { type == "program.run" || type == "program.failed" || type == "job.skipped" }

    private func field(_ name: String) -> String? {
        guard case .object(let fields) = data, case .string(let value) = fields[name], !value.isEmpty else {
            return nil
        }
        return value
    }

    var jobID: String? { field("jobId") }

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
        case "delivery": return deliveryTitle
        case "device.signed_in": return automationText("signedIn")
        case "device.token_updated": return automationText("push.updated")
        case "live_activity.started": return automationText("activity.started")
        case "live_activity.ended": return automationText("activity.ended")
        default: return automationText("history.event")
        }
    }

    private var deliveryTitle: String {
        let kind: String
        switch field("kind") {
        case "notification": kind = automationText("notification")
        case "widget_push": kind = automationText("widget.update")
        case "liveactivity_start": kind = automationText("activity.start")
        case "liveactivity_update": kind = automationText("activity.update")
        case "liveactivity_end": kind = automationText("activity.end")
        default: kind = automationText("delivery")
        }
        let status: String
        switch field("status") {
        case "sent": status = automationText("delivery.sent")
        case "failed": status = automationText("delivery.failed")
        case "skipped": status = automationText("delivery.skipped")
        default: return kind
        }
        return [kind, status].joined(separator: " · ")
    }

    var detail: String? {
        if let reason = field("error") { return reason }
        if type == "job.skipped" {
            switch message {
            case "expired": return automationText("run.expired")
            case "program disabled": return automationText("disabled")
            default: return message
            }
        }
        if type == "program.log", let message, !message.isEmpty { return message }
        return nil
    }

    var indicator: (symbol: String, color: Color) {
        if level == "error" || type == "program.failed" { return ("xmark.circle.fill", .red) }
        if level == "warn" { return ("exclamationmark.triangle.fill", .orange) }
        return type == "program.run" ? ("checkmark.circle.fill", AppStyle.brand) : ("circle.fill", .secondary)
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
    @EnvironmentObject private var session: DeviceSession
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
                        EventRow(event: event, name: event.programId.flatMap { page.programNames[$0] })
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
                let cards = session.cards
                for program in programs { page.programNames[program.id] = program.title(in: cards) }
            }
            var ids = Set(page.events.map(\.id))
            let distinct = next.filter { ids.insert($0.id).inserted }
            page.events.append(contentsOf: distinct)
            page.hasMore = next.count == limit && !distinct.isEmpty
            return page
        }
    }
}

private struct EventRow: View {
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
                    Text(verbatim: detail).font(.callout).textSelection(.enabled)
                }
                Text(verbatim: [name, automationDate(event.createdAt)].compactMap { $0 }.joined(separator: " · "))
                    .font(.footnote).foregroundStyle(.secondary)
            }
        }
        .padding(.vertical, 4)
        .accessibilityElement(children: .combine)
    }
}
