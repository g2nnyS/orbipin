import Foundation

/// Derive a compact representation from document contents, never from the
/// program name. Keep this separate from protocol resolution and re-encoding.
public struct CompactLayout {
    private var symbol: String?
    private var texts: [TextNode] = []
    private var metric: NodeKind?
    private var control: NodeKind?

    public init(_ node: ViewNode) { collect(node) }

    private mutating func collect(_ node: ViewNode) {
        switch node.kind {
        case .symbol(let value):
            if symbol == nil { symbol = value.name }
        case .text(var value):
            guard texts.count < 2, !value.text.isEmpty else { return }
            value.style = texts.isEmpty ? .headline : .caption
            value.maxLines = 1
            texts.append(value)
        case .timer(var timer):
            timer.style = .subheadline
            metric = .timer(timer)
        case .progress, .gauge, .badge, .date:
            if metric == nil { metric = node.kind }
        case .button, .toggle:
            if control == nil { control = node.kind }
        default:
            for child in node.kind.children { collect(child) }
        }
    }

    public var icon: ViewNode {
        ViewNode(kind: .symbol(SymbolNode(name: symbol ?? "rectangle.stack.fill", size: .small)))
    }

    /// Keep the narrow trailing slot single-line, including for user-provided
    /// roots with multiple rows. A timer stays live using the native Text timer.
    public var trailing: ViewNode? {
        switch metric {
        case .timer(let value): return ViewNode(kind: .timer(value))
        case .gauge(let gauge): return percentage(gauge.clampedValue)
        case .progress(let progress): return percentage(progress.clampedValue)
        case .badge(let badge): return caption(badge.text)
        default: return texts.first.map { caption($0.text) }
        }
    }

    public var circular: ViewNode {
        switch metric {
        case .gauge(var gauge):
            gauge.style = .circular
            return ViewNode(kind: .gauge(gauge))
        case .progress(let progress):
            return ViewNode(kind: .gauge(GaugeNode(value: progress.clampedValue, color: progress.color)))
        default: return icon
        }
    }

    /// A small widget or lock screen can still offer the original action and
    /// parameters when the full document overflows. Do not invent new actions.
    public func summary(title: String, includeControl: Bool) -> ViewNode {
        let heading = texts.first ?? TextNode(text: title, style: .headline, maxLines: 1)
        var rows = [ViewNode(kind: .text(heading))]
        if let metric {
            rows.append(ViewNode(kind: metric))
        } else if texts.count > 1 {
            rows.append(ViewNode(kind: .text(texts[1])))
        }
        if includeControl, let control { rows.append(ViewNode(kind: control)) }
        return ViewNode(kind: .vstack(VStackNode(gap: 6, children: rows)))
    }

    private func percentage(_ value: Double) -> ViewNode {
        caption(value.formatted(.percent.precision(.fractionLength(0))))
    }

    private func caption(_ value: String) -> ViewNode {
        ViewNode(kind: .text(TextNode(text: value, style: .caption, weight: .semibold, maxLines: 1)))
    }
}

public extension ViewDocument {
    /// Explicit island regions take precedence. If the author provides none,
    /// give the system a single icon and a bounded metric instead of a full card.
    func compactNode(for variant: ViewVariant) -> ViewNode? {
        if let explicit = variants?[variant] { return explicit }
        let layout = CompactLayout(root)
        switch variant {
        case .islandMinimal: return layout.icon
        case .islandCompactLeading: return variants?.islandMinimal ?? layout.icon
        case .islandCompactTrailing:
            guard variants?.islandCompactLeading == nil, variants?.islandMinimal == nil else { return nil }
            return layout.trailing
        case .lockScreenCircular: return layout.circular
        case .lockScreenRectangular: return layout.summary(title: "", includeControl: false)
        default: return node(for: variant)
        }
    }
}
