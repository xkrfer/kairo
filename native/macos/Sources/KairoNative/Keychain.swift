import Foundation
import Security

let kairoKeychainService = "dev.kairo.app"

private func keychainBaseQuery(account: String) -> [String: Any] {
    return [
        kSecClass as String: kSecClassGenericPassword,
        kSecAttrService as String: kairoKeychainService,
        kSecAttrAccount as String: account,
    ]
}

/// Stores a secret for account under the fixed Kairo service name.
/// Returns 0 on success, non-zero on invalid input or Keychain failure.
/// Never logs the secret value.
func keychainSet(account: String, value: String) -> Int32 {
    guard !account.isEmpty, !value.isEmpty else {
        return -1
    }
    guard let data = value.data(using: .utf8) else {
        return -1
    }
    let query = keychainBaseQuery(account: account)
    let updateAttrs: [String: Any] = [
        kSecValueData as String: data,
    ]
    let updateStatus = SecItemUpdate(query as CFDictionary, updateAttrs as CFDictionary)
    if updateStatus == errSecSuccess {
        return 0
    }
    if updateStatus == errSecItemNotFound {
        var addQuery = query
        addQuery[kSecValueData as String] = data
        addQuery[kSecAttrAccessible as String] = kSecAttrAccessibleAfterFirstUnlock
        let addStatus = SecItemAdd(addQuery as CFDictionary, nil)
        return addStatus == errSecSuccess ? 0 : -2
    }
    return -2
}

/// Reads a secret for account. Returns (nil, nil) when not found.
/// The error string, when present, never contains the secret value.
func keychainLookup(account: String) -> (value: String?, error: String?) {
    guard !account.isEmpty else {
        return (nil, "keychain: invalid account")
    }
    let query: [String: Any] = [
        kSecClass as String: kSecClassGenericPassword,
        kSecAttrService as String: kairoKeychainService,
        kSecAttrAccount as String: account,
        kSecReturnData as String: true,
        kSecMatchLimit as String: kSecMatchLimitOne,
    ]
    var item: CFTypeRef?
    let status = SecItemCopyMatching(query as CFDictionary, &item)
    if status == errSecItemNotFound {
        return (nil, nil)
    }
    if status != errSecSuccess {
        return (nil, "keychain: read failed")
    }
    guard let data = item as? Data, let value = String(data: data, encoding: .utf8) else {
        return (nil, "keychain: invalid data")
    }
    return (value, nil)
}

/// Deletes a secret for account. A missing item is treated as success.
func keychainDelete(account: String) -> Int32 {
    guard !account.isEmpty else {
        return -1
    }
    let status = SecItemDelete(keychainBaseQuery(account: account) as CFDictionary)
    if status == errSecSuccess || status == errSecItemNotFound {
        return 0
    }
    return -2
}
