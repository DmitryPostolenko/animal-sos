package animalsos.drafts.data

import androidx.room.Room
import animalsos.drafts.DraftStorage
import kotlinx.cinterop.ExperimentalForeignApi
import platform.Foundation.NSApplicationSupportDirectory
import platform.Foundation.NSFileManager
import platform.Foundation.NSNumber
import platform.Foundation.NSURLIsExcludedFromBackupKey
import platform.Foundation.NSUserDomainMask

fun createDraftStorage(): DraftStorage = RoomDraftStorage(::createDraftDatabase)

internal fun createDraftDatabase(): DraftDatabase =
    Room.databaseBuilder<DraftDatabase>(name = draftDatabasePath()).buildDraftDatabase()

@OptIn(ExperimentalForeignApi::class)
private fun draftDatabasePath(): String {
    val manager = NSFileManager.defaultManager
    val supportDirectory = manager.URLForDirectory(
        directory = NSApplicationSupportDirectory,
        inDomain = NSUserDomainMask,
        appropriateForURL = null,
        create = true,
        error = null,
    )
    val draftsDirectory = checkNotNull(supportDirectory?.URLByAppendingPathComponent("Drafts", isDirectory = true)) {
        "Draft storage directory is unavailable"
    }
    val directoryCreated = manager.createDirectoryAtURL(
        url = draftsDirectory,
        withIntermediateDirectories = true,
        attributes = null,
        error = null,
    )
    check(directoryCreated) {
        "Draft storage directory could not be created"
    }
    val excludedFromBackup = draftsDirectory.setResourceValue(
        value = NSNumber(bool = true),
        forKey = NSURLIsExcludedFromBackupKey,
        error = null,
    )
    check(excludedFromBackup) {
        "Draft storage directory could not be excluded from backup"
    }
    return checkNotNull(draftsDirectory.URLByAppendingPathComponent(DraftDatabaseName)?.path) {
        "Draft database path is unavailable"
    }
}
