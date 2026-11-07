package animalsos.auth

import android.content.Context
import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyProperties
import android.util.AtomicFile
import java.io.File
import java.io.FileNotFoundException
import java.security.KeyStore
import javax.crypto.Cipher
import javax.crypto.KeyGenerator
import javax.crypto.SecretKey
import javax.crypto.spec.GCMParameterSpec

fun createSecureSessionStore(context: Context): SecureSessionStore =
    AndroidSecureSessionStore(context, "mobile-session-v1")

internal class AndroidSecureSessionStore(context: Context, private val name: String) : SecureSessionStore {
    private val file = AtomicFile(File(context.noBackupFilesDir, name))
    private val keyStore get() = KeyStore.getInstance("AndroidKeyStore").apply { load(null) }

    override fun read(): String? {
        val encrypted = readFile() ?: return null
        check(encrypted.size > IV_BYTES) { "Invalid session record" }
        val key = checkNotNull(existingKey()) { "Session key is unavailable" }
        return Cipher.getInstance(TRANSFORMATION).run {
            init(Cipher.DECRYPT_MODE, key, GCMParameterSpec(128, encrypted, 0, IV_BYTES))
            doFinal(encrypted, IV_BYTES, encrypted.size - IV_BYTES).decodeToString(throwOnInvalidSequence = true)
        }
    }

    override fun write(value: String) {
        val encrypted = Cipher.getInstance(TRANSFORMATION).run {
            init(Cipher.ENCRYPT_MODE, existingKey() ?: createKey())
            check(iv.size == IV_BYTES) { "Invalid session IV" }
            iv + doFinal(value.encodeToByteArray())
        }
        val stream = file.startWrite()
        try {
            stream.write(encrypted)
            stream.fd.sync()
            file.finishWrite(stream)
        } catch (error: Exception) {
            file.failWrite(stream)
            throw error
        }
        check(readFile()?.contentEquals(encrypted) == true) { "Session write did not complete" }
    }

    override fun clear() {
        file.delete()
        check(readFile() == null) { "Session record could not be removed" }
    }

    private fun readFile(): ByteArray? = try {
        file.readFully()
    } catch (missing: FileNotFoundException) {
        if (file.baseFile.exists()) throw missing
        null
    }

    private fun existingKey(): SecretKey? = keyStore.getKey(name, null) as? SecretKey

    private fun createKey(): SecretKey =
        KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, "AndroidKeyStore").run {
            init(
                KeyGenParameterSpec.Builder(name, KeyProperties.PURPOSE_ENCRYPT or KeyProperties.PURPOSE_DECRYPT)
                    .setKeySize(256)
                    .setBlockModes(KeyProperties.BLOCK_MODE_GCM)
                    .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE)
                    .build(),
            )
            generateKey()
        }

    private companion object {
        const val TRANSFORMATION = "AES/GCM/NoPadding"
        const val IV_BYTES = 12
    }
}
