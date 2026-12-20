import Foundation
import Security

/// The app's default Keychain access group is intentionally separate from the
/// App Group used for device state, widgets, and intents.
public protocol CredentialStore {
    func read(account: String) -> String?
    func save(_ credential: String, account: String) -> Bool
    func clear(account: String)
}

public struct CredentialKeychain: CredentialStore {
    public enum Scope { case management, device }
    private let scope: Scope

    public init(_ scope: Scope) { self.scope = scope }

    private func query(_ account: String) -> [String: Any] {
        var query: [String: Any] = [
            kSecClass as String: kSecClassGenericPassword,
            kSecAttrService as String: scope == .management ? "com.orbipin.management" : "com.orbipin.device",
            kSecAttrAccount as String: account,
            kSecUseDataProtectionKeychain as String: true
        ]
        if scope == .device {
            query[kSecAttrAccessGroup as String] = SharedStore.appGroupIdentifier
        }
        return query
    }

    public func read(account: String) -> String? {
        var attributes = query(account)
        attributes[kSecReturnData as String] = true
        attributes[kSecMatchLimit as String] = kSecMatchLimitOne
        var result: CFTypeRef?
        guard SecItemCopyMatching(attributes as CFDictionary, &result) == errSecSuccess,
              let bytes = result as? Data else { return nil }
        return String(data: bytes, encoding: .utf8)
    }

    public func save(_ credential: String, account: String) -> Bool {
        let item = query(account)
        var values: [String: Any] = [kSecValueData as String: Data(credential.utf8)]
        values[kSecAttrAccessible as String] = scope == .device
            ? kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly
            : kSecAttrAccessibleWhenUnlockedThisDeviceOnly
        let status = SecItemAdd(item.merging(values) { _, new in new } as CFDictionary, nil)
        if status == errSecDuplicateItem {
            return SecItemUpdate(item as CFDictionary, values as CFDictionary) == errSecSuccess
        }
        return status == errSecSuccess
    }

    public func clear(account: String) {
        SecItemDelete(query(account) as CFDictionary)
    }
}
