import Foundation
import OrbiPinCore
import WidgetKit

struct OrbiPinWidgetEntry: TimelineEntry {
    enum Status: Equatable {
        case surface
        case placeholder
        case unpaired
        case empty
        case ended
    }

    let date: Date
    let surface: Surface?
    let status: Status
}

struct OrbiPinTimelineProvider: AppIntentTimelineProvider {
    func placeholder(in context: Context) -> OrbiPinWidgetEntry {
        OrbiPinWidgetEntry(date: Date(), surface: nil, status: .placeholder)
    }

    func snapshot(for configuration: OrbiPinWidgetConfigurationIntent, in context: Context) async -> OrbiPinWidgetEntry {
        let targetId = configuration.surface?.id
        if context.isPreview {
            // No network for gallery previews: use the App Group cache only.
            let cached = SharedStore.shared.activeSurfaces()
            return resolve(surfaces: cached, targetId: targetId, serverConfirmed: false, isPreview: true)
        }
        return await loadEntry(targetId: targetId, timeout: 3)
    }

    func timeline(for configuration: OrbiPinWidgetConfigurationIntent, in context: Context) async -> Timeline<OrbiPinWidgetEntry> {
        let entry = await loadEntry(targetId: configuration.surface?.id, timeout: 6)
        if let surface = entry.surface {
            // Widgets cannot load remote images asynchronously; prefetch into the shared cache.
            await ImageCache.shared.prefetch(urls: surface.view.imageURLs(), timeout: 2.5)
        }
        let next = Date().addingTimeInterval(15 * 60)
        return Timeline(entries: [entry], policy: .after(next))
    }

    private func loadEntry(targetId: String?, timeout: TimeInterval) async -> OrbiPinWidgetEntry {
        let store = SharedStore.shared
        guard let baseURL = store.serverURL, let token = store.deviceToken else {
            return OrbiPinWidgetEntry(date: Date(), surface: nil, status: .unpaired)
        }
        let client = OrbiPinClient(baseURL: baseURL, token: token, timeout: timeout)
        do {
            let snapshot = try await client.deviceState()
            let active = snapshot.surfaces.filter { $0.isActive }
            store.saveSurfaces(active)
            return resolve(surfaces: active, targetId: targetId, serverConfirmed: true, isPreview: false)
        } catch {
            let cached = store.activeSurfaces()
            return resolve(surfaces: cached, targetId: targetId, serverConfirmed: false, isPreview: false)
        }
    }

    private func resolve(
        surfaces: [Surface],
        targetId: String?,
        serverConfirmed: Bool,
        isPreview: Bool
    ) -> OrbiPinWidgetEntry {
        let active = surfaces.filter { $0.isActive }
        let now = Date()
        if let targetId {
            if let match = active.first(where: { $0.id == targetId }) {
                return OrbiPinWidgetEntry(date: now, surface: match, status: .surface)
            }
            return OrbiPinWidgetEntry(
                date: now,
                surface: nil,
                status: serverConfirmed ? .ended : (isPreview ? .placeholder : .empty)
            )
        }
        if let first = active.first {
            return OrbiPinWidgetEntry(date: now, surface: first, status: .surface)
        }
        return OrbiPinWidgetEntry(date: now, surface: nil, status: isPreview ? .placeholder : .empty)
    }
}
