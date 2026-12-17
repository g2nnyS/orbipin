import SwiftUI
import WidgetKit

@main
struct OrbiPinWidgetBundle: WidgetBundle {
    var body: some Widget {
        OrbiPinSurfaceWidget()
        OrbiPinLiveActivityWidget()
    }
}
