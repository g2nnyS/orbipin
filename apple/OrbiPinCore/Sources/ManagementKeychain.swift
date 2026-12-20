import Foundation
import Security

/// The app's default Keychain access group is intentionally separate from the
/// App Group used for device state, widgets, and intents.
public protocol ManagementCredentialStore {
    func read(account: String) -> String?
    func save(_ credential: String, account: String) -> Bool
    func clear(account: String)
}

public struct ManagementKeychain: ManagementCredentialStore {
    public init() {}

    private func query(_ account: String) -> [String: Any] {
        [
            kSecClass as String: kSecClassGenericPassword,
            kSecAttrService as String: "com.orbipin.management",
            kSecAttrAccount as String: account
        ]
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
        #if os(iOS)
        values[kSecAttrAccessible as String] = kSecAttrAccessibleWhenUnlockedThisDeviceOnly
        #endif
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
