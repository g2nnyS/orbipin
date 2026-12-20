import Foundation

/// Credentials and cached state shared between the app, widget extension and
/// Live Activity intents through an App Group `UserDefaults` suite.
///
/// Security note: the device token is stored in the App Group container so the
/// widget extension can fetch state while the app is not running. See README for
/// the tradeoff compared with Keychain sharing.
public final class SharedStore: @unchecked Sendable {
    public static let appGroupIdentifier = "group.com.orbipin.app"
    public static let shared = SharedStore()

    private enum Keys {
        static let serverURL = "orbipin.serverURL"
        static let deviceToken = "orbipin.deviceToken"
        static let deviceId = "orbipin.deviceId"
        static let surfaces = "orbipin.cachedSurfaces"
        static let lastSyncAt = "orbipin.lastSyncAt"
        static let appPushToken = "orbipin.appPushToken"
        static let uploadedAppPushToken = "orbipin.uploadedAppPushToken"
        static let widgetPushToken = "orbipin.widgetPushToken"
        static let uploadedWidgetPushToken = "orbipin.uploadedWidgetPushToken"
    }

    private let defaults: UserDefaults
    private let lock = NSLock()

    public init(suiteName: String = SharedStore.appGroupIdentifier) {
        if let defaults = UserDefaults(suiteName: suiteName) {
            self.defaults = defaults
        } else {
            self.defaults = .standard
        }
    }

    public init(defaults: UserDefaults) {
        self.defaults = defaults
    }

    // MARK: - Pairing credentials

    public var serverURL: URL? {
        get {
            guard let raw = defaults.string(forKey: Keys.serverURL), !raw.isEmpty else { return nil }
            return URL(string: raw)
        }
        set {
            if let raw = newValue?.absoluteString, !raw.isEmpty {
                defaults.set(raw, forKey: Keys.serverURL)
            } else {
                defaults.removeObject(forKey: Keys.serverURL)
            }
        }
    }

    public var deviceToken: String? {
        get {
            guard let raw = defaults.string(forKey: Keys.deviceToken), !raw.isEmpty else { return nil }
            return raw
        }
        set {
            if let newValue, !newValue.isEmpty {
                defaults.set(newValue, forKey: Keys.deviceToken)
            } else {
                defaults.removeObject(forKey: Keys.deviceToken)
            }
        }
    }

    public var deviceId: String? {
        get { defaults.string(forKey: Keys.deviceId) }
        set {
            if let newValue, !newValue.isEmpty {
                defaults.set(newValue, forKey: Keys.deviceId)
            } else {
                defaults.removeObject(forKey: Keys.deviceId)
            }
        }
    }

    public var isPaired: Bool {
        serverURL != nil && deviceToken != nil && deviceId?.isEmpty == false
    }

    public func savePairing(serverURL: URL, token: String, deviceId: String) {
        if self.deviceId != deviceId || self.serverURL != serverURL || deviceToken != token {
            clearAll()
        }
        self.serverURL = serverURL
        self.deviceId = deviceId
        // Commit the token last so an extension never sees a new credential with old state.
        self.deviceToken = token
    }

    // MARK: - Push tokens (pending upload state)

    public var appPushToken: String? {
        get { defaults.string(forKey: Keys.appPushToken) }
        set { setOrRemove(newValue, forKey: Keys.appPushToken) }
    }

    public var uploadedAppPushToken: String? {
        get { defaults.string(forKey: Keys.uploadedAppPushToken) }
        set { setOrRemove(newValue, forKey: Keys.uploadedAppPushToken) }
    }

    public var widgetPushToken: String? {
        get { defaults.string(forKey: Keys.widgetPushToken) }
        set { setOrRemove(newValue, forKey: Keys.widgetPushToken) }
    }

    public var uploadedWidgetPushToken: String? {
        get { defaults.string(forKey: Keys.uploadedWidgetPushToken) }
        set { setOrRemove(newValue, forKey: Keys.uploadedWidgetPushToken) }
    }

    public func pendingAppPushToken() -> String? {
        guard let token = appPushToken, token != uploadedAppPushToken else { return nil }
        return token
    }

    public func pendingWidgetPushToken() -> String? {
        guard let token = widgetPushToken, token != uploadedWidgetPushToken else { return nil }
        return token
    }

    // MARK: - Cached surfaces

    public var lastSyncAt: Date? {
        get { defaults.object(forKey: Keys.lastSyncAt) as? Date }
        set {
            if let newValue {
                defaults.set(newValue, forKey: Keys.lastSyncAt)
            } else {
                defaults.removeObject(forKey: Keys.lastSyncAt)
            }
        }
    }

    public func saveSurfaces(_ surfaces: [Surface]) {
        lock.lock()
        defer { lock.unlock() }
        if let data = try? JSONEncoder().encode(surfaces) {
            defaults.set(data, forKey: Keys.surfaces)
        }
    }

    public func loadSurfaces() -> [Surface] {
        lock.lock()
        defer { lock.unlock() }
        guard let data = defaults.data(forKey: Keys.surfaces) else { return [] }
        return (try? JSONDecoder().decode([Surface].self, from: data)) ?? []
    }

    public func activeSurfaces() -> [Surface] {
        loadSurfaces().filter { $0.isActive }
    }

    public func upsertSurface(_ surface: Surface) {
        lock.lock()
        defer { lock.unlock() }
        var list = decodeLocked()
        if let index = list.firstIndex(where: { $0.id == surface.id }) {
            list[index] = surface
        } else {
            list.append(surface)
        }
        encodeLocked(list)
    }

    public func removeSurface(id: String) {
        lock.lock()
        defer { lock.unlock() }
        var list = decodeLocked()
        list.removeAll { $0.id == id }
        encodeLocked(list)
    }

    // MARK: - Lifecycle

    public func clearCredentials() {
        serverURL = nil
        deviceToken = nil
        deviceId = nil
        appPushToken = nil
        uploadedAppPushToken = nil
        widgetPushToken = nil
        uploadedWidgetPushToken = nil
    }

    public func clearAll() {
        clearCredentials()
        lock.lock()
        defer { lock.unlock() }
        defaults.removeObject(forKey: Keys.surfaces)
        defaults.removeObject(forKey: Keys.lastSyncAt)
    }

    // MARK: - Private

    private func setOrRemove(_ value: String?, forKey key: String) {
        if let value, !value.isEmpty {
            defaults.set(value, forKey: key)
        } else {
            defaults.removeObject(forKey: key)
        }
    }

    private func decodeLocked() -> [Surface] {
        guard let data = defaults.data(forKey: Keys.surfaces) else { return [] }
        return (try? JSONDecoder().decode([Surface].self, from: data)) ?? []
    }

    private func encodeLocked(_ surfaces: [Surface]) {
        if let data = try? JSONEncoder().encode(surfaces) {
            defaults.set(data, forKey: Keys.surfaces)
        }
    }
}
