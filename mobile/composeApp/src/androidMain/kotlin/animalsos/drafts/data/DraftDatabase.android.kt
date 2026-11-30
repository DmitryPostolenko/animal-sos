package animalsos.drafts.data

import android.content.Context
import androidx.room.Room
import animalsos.drafts.DraftStorage

fun createDraftStorage(context: Context, storageNamespace: String? = null): DraftStorage {
    val applicationContext = context.applicationContext
    return RoomDraftStorage { createDraftDatabase(applicationContext, storageNamespace) }
}

internal fun createDraftDatabase(applicationContext: Context, storageNamespace: String? = null): DraftDatabase {
    val directory = storageNamespace?.let { applicationContext.noBackupFilesDir.resolve(it).apply { mkdirs() } }
        ?: applicationContext.noBackupFilesDir
    val databaseFile = directory.resolve(DraftDatabaseName)
    return Room.databaseBuilder<DraftDatabase>(
        context = applicationContext,
        name = databaseFile.absolutePath,
    ).buildDraftDatabase()
}
