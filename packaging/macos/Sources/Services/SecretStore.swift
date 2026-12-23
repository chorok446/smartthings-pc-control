import Foundation
import Security

enum SecretStore {
    private static var query: [String: Any] {
        [
            kSecClass as String: kSecClassGenericPassword,
            kSecAttrService as String: Bundle.main.bundleIdentifier ?? "SmartThingsPCControl",
            kSecAttrAccount as String: "X-PC-Secret",
        ]
    }

    static func read() throws -> String? {
        var request = query
        request[kSecReturnData as String] = true
        var result: CFTypeRef?
        let code = SecItemCopyMatching(request as CFDictionary, &result)
        if code == errSecItemNotFound { return nil }
        guard code == errSecSuccess, let data = result as? Data,
              let secret = String(data: data, encoding: .utf8) else {
            throw NSError(domain: NSOSStatusErrorDomain, code: Int(code))
        }
        return secret
    }

    static func save(_ secret: String) throws {
        let value = [kSecValueData as String: Data(secret.utf8)]
        var code = SecItemUpdate(query as CFDictionary, value as CFDictionary)
        if code == errSecItemNotFound {
            code = SecItemAdd(query.merging(value) { _, new in new } as CFDictionary, nil)
        }
        guard code == errSecSuccess else {
            throw NSError(domain: NSOSStatusErrorDomain, code: Int(code))
        }
    }
}
