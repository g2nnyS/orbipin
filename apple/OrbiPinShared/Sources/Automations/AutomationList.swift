import OrbiPinCore
import OrbiPinUI
import SwiftUI

struct AutomationList: View {
    @EnvironmentObject private var session: DeviceSession
    let client: ManagementClient
    @StateObject private var request = AutomationRequest<[AutomationProgram]>()

    var body: some View {
        AutomationPage(request: request, refresh: refresh) { programs in
            if programs.isEmpty {
                ContentUnavailableView {
                    Label(automationText("list.empty"), systemImage: "bolt.circle")
                } description: {
                    Text("list.empty.hint", tableName: "Automations")
                }
            } else {
                let cards = session.cards
                List(programs) { program in
                    let card = program.displayCard(in: cards)
                    NavigationLink {
                        AutomationDetail(client: client, programID: program.id)
                    } label: {
                        HStack(spacing: 12) {
                            Image(systemName: program.enabled ? OrbiSymbol.name(card?.primary.cardSymbol, fallback: "bolt.circle.fill") : "pause.circle")
                                .foregroundStyle(program.enabled ? AppStyle.brand : Color.secondary)
                                .font(.title2)
                            VStack(alignment: .leading, spacing: 4) {
                                Text(verbatim: card?.title ?? program.name).font(.headline)
                                Text(verbatim: program.enabled ? program.schedule : automationText("disabled"))
                                    .font(.subheadline).foregroundStyle(.secondary)
                            }
                        }
                        .padding(.vertical, 5)
                    }
                }
            }
        }
        .navigationTitle(automationText("list.title"))
    }

    private func refresh() async {
        await request.load { try await client.programs() }
    }
}

/// Removed surfaces are intentionally excluded by Card.group. Use their saved
/// card identity to restore all native presentations in one operation.
private struct RemovedCard: Identifiable {
    let id: String
    let surface: Surface
    let hasActiveSurface: Bool

    static func grouped(_ surfaces: [Surface]) -> [Self] {
        let groups = Dictionary(grouping: surfaces.filter { $0.removed == true && $0.cardId != nil },
                                by: \.cardIdentity)
        return groups.compactMap { id, members in
            let active = members.filter { $0.status == .active && !$0.isExpired }
            let candidates = active.isEmpty ? members : active
            guard let primary = candidates.first(where: { $0.presentations.contains(.widget) }) ?? candidates.first
            else { return nil }
            return RemovedCard(id: id, surface: primary, hasActiveSurface: !active.isEmpty)
        }.sorted { $0.surface.updatedAt > $1.surface.updatedAt }
    }
}

struct RemovedCards: View {
    let client: ManagementClient
    @StateObject private var request = AutomationRequest<[RemovedCard]>()

    var body: some View {
        AutomationPage(request: request, refresh: refresh) { cards in
            if cards.isEmpty {
                ContentUnavailableView {
                    Label(automationText("removed.empty"), systemImage: "rectangle.stack")
                }
            } else {
                List(cards) { card in
                    HStack(spacing: 12) {
                        Image(systemName: OrbiSymbol.name(card.surface.cardSymbol, fallback: "rectangle.stack"))
                            .foregroundStyle(.secondary).frame(width: 24)
                        VStack(alignment: .leading, spacing: 4) {
                            Text(verbatim: card.surface.cardTitle ?? card.surface.title).font(.headline)
                            if let program = card.surface.programName {
                                Text(verbatim: program).font(.subheadline).foregroundStyle(.secondary)
                            }
                            if !card.hasActiveSurface {
                                Text("removed.ended", tableName: "Automations")
                                    .font(.footnote).foregroundStyle(.secondary)
                            } else if card.surface.isPaused {
                                Text("removed.paused", tableName: "Automations")
                                    .font(.footnote).foregroundStyle(.secondary)
                            }
                        }
                        Spacer()
                        Button(automationText("restore")) {
                            Task {
                                await request.change({
                                    try await client.restoreCard(id: card.id)
                                }, refresh: refresh)
                            }
                        }
                        .buttonStyle(.bordered)
                    }
                    .padding(.vertical, 6)
                }
            }
        }
        .navigationTitle(automationText("removed.title"))
    }

    private func refresh() async {
        await request.load { RemovedCard.grouped(try await client.removedCards()) }
    }
}
