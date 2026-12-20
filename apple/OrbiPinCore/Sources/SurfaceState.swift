import Foundation

/// Orders live deltas relative to the snapshot request that can overlap them.
/// Tombstones prevent a late update from resurrecting a completed activity.
struct SurfaceState {
    private(set) var surfaces: [Surface]
    private var endedVersions: [String: Int] = [:]
    private var touched: Set<String>?

    init(_ cached: [Surface] = []) {
        surfaces = cached.filter(\.isActive)
    }

    mutating func beginRefresh() { touched = [] }
    mutating func cancelRefresh() { touched = nil }

    mutating func replace(with snapshot: [Surface]) {
        let updated = touched ?? []
        touched = nil
        let incoming = Set(snapshot.map(\.id))
        for old in surfaces where !incoming.contains(old.id) && !updated.contains(old.id) {
            endedVersions[old.id] = old.version
        }
        surfaces.removeAll { !incoming.contains($0.id) && !updated.contains($0.id) }
        for item in snapshot {
            // Metadata such as paused and locations can change without a view version.
            if updated.contains(item.id),
               let current = surfaces.first(where: { $0.id == item.id }),
               current.version >= item.version { continue }
            apply(item)
        }
    }

    /// A successful PATCH/DELETE is authoritative even when a subsequent
    /// snapshot fails. Apply it to all variants and protect against older pulls.
    mutating func applyConfirmedChange(to cardID: String, change: CardChange?) {
        for var surface in surfaces where surface.cardIdentity == cardID {
            if let paused = change?.paused { surface.paused = paused }
            if let locations = change?.locations { surface.locations = locations }
            apply(surface, ended: change == nil)
        }
    }

    @discardableResult
    mutating func apply(_ item: Surface, ended: Bool = false) -> Bool {
        guard item.version > (endedVersions[item.id] ?? -1) else { return false }
        let index = surfaces.firstIndex { $0.id == item.id }
        if let index, surfaces[index].version > item.version { return false }
        touched?.insert(item.id)
        if ended || !item.isActive {
            endedVersions[item.id] = item.version
            if let index { surfaces.remove(at: index) }
        } else {
            endedVersions.removeValue(forKey: item.id)
            if let index {
                guard surfaces[index] != item else { return false }
                surfaces[index] = item
            } else {
                surfaces.append(item)
            }
        }
        return true
    }
}
