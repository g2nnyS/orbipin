import OrbiPinCore
import OrbiPinUI
import SwiftUI

enum AppStyle {
    static let brand = OrbiPalette.standard.brand
    static let surface = OrbiPalette.cardBackground
    #if os(iOS)
    static let canvas = Color(.systemGroupedBackground)
    #else
    static let canvas = Color(nsColor: .windowBackgroundColor)
    #endif
}

enum Clipboard {
    static func copy(_ text: String, sensitive: Bool = false) {
        #if os(iOS)
        if sensitive {
            UIPasteboard.general.setItems([["public.utf8-plain-text": text]],
                                          options: [.expirationDate: Date().addingTimeInterval(600)])
        } else {
            UIPasteboard.general.string = text
        }
        #else
        NSPasteboard.general.clearContents()
        NSPasteboard.general.setString(text, forType: .string)
        if sensitive {
            let revision = NSPasteboard.general.changeCount
            DispatchQueue.main.asyncAfter(deadline: .now() + 600) {
                if NSPasteboard.general.changeCount == revision { NSPasteboard.general.clearContents() }
            }
        }
        #endif
    }
}
