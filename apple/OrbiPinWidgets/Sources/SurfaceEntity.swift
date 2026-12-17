import AppIntents
import Foundation
import OrbiPinCore

struct SurfaceEntity: AppEntity {
    let id: String
    let title: String

    static let typeDisplayRepresentation: TypeDisplayRepresentation = TypeDisplayRepresentation(
        name: LocalizedStringResource("entity.card.type")
    )

    static var defaultQuery = SurfaceEntityQuery()

    var displayRepresentation: DisplayRepresentation {
        DisplayRepresentation(title: "\(title)")
    }

    init(id: String, title: String) {
        self.id = id
        self.title = title
    }

    init(surface: Surface) {
        self.id = surface.id
        self.title = surface.title
    }
}

struct SurfaceEntityQuery: EntityQuery {
    func entities(for identifiers: [String]) async throws -> [SurfaceEntity] {
        let surfaces = await loadSurfaces()
        let byId = Dictionary(surfaces.map { ($0.id, $0) }, uniquingKeysWith: { first, _ in first })
        return identifiers.compactMap { byId[$0] }.map(SurfaceEntity.init(surface:))
    }

    func suggestedEntities() async throws -> [SurfaceEntity] {
        let surfaces = await loadSurfaces()
        return surfaces.map(SurfaceEntity.init(surface:))
    }

    private func loadSurfaces() async -> [Surface] {
        let store = SharedStore.shared
        let cached = store.activeSurfaces()
        guard let baseURL = store.serverURL, let token = store.deviceToken else { return cached }
        let client = OrbiPinClient(baseURL: baseURL, token: token, timeout: 3)
        if let snapshot = try? await client.deviceState() {
            let active = snapshot.surfaces.filter { $0.isActive }
            store.saveSurfaces(active)
            return active
        }
        return cached
    }
}
