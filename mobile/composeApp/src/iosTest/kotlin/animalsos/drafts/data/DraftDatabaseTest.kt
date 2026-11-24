package animalsos.drafts.data

import androidx.room.Room
import kotlinx.cinterop.ExperimentalForeignApi
import kotlinx.coroutines.runBlocking
import platform.Foundation.NSFileManager
import platform.Foundation.NSTemporaryDirectory
import platform.Foundation.NSUUID
import kotlin.test.Test
import kotlin.test.assertTrue

@OptIn(ExperimentalForeignApi::class)
class DraftDatabaseTest {
    @Test
    fun migratesExistingDraftAndPreservesItsFields() = runBlocking {
        val path = NSTemporaryDirectory().trimEnd('/') + "/animal-sos-draft-migration-" + NSUUID().UUIDString
        try {
            verifyDraftDatabaseMigration(path) {
                Room.databaseBuilder<DraftDatabase>(name = path).buildDraftDatabase()
            }
        } finally {
            val manager = NSFileManager.defaultManager
            manager.removeItemAtPath(path, error = null)
            manager.removeItemAtPath("$path-shm", error = null)
            manager.removeItemAtPath("$path-wal", error = null)
        }
    }

    @Test
    fun draftSurvivesDatabaseReopen() = runBlocking {
        val directory = NSTemporaryDirectory().trimEnd('/') + "/animal-sos-draft-test-" + NSUUID().UUIDString
        val manager = NSFileManager.defaultManager
        assertTrue(manager.createDirectoryAtPath(directory, withIntermediateDirectories = false, attributes = null, error = null))
        try {
            verifyDraftDatabaseRoundTrip {
                Room.databaseBuilder<DraftDatabase>(name = "$directory/$DraftDatabaseName").buildDraftDatabase()
            }
        } finally {
            manager.removeItemAtPath(directory, error = null)
        }
    }
}
