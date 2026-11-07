package animalsos.auth

import platform.Security.errSecItemNotFound
import platform.Security.errSecSuccess

interface IosSecureSessionAccess {
    fun readRecord(): IosSecureSessionRecord
    fun writeRecord(value: String): Int
    fun removeRecord(): Int
}

class IosSecureSessionRecord(val status: Int, val value: String?)

internal class IosSecureSessionStore(private val access: IosSecureSessionAccess) : SecureSessionStore {
    override fun read(): String? {
        val result = access.readRecord()
        return when (result.status) {
            errSecItemNotFound -> null
            errSecSuccess -> checkNotNull(result.value) { "Missing Keychain data" }
            else -> error("Keychain read failed: ${result.status}")
        }
    }

    override fun write(value: String) {
        val status = access.writeRecord(value)
        check(status == errSecSuccess) { "Keychain write failed: $status" }
    }

    override fun clear() {
        val status = access.removeRecord()
        check(status == errSecSuccess) { "Keychain removal failed: $status" }
    }
}
