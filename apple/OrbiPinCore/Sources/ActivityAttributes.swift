#if os(iOS)
import ActivityKit
import Foundation

/// Live Activity attributes shared by the app and the widget extension.
///
/// The nested `ContentState` is encoded with Swift's default synthesized Codable
/// implementation so its JSON keys (`surfaceId`, `version`, `title`, `view`,
/// `updatedAt`) match the server's APNs `content-state` payload exactly. Do not
/// attach a custom encoding strategy (for example a date strategy).
public struct OrbiPinActivityAttributes: ActivityAttributes {
    public struct ContentState: Codable, Hashable, Sendable {
        public var surfaceId: String
        public var version: Int
        public var title: String
        public var view: ViewDocument
        public var updatedAt: String

        public init(
            surfaceId: String,
            version: Int,
            title: String,
            view: ViewDocument,
            updatedAt: String
        ) {
            self.surfaceId = surfaceId
            self.version = version
            self.title = title
            self.view = view
            self.updatedAt = updatedAt
        }
    }

    public var surfaceId: String

    public init(surfaceId: String) {
        self.surfaceId = surfaceId
    }
}
#endif
