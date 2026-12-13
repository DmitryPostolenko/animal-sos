package animalsos.drafts.data

import android.database.sqlite.SQLiteDatabase
import androidx.room.Room
import androidx.test.platform.app.InstrumentationRegistry
import animalsos.drafts.Draft
import animalsos.report.LocationSelection
import kotlinx.coroutines.runBlocking
import java.util.UUID
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNull
import kotlin.test.assertTrue
import kotlin.time.Instant

class DraftDatabaseTest {
    @Test
    fun pilotNamespacesIsolateDraftsAndBothCaches() = runBlocking {
        val context = InstrumentationRegistry.getInstrumentation().targetContext.applicationContext
        val firstDirectory = context.noBackupFilesDir.resolve("pilot-demo-${UUID.randomUUID()}")
        val secondDirectory = context.noBackupFilesDir.resolve("pilot-demo-${UUID.randomUUID()}")
        val first = createRoomAppStorage(context, firstDirectory.name)
        val second = createRoomAppStorage(context, secondDirectory.name)
        val storedAt = Instant.parse("2026-11-26T00:00:00Z")
        val draft = Draft(
            clientRequestId = "00000000-0000-4000-8000-000000000001",
            ownerId = "demo-owner",
            location = LocationSelection(),
            description = "DEMO draft",
            observedAtEpochMillis = storedAt.toEpochMilliseconds(),
            lastActivityEpochMillis = storedAt.toEpochMilliseconds(),
        )
        try {
            assertFalse(firstDirectory.exists())
            first.inboxPreviewCache.write("demo-owner", emptyList(), storedAt)
            first.publicCaseCache.writeNearby(emptyList(), storedAt)
            first.draftStorage.write(draft)
            assertTrue(firstDirectory.resolve(DraftDatabaseName).isFile)
            assertFalse(secondDirectory.exists())

            assertNull(second.draftStorage.read())
            assertNull(second.publicCaseCache.readNearby())
            assertNull(second.inboxPreviewCache.read("demo-owner"))
            assertTrue(secondDirectory.resolve(DraftDatabaseName).isFile)
            assertEquals(draft, first.draftStorage.read())
            assertEquals(storedAt, first.publicCaseCache.readNearby()?.storedAt)
            assertEquals(storedAt, first.inboxPreviewCache.read("demo-owner")?.storedAt)
        } finally {
            first.close()
            second.close()
            for (directory in listOf(firstDirectory, secondDirectory)) {
                SQLiteDatabase.deleteDatabase(directory.resolve(DraftDatabaseName))
                directory.delete()
            }
        }
    }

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
