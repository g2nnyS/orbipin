import Foundation

/// Presentation variants a `ViewDocument` can describe. If a variant is absent,
/// the document's `root` node is used instead.
public enum ViewVariant: String, CaseIterable, Hashable, Sendable {
    case widgetSmall
    case widgetMedium
    case widgetLarge
    case widgetExtraLarge
    case lockScreen
    case islandMinimal
    case islandCompact
    case islandExpanded
    case menuBar
}

public enum SemanticColor: String, Codable, Hashable, Sendable {
    case text
    case muted
    case brand
    case accent
    case success
    case warning
    case danger
}

public enum TextStyle: String, Codable, Hashable, Sendable {
    case title
    case body
    case caption
    case code
}

public enum FontWeight: String, Codable, Hashable, Sendable {
    case regular
    case medium
    case semibold
}

public enum NodeAlign: String, Codable, Hashable, Sendable {
    case leading
    case center
    case trailing
}

public enum StackDirection: String, Codable, Hashable, Sendable {
    case vertical
    case horizontal
}

public enum TimerDirection: String, Codable, Hashable, Sendable {
    case down
    case up
}

public enum GaugeStyle: String, Codable, Hashable, Sendable {
    case circular
    case linear
}

public enum BadgeTone: String, Codable, Hashable, Sendable {
    case neutral
    case brand
    case success
    case warning
    case danger
}

public enum SymbolSize: String, Codable, Hashable, Sendable {
    case small
    case medium
    case large
}

public enum ActionButtonStyle: String, Codable, Hashable, Sendable {
    case primary
    case secondary
    case plain
}

// MARK: - Node payloads

public struct StackNode: Codable, Equatable, Hashable, Sendable {
    public var direction: StackDirection?
    public var gap: Int?
    public var align: NodeAlign?
    public var children: [ViewNode]

    public init(
        direction: StackDirection? = nil,
        gap: Int? = nil,
        align: NodeAlign? = nil,
        children: [ViewNode] = []
    ) {
        self.direction = direction
        self.gap = gap
        self.align = align
        self.children = children
    }

    public var resolvedDirection: StackDirection { direction ?? .vertical }
    public var resolvedGap: Int { gap ?? 0 }
    public var resolvedAlign: NodeAlign { align ?? .leading }
}

public struct TextNode: Codable, Equatable, Hashable, Sendable {
    public var text: String
    public var style: TextStyle?
    public var weight: FontWeight?
    public var color: SemanticColor?
    public var align: NodeAlign?
    public var maxLines: Int?

    public init(
        text: String,
        style: TextStyle? = nil,
        weight: FontWeight? = nil,
        color: SemanticColor? = nil,
        align: NodeAlign? = nil,
        maxLines: Int? = nil
    ) {
        self.text = text
        self.style = style
        self.weight = weight
        self.color = color
        self.align = align
        self.maxLines = maxLines
    }

    public var resolvedStyle: TextStyle { style ?? .body }
    public var resolvedWeight: FontWeight { weight ?? .regular }
    public var resolvedColor: SemanticColor { color ?? .text }
    public var resolvedAlign: NodeAlign { align ?? .leading }
    public var resolvedMaxLines: Int? {
        guard let maxLines else { return nil }
        return min(max(maxLines, 1), 3)
    }
}

public struct SymbolNode: Codable, Equatable, Hashable, Sendable {
    public var name: String
    public var size: SymbolSize?
    public var color: SemanticColor?

    public init(name: String, size: SymbolSize? = nil, color: SemanticColor? = nil) {
        self.name = name
        self.size = size
        self.color = color
    }

    public var resolvedSize: SymbolSize { size ?? .medium }
    public var resolvedColor: SemanticColor { color ?? .text }
}

public struct TimerNode: Codable, Equatable, Hashable, Sendable {
    public var target: String
    public var direction: TimerDirection?
    public var style: TextStyle?
    public var weight: FontWeight?
    public var color: SemanticColor?

    public init(
        target: String,
        direction: TimerDirection? = nil,
        style: TextStyle? = nil,
        weight: FontWeight? = nil,
        color: SemanticColor? = nil
    ) {
        self.target = target
        self.direction = direction
        self.style = style
        self.weight = weight
        self.color = color
    }

    public var resolvedDirection: TimerDirection { direction ?? .down }
    public var resolvedStyle: TextStyle { style ?? .body }
    public var resolvedWeight: FontWeight { weight ?? .regular }
    public var resolvedColor: SemanticColor { color ?? .text }
    public var targetDate: Date? { ServerDate.parse(target) }
}

public struct ProgressNode: Codable, Equatable, Hashable, Sendable {
    public var value: Double
    public var color: SemanticColor?

    public init(value: Double, color: SemanticColor? = nil) {
        self.value = value
        self.color = color
    }

    public var resolvedColor: SemanticColor { color ?? .text }
    public var clampedValue: Double { min(max(value, 0), 1) }
}

public struct GaugeNode: Codable, Equatable, Hashable, Sendable {
    public var value: Double
    public var style: GaugeStyle?
    public var color: SemanticColor?

    public init(value: Double, style: GaugeStyle? = nil, color: SemanticColor? = nil) {
        self.value = value
        self.style = style
        self.color = color
    }

    public var resolvedStyle: GaugeStyle { style ?? .circular }
    public var resolvedColor: SemanticColor { color ?? .text }
    public var clampedValue: Double { min(max(value, 0), 1) }
}

public struct BadgeNode: Codable, Equatable, Hashable, Sendable {
    public var text: String
    public var tone: BadgeTone?

    public init(text: String, tone: BadgeTone? = nil) {
        self.text = text
        self.tone = tone
    }

    public var resolvedTone: BadgeTone { tone ?? .neutral }
}

public struct ButtonNode: Codable, Equatable, Hashable, Sendable {
    public var label: String
    public var actionId: String
    public var params: [String: String]?
    public var style: ActionButtonStyle?
    public var symbol: String?
    public var disabled: Bool?

    public init(
        label: String,
        actionId: String,
        params: [String: String]? = nil,
        style: ActionButtonStyle? = nil,
        symbol: String? = nil,
        disabled: Bool? = nil
    ) {
        self.label = label
        self.actionId = actionId
        self.params = params
        self.style = style
        self.symbol = symbol
        self.disabled = disabled
    }

    public var resolvedStyle: ActionButtonStyle { style ?? .secondary }
    public var isDisabled: Bool { disabled ?? false }
}

public struct ToggleNode: Codable, Equatable, Hashable, Sendable {
    public var label: String
    public var isOn: Bool
    public var actionId: String
    public var params: [String: String]?
    public var symbol: String?

    public init(
        label: String,
        isOn: Bool,
        actionId: String,
        params: [String: String]? = nil,
        symbol: String? = nil
    ) {
        self.label = label
        self.isOn = isOn
        self.actionId = actionId
        self.params = params
        self.symbol = symbol
    }
}

public struct LinkNode: Codable, Equatable, Hashable, Sendable {
    public var label: String
    public var url: String
    public var symbol: String?

    public init(label: String, url: String, symbol: String? = nil) {
        self.label = label
        self.url = url
        self.symbol = symbol
    }

    public var resolvedURL: URL? {
        guard let url = URL(string: url), let scheme = url.scheme, !scheme.isEmpty else { return nil }
        return url
    }
}

// MARK: - Node

public enum ViewNode: Equatable, Hashable, Sendable {
    case stack(StackNode)
    case spacer
    case divider
    case text(TextNode)
    case symbol(SymbolNode)
    case timer(TimerNode)
    case progress(ProgressNode)
    case gauge(GaugeNode)
    case badge(BadgeNode)
    case button(ButtonNode)
    case toggle(ToggleNode)
    case link(LinkNode)
}

extension ViewNode: Codable {
    private enum CodingKeys: String, CodingKey {
        case type
    }

    public init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        let type = try container.decode(String.self, forKey: .type)
        switch type {
        case "stack":
            self = .stack(try StackNode(from: decoder))
        case "spacer":
            self = .spacer
        case "divider":
            self = .divider
        case "text":
            self = .text(try TextNode(from: decoder))
        case "symbol":
            self = .symbol(try SymbolNode(from: decoder))
        case "timer":
            self = .timer(try TimerNode(from: decoder))
        case "progress":
            self = .progress(try ProgressNode(from: decoder))
        case "gauge":
            self = .gauge(try GaugeNode(from: decoder))
        case "badge":
            self = .badge(try BadgeNode(from: decoder))
        case "button":
            self = .button(try ButtonNode(from: decoder))
        case "toggle":
            self = .toggle(try ToggleNode(from: decoder))
        case "link":
            self = .link(try LinkNode(from: decoder))
        default:
            throw DecodingError.dataCorruptedError(
                forKey: .type,
                in: container,
                debugDescription: "Unsupported node type: \(type)"
            )
        }
    }

    public func encode(to encoder: Encoder) throws {
        var container = encoder.container(keyedBy: CodingKeys.self)
        switch self {
        case .stack(let node):
            try container.encode("stack", forKey: .type)
            try node.encode(to: encoder)
        case .spacer:
            try container.encode("spacer", forKey: .type)
        case .divider:
            try container.encode("divider", forKey: .type)
        case .text(let node):
            try container.encode("text", forKey: .type)
            try node.encode(to: encoder)
        case .symbol(let node):
            try container.encode("symbol", forKey: .type)
            try node.encode(to: encoder)
        case .timer(let node):
            try container.encode("timer", forKey: .type)
            try node.encode(to: encoder)
        case .progress(let node):
            try container.encode("progress", forKey: .type)
            try node.encode(to: encoder)
        case .gauge(let node):
            try container.encode("gauge", forKey: .type)
            try node.encode(to: encoder)
        case .badge(let node):
            try container.encode("badge", forKey: .type)
            try node.encode(to: encoder)
        case .button(let node):
            try container.encode("button", forKey: .type)
            try node.encode(to: encoder)
        case .toggle(let node):
            try container.encode("toggle", forKey: .type)
            try node.encode(to: encoder)
        case .link(let node):
            try container.encode("link", forKey: .type)
            try node.encode(to: encoder)
        }
    }
}

// MARK: - Variants & document

public struct ViewVariants: Codable, Equatable, Hashable, Sendable {
    public var widgetSmall: ViewNode?
    public var widgetMedium: ViewNode?
    public var widgetLarge: ViewNode?
    public var widgetExtraLarge: ViewNode?
    public var lockScreen: ViewNode?
    public var islandMinimal: ViewNode?
    public var islandCompact: ViewNode?
    public var islandExpanded: ViewNode?
    public var menuBar: ViewNode?

    public init(
        widgetSmall: ViewNode? = nil,
        widgetMedium: ViewNode? = nil,
        widgetLarge: ViewNode? = nil,
        widgetExtraLarge: ViewNode? = nil,
        lockScreen: ViewNode? = nil,
        islandMinimal: ViewNode? = nil,
        islandCompact: ViewNode? = nil,
        islandExpanded: ViewNode? = nil,
        menuBar: ViewNode? = nil
    ) {
        self.widgetSmall = widgetSmall
        self.widgetMedium = widgetMedium
        self.widgetLarge = widgetLarge
        self.widgetExtraLarge = widgetExtraLarge
        self.lockScreen = lockScreen
        self.islandMinimal = islandMinimal
        self.islandCompact = islandCompact
        self.islandExpanded = islandExpanded
        self.menuBar = menuBar
    }

    public subscript(variant: ViewVariant) -> ViewNode? {
        switch variant {
        case .widgetSmall: return widgetSmall
        case .widgetMedium: return widgetMedium
        case .widgetLarge: return widgetLarge
        case .widgetExtraLarge: return widgetExtraLarge
        case .lockScreen: return lockScreen
        case .islandMinimal: return islandMinimal
        case .islandCompact: return islandCompact
        case .islandExpanded: return islandExpanded
        case .menuBar: return menuBar
        }
    }
}

public struct ViewDocument: Codable, Equatable, Hashable, Sendable {
    public var version: Int
    public var root: ViewNode
    public var variants: ViewVariants?

    public init(version: Int = 1, root: ViewNode, variants: ViewVariants? = nil) {
        self.version = version
        self.root = root
        self.variants = variants
    }

    /// Returns the node for a presentation variant, falling back to `root` when the
    /// variant is not provided by the publisher.
    public func node(for variant: ViewVariant) -> ViewNode {
        variants?[variant] ?? root
    }
}
