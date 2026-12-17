import OrbiPinCore
import SwiftUI

struct NodeView: View {
    let node: ViewNode
    let surfaceId: String
    let palette: OrbiPalette
    let interaction: OrbiPinInteraction
    let inHorizontalStack: Bool

    @ViewBuilder
    var body: some View {
        switch node {
        case .stack(let stack):
            stackView(stack)
        case .spacer:
            Spacer(minLength: 0)
        case .divider:
            Divider()
        case .text(let text):
            textView(text)
        case .symbol(let symbol):
            symbolView(symbol)
        case .timer(let timer):
            TimerView(node: timer, palette: palette)
        case .progress(let progress):
            progressView(progress)
        case .gauge(let gauge):
            gaugeView(gauge)
        case .badge(let badge):
            badgeView(badge)
        case .button(let button):
            buttonView(button)
        case .toggle(let toggle):
            toggleView(toggle)
        case .link(let link):
            linkView(link)
        }
    }

    // MARK: - Layout

    @ViewBuilder
    private func stackView(_ stack: StackNode) -> some View {
        let spacing = CGFloat(stack.resolvedGap)
        if stack.resolvedDirection == .horizontal {
            HStack(alignment: OrbiTypography.verticalAlignment(stack.resolvedAlign), spacing: spacing) {
                ForEach(Array(stack.children.enumerated()), id: \.offset) { _, child in
                    NodeView(
                        node: child,
                        surfaceId: surfaceId,
                        palette: palette,
                        interaction: interaction,
                        inHorizontalStack: true
                    )
                }
            }
        } else {
            VStack(alignment: OrbiTypography.horizontalAlignment(stack.resolvedAlign), spacing: spacing) {
                ForEach(Array(stack.children.enumerated()), id: \.offset) { _, child in
                    NodeView(
                        node: child,
                        surfaceId: surfaceId,
                        palette: palette,
                        interaction: interaction,
                        inHorizontalStack: false
                    )
                }
            }
        }
    }

    // MARK: - Text & symbols

    @ViewBuilder
    private func textView(_ node: TextNode) -> some View {
        let base = Text(node.text)
            .font(OrbiTypography.font(style: node.resolvedStyle, weight: node.resolvedWeight))
            .foregroundStyle(palette.color(for: node.resolvedColor))
            .multilineTextAlignment(OrbiTypography.textAlignment(node.resolvedAlign))
            .lineLimit(node.resolvedMaxLines)
        if let align = node.align, !inHorizontalStack {
            base.frame(maxWidth: .infinity, alignment: OrbiTypography.alignment(align))
        } else {
            base
        }
    }

    @ViewBuilder
    private func symbolView(_ node: SymbolNode) -> some View {
        Image(systemName: node.name)
            .font(OrbiTypography.symbolFont(node.resolvedSize))
            .foregroundStyle(palette.color(for: node.resolvedColor))
    }

    // MARK: - Progress & gauge

    @ViewBuilder
    private func progressView(_ node: ProgressNode) -> some View {
        ProgressView(value: node.clampedValue)
            .progressViewStyle(.linear)
            .tint(palette.color(for: node.resolvedColor))
    }

    @ViewBuilder
    private func gaugeView(_ node: GaugeNode) -> some View {
        let percent = Text("\(Int((node.clampedValue * 100).rounded()))%")
        switch node.resolvedStyle {
        case .circular:
            Gauge(value: node.clampedValue) {
                EmptyView()
            } currentValueLabel: {
                percent
            }
            .gaugeStyle(.accessoryCircularCapacity)
            .tint(palette.color(for: node.resolvedColor))
        case .linear:
            Gauge(value: node.clampedValue) {
                EmptyView()
            } currentValueLabel: {
                percent
            }
            .gaugeStyle(.linearCapacity)
            .tint(palette.color(for: node.resolvedColor))
        }
    }

    // MARK: - Badge

    @ViewBuilder
    private func badgeView(_ node: BadgeNode) -> some View {
        let tone = node.resolvedTone
        let tint = palette.color(for: tone)
        Text(node.text)
            .font(.system(.caption, design: .default, weight: .medium))
            .lineLimit(1)
            .foregroundStyle(tone == .neutral ? palette.text : tint)
            .padding(.horizontal, 8)
            .padding(.vertical, 3)
            .background(tint.opacity(0.15), in: Capsule())
    }

    // MARK: - Interactive primitives

    @ViewBuilder
    private func buttonView(_ node: ButtonNode) -> some View {
        if let builder = interaction.button {
            builder(node, surfaceId)
                .disabled(node.isDisabled)
                .opacity(node.isDisabled ? 0.45 : 1)
        } else {
            Button {
            } label: {
                OrbiPinButtonLabel(node: node, palette: palette)
            }
            .orbiButtonStyle(node.resolvedStyle, palette: palette)
            .opacity(node.isDisabled ? 0.45 : 1)
            .allowsHitTesting(false)
        }
    }

    @ViewBuilder
    private func toggleView(_ node: ToggleNode) -> some View {
        if let builder = interaction.toggle {
            builder(node, surfaceId)
        } else {
            Toggle(isOn: .constant(node.isOn)) {
                OrbiPinToggleLabel(node: node, palette: palette)
            }
            .toggleStyle(.switch)
            .tint(palette.brand)
            .allowsHitTesting(false)
        }
    }

    @ViewBuilder
    private func linkView(_ node: LinkNode) -> some View {
        if let url = node.resolvedURL {
            Link(destination: url) {
                HStack(spacing: 4) {
                    if let symbol = node.symbol, !symbol.isEmpty {
                        Image(systemName: symbol)
                            .accessibilityHidden(true)
                    }
                    Text(node.label)
                        .lineLimit(1)
                }
                .font(.system(.subheadline, design: .default, weight: .medium))
                .foregroundStyle(palette.brand)
            }
        } else {
            Text(node.label)
                .font(.system(.subheadline, design: .default, weight: .medium))
                .foregroundStyle(palette.muted)
                .lineLimit(1)
        }
    }
}

/// Native ticking timer text: countdown or count-up driven by the system, no polling.
struct TimerView: View {
    let node: TimerNode
    let palette: OrbiPalette

    var body: some View {
        Group {
            if let target = node.targetDate {
                timerText(target: target)
            } else {
                Text(verbatim: "--:--")
                    .foregroundStyle(palette.muted)
            }
        }
        .font(OrbiTypography.font(style: node.resolvedStyle, weight: node.resolvedWeight))
        .foregroundStyle(palette.color(for: node.resolvedColor))
        .monospacedDigit()
    }

    @ViewBuilder
    private func timerText(target: Date) -> some View {
        let now = Date()
        if node.resolvedDirection == .down {
            let lower = min(now, target)
            Text(
                timerInterval: lower...target,
                countsDown: true,
                showsHours: target.timeIntervalSince(lower) >= 3600
            )
        } else {
            let lower = min(target, now)
            Text(
                timerInterval: lower...Date.distantFuture,
                countsDown: false,
                showsHours: true
            )
        }
    }
}
