import AppIntents
import Foundation

struct OrbiPinWidgetConfigurationIntent: WidgetConfigurationIntent {
    static let title: LocalizedStringResource = LocalizedStringResource("widget.intent.title")

    @Parameter(title: LocalizedStringResource("widget.parameter.card"))
    var surface: SurfaceEntity?

    init() {}

    init(surface: SurfaceEntity?) {
        self.surface = surface
    }
}
