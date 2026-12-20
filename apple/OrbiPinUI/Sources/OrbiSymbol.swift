import SwiftUI
#if canImport(UIKit)
import UIKit
#elseif canImport(AppKit)
import AppKit
#endif

/// A server may publish an SF Symbol introduced after the user's OS release.
/// Check the local catalog instead of relying on a syntax check or an allowlist.
public enum OrbiSymbol {
    public static func name(_ candidate: String?, fallback: String = "questionmark.square.dashed") -> String {
        guard let candidate, !candidate.isEmpty else { return fallback }
        #if canImport(UIKit)
        let available = UIImage(systemName: candidate) != nil
        #else
        let available = NSImage(systemSymbolName: candidate, accessibilityDescription: nil) != nil
        #endif
        return available ? candidate : fallback
    }
}
