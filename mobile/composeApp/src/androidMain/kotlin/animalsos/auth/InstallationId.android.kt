package animalsos.auth

import android.content.Context
import android.util.AtomicFile
import java.io.File
import java.io.FileNotFoundException
import kotlin.uuid.Uuid

internal fun installationId(context: Context, name: String = "local-auth-installation"): String {
    val file = AtomicFile(File(context.noBackupFilesDir, name))
    val existing = try {
        file.readFully().decodeToString()
    } catch (missing: FileNotFoundException) {
        if (file.baseFile.exists()) throw missing
        null
    }
    if (existing != null) return Uuid.parse(existing).toString()

    val id = Uuid.random().toString()
    val stream = file.startWrite()
    try {
        stream.write(id.encodeToByteArray())
        file.finishWrite(stream)
    } catch (error: Exception) {
        file.failWrite(stream)
        throw error
    }
    check(file.readFully().decodeToString() == id) { "Installation identifier could not be saved" }
    return id
}
