import AppKit
import OrbiPinCore
import OrbiPinUI
import SwiftUI

@main
struct OrbiPinMacApp: App {
    @StateObject private var model = MacModel()

    var body: some Scene {
        Window("OrbiPin", id: "main") {
            MacRootView(model: model)
                .onAppear { model.start() }
        }
        .defaultSize(width: 440, height: 740)

        MenuBarExtra {
            MacMenuBarMenu(model: model)
        } label: {
            MacMenuBarLabel(model: model)
        }
    }
}
