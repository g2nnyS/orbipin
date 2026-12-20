import OrbiPinCore
import OrbiPinUI
import SwiftUI

/// A program stays on the shelf between runs, including programs with no visible output.
struct ProgramGrid: View {
    let programs: [AutomationProgram]
    let cards: [Card]
    let session: DeviceSession
    let openProgram: (String) -> Void
    let openCard: (String) -> Void

    private let columns = [GridItem(.adaptive(minimum: 330), spacing: 16, alignment: .top)]

    var body: some View {
        let standalone = cards.filter { $0.primary.programId == nil }
        let ids = Set(programs.map(\.id))
        // Widgets arrive independently. Keep cached controls available while reconnecting.
        let pending = cards.filter { $0.primary.programId.map { !ids.contains($0) } ?? false }
        LazyVGrid(columns: columns, spacing: 16) {
            ForEach(programs) { program in
                let outputs = program.cards(in: cards)
                ProgramTile(title: program.title(in: cards), symbol: program.icon(in: cards),
                            enabled: program.enabled, schedule: program.schedule, outputs: outputs,
                            session: session) { openProgram(program.id) }
            }
            ForEach(pending) { card in
                tile(card)
            }
        }
        if !standalone.isEmpty {
            if !programs.isEmpty || !pending.isEmpty {
                Text("cards.standalone").font(.headline).padding(.top, 6)
                    .accessibilityAddTraits(.isHeader)
            }
            LazyVGrid(columns: columns, spacing: 16) {
                ForEach(standalone) { card in tile(card) }
            }
        }
    }

    private func tile(_ card: Card) -> some View {
        ProgramTile(title: card.title, symbol: OrbiSymbol.name(card.primary.cardSymbol, fallback: "rectangle.stack"),
                    enabled: card.primary.programDisabled != true, schedule: nil, outputs: [card],
                    session: session) { openCard(card.id) }
    }
}

private struct ProgramTile: View {
    let title: String
    let symbol: String
    let enabled: Bool
    let schedule: String?
    let outputs: [Card]
    let session: DeviceSession
    let open: () -> Void

    var body: some View {
        let card = outputs.first(where: { !$0.paused }) ?? outputs.first
        VStack(alignment: .leading, spacing: 10) {
            Button(action: open) {
                HStack(spacing: 11) {
                    Image(systemName: symbol)
                        .font(.headline)
                        .foregroundStyle(enabled ? AppStyle.brand : .secondary)
                        .frame(width: 36, height: 36)
                        .background((enabled ? AppStyle.brand : Color.secondary).opacity(0.12),
                                    in: RoundedRectangle(cornerRadius: 11, style: .continuous))
                        .accessibilityHidden(true)
                    VStack(alignment: .leading, spacing: 3) {
                        Text(verbatim: title).font(.headline).multilineTextAlignment(.leading)
                        Group {
                            if !enabled {
                                Text("disabled", tableName: "Automations")
                            } else if card?.paused == true {
                                Text("card.paused")
                            } else if card == nil, let schedule {
                                Text(verbatim: schedule)
                            }
                        }.font(.subheadline).foregroundStyle(.secondary)
                    }
                    Spacer(minLength: 0)
                    if outputs.count > 1 {
                        Label("\(outputs.count)", systemImage: "square.stack")
                            .font(.footnote).foregroundStyle(.secondary)
                    }
                    Image(systemName: "chevron.forward")
                        .font(.footnote.bold()).foregroundStyle(.tertiary).accessibilityHidden(true)
                }
                .frame(minHeight: 44)
                .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            if enabled, let card, !card.paused {
                if card.title != title {
                    Text(verbatim: card.title).font(.subheadline.weight(.medium)).foregroundStyle(.secondary)
                }
                InteractiveContent(card: card, session: session)
                    .id(card.primary.id)
                    .padding(.bottom, 6)
            }
        }
        .padding(.horizontal, 18).padding(.vertical, 13)
        .background(AppStyle.surface, in: RoundedRectangle(cornerRadius: 22, style: .continuous))
    }
}
