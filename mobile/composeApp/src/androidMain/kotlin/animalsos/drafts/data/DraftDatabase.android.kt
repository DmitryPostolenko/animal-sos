package animalsos.drafts.data

import android.content.Context
import androidx.room.Room
import animalsos.drafts.DraftStorage

fun createDraftStorage(context: Context): DraftStorage {
    val applicationContext = context.applicationContext
    return RoomDraftStorage { createDraftDatabase(applicationContext) }
}

internal fun createDraftDatabase(applicationContext: Context): DraftDatabase {
    val databaseFile = applicationContext.noBackupFilesDir.resolve(DraftDatabaseName)
    return Room.databaseBuilder<DraftDatabase>(
        context = applicationContext,
        name = databaseFile.absolutePath,
    ).buildDraftDatabase()
}
