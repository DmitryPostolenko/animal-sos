package animalsos.drafts.data

import android.database.sqlite.SQLiteDatabase
import androidx.room.Room
import androidx.test.platform.app.InstrumentationRegistry
import kotlinx.coroutines.runBlocking
import kotlin.test.Test
import kotlin.test.assertTrue

class DraftDatabaseTest {
    @Test
    fun migratesExistingDraftAndPreservesItsFields() = runBlocking {
        val context = InstrumentationRegistry.getInstrumentation().targetContext.applicationContext
        val databaseFile = context.noBackupFilesDir.resolve("drafts-migration-test.db")
        SQLiteDatabase.deleteDatabase(databaseFile)
        try {
            verifyDraftDatabaseMigration(databaseFile.absolutePath) {
                Room.databaseBuilder<DraftDatabase>(context, databaseFile.absolutePath).buildDraftDatabase()
            }
        } finally {
            SQLiteDatabase.deleteDatabase(databaseFile)
        }
    }

    @Test
    fun draftSurvivesDatabaseReopenInNoBackupDirectory() = runBlocking {
        val context = InstrumentationRegistry.getInstrumentation().targetContext.applicationContext
        val databaseFile = context.noBackupFilesDir.resolve(DraftDatabaseName)
        SQLiteDatabase.deleteDatabase(databaseFile)
        try {
            verifyDraftDatabaseRoundTrip { createDraftDatabase(context) }
            assertTrue(databaseFile.isFile)
        } finally {
            SQLiteDatabase.deleteDatabase(databaseFile)
        }
    }
}
