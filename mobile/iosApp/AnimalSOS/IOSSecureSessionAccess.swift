import ComposeApp
import Foundation
import Security

final class IOSSecureSessionAccess: NSObject, IosSecureSessionAccess {
    private let name: String
    private let defaults = UserDefaults.standard

    init(name: String = "mobile-session-v1") {
        self.name = name
    }

    private var installMarker: String { "dev.animalsos.\(name).installed" }

    private var query: [String: Any] {
        // A generic password is nonsynchronizable unless explicitly opted in.
        [
            kSecClass as String: kSecClassGenericPassword,
            kSecAttrService as String: "dev.animalsos.session",
            kSecAttrAccount as String: name,
        ]
    }

    func readRecord() -> IosSecureSessionRecord {
        // Keychain entries can outlive an app installation.
        guard defaults.bool(forKey: installMarker) else {
            let status = removeRecord()
            return IosSecureSessionRecord(status: status == errSecSuccess ? errSecItemNotFound : status, value: nil)
        }
        var attributes = query
        attributes[kSecReturnData as String] = true
        var result: CFTypeRef?
        let status = SecItemCopyMatching(attributes as CFDictionary, &result)
        guard status == errSecSuccess else {
            return IosSecureSessionRecord(status: status, value: nil)
        }
        guard let data = result as? Data, let value = String(data: data, encoding: .utf8) else {
            return IosSecureSessionRecord(status: errSecDecode, value: nil)
        }
        return IosSecureSessionRecord(status: errSecSuccess, value: value)
    }

    func writeRecord(value: String) -> Int32 {
        let data = Data(value.utf8)
        let update = [kSecValueData as String: data]
        var status = SecItemUpdate(query as CFDictionary, update as CFDictionary)
        if status == errSecItemNotFound {
            var attributes = query
            attributes[kSecValueData as String] = data
            attributes[kSecAttrAccessible as String] = kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly
            status = SecItemAdd(attributes as CFDictionary, nil)
        }
        if status == errSecSuccess {
            defaults.set(true, forKey: installMarker)
        }
        return status
    }

    func removeRecord() -> Int32 {
        let status = SecItemDelete(query as CFDictionary)
        return status == errSecItemNotFound ? errSecSuccess : status
    }
}
