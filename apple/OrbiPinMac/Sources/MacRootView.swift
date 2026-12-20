import AppKit
import OrbiPinCore
import OrbiPinUI
import SwiftUI

struct MacRootView: View {
    @ObservedObject var model: MacModel

    var body: some View {
        Group {
            if model.session.isPaired {
                CardLibrary(session: model.session, disconnect: model.disconnect)
            } else {
                PairingForm(busy: model.isPairing, error: $model.pairingError, pair: model.pair)
            }
        }
        .frame(minWidth: 370, minHeight: 420)
    }
}

struct MacMenuBarLabel: View {
    @ObservedObject var model: MacModel
    @AppStorage("menuBarCard") private var selection = ""

    var body: some View {
        let eligible = model.session.cards.filter { $0.menuItem != nil }
        let card = selection.isEmpty ? eligible.first : eligible.first { $0.id == selection }
        if let card, let surface = card.menuItem {
            if let node = surface.view.variants?.menuBar {
                OrbiPinView(node: node, variant: .menuBar, surfaceId: surface.id).lineLimit(1)
            } else {
                Label {
                    Text(verbatim: String(card.title.prefix(18)))
                } icon: {
                    Image(systemName: OrbiSymbol.name(surface.cardSymbol, fallback: "rectangle.stack"))
                }
            }
        } else {
            Image(systemName: "rectangle.stack")
                .accessibilityLabel(Text(verbatim: "OrbiPin"))
        }
    }
}

struct MacMenuBarMenu: View {
    @ObservedObject var model: MacModel
    @AppStorage("menuBarCard") private var selection = ""
    @Environment(\.openWindow) private var openWindow

    var body: some View {
        let eligible = model.session.cards.filter { $0.menuItem != nil }
        if !eligible.isEmpty {
            Picker("menu.pick", selection: $selection) {
                Text("menu.auto").tag("")
                ForEach(eligible) { card in
                    Text(verbatim: card.title).tag(card.id)
                }
            }
            Divider()
        }
        Button("menu.open") {
            openWindow(id: "main")
            NSApp.activate(ignoringOtherApps: true)
        }
        Button("menu.quit") { NSApp.terminate(nil) }
    }
}
