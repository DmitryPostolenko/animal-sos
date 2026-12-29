package animalsos.drafts.data

import androidx.sqlite.driver.bundled.BundledSQLiteDriver
import androidx.sqlite.execSQL
import animalsos.cache.CachedInbox
import animalsos.cache.CachedNearby
import animalsos.cases.CaseStatus
import animalsos.cases.CaseSummary
import animalsos.drafts.Draft
import animalsos.drafts.DraftAnimal
import animalsos.drafts.DraftObservation
import animalsos.drafts.DraftSituation
import animalsos.drafts.DraftSlot
import animalsos.drafts.DraftState
import animalsos.drafts.DraftUrgency
import animalsos.location.GeoPoint
import animalsos.location.LocationResult
import animalsos.notifications.InboxEntry
import animalsos.notifications.NotificationType
import animalsos.notifications.OutreachReply
import animalsos.notifications.ReportReply
import animalsos.report.LocationSelection
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertFalse
import kotlin.test.assertNull
import kotlin.test.assertTrue
import kotlin.time.Instant

internal suspend fun verifyDraftDatabaseRoundTrip(openDatabase: () -> DraftDatabase) {
    val saved = Draft(
        clientRequestId = "00000000-0000-4000-8000-000000000001",
        ownerId = "demo-owner",
        location = LocationSelection().select(LocationResult.Found(GeoPoint(0.1, -0.25), 7.5)).confirm(),
        description = "DEMO draft",
        observedAtEpochMillis = 1_700_000_000_000,
        lastActivityEpochMillis = 1_700_000_000_001,
        state = DraftState.Submitting,
        requiresReview = true,
        animalType = DraftAnimal.Dog,
        situation = DraftSituation.Injured,
        urgency = DraftUrgency.Urgent,
        observations = setOf(DraftObservation.VisibleInjury, DraftObservation.CannotStand),
        privateLandmark = "DEMO landmark",
        reporterIsNearby = true,
        ugcRulesVersion = "demo-ugc-v1",
    )
    val edited = saved.copy(
        location = saved.location.editLatitude("+"),
        description = "DEMO edited draft",
        lastActivityEpochMillis = 1_700_000_000_002,
        state = DraftState.RetryNeeded,
    )
    val guest = saved.copy(
        clientRequestId = "00000000-0000-4000-8000-000000000003",
        ownerId = null, state = DraftState.Draft, description = "DEMO guest",
        requiresReview = false, ugcRulesVersion = null,
    )

    var openAttempts = 0
    val openWithTemporaryFailure = {
        openAttempts += 1
        check(openAttempts > 1) { "DEMO draft storage is unavailable" }
        openDatabase()
    }
    withRoomStorage(openWithTemporaryFailure) { storage ->
        assertEquals(0, openAttempts)
        assertFailsWith<IllegalStateException> { storage.draftStorage.read() }
        assertEquals(1, openAttempts)
        assertNull(storage.publicCaseCache.readNearby())
        assertNull(storage.inboxPreviewCache.read("demo-owner"))
        assertNull(storage.draftStorage.read())
        storage.draftStorage.write(saved)
        assertEquals(2, openAttempts)
    }
    withRoomStorage(openDatabase) { storage ->
        assertEquals(saved, storage.draftStorage.read())
        storage.draftStorage.write(edited.copy(location = edited.location.confirm()))
        storage.draftStorage.write(guest, DraftSlot.OfflineGuest)
    }
    withRoomStorage(openDatabase) { storage ->
        assertEquals(edited, storage.draftStorage.read())
        assertEquals(guest, storage.draftStorage.read(DraftSlot.OfflineGuest))
        assertFalse(storage.draftStorage.attachGuest(guest.clientRequestId, "demo-owner"))
        assertEquals(edited, storage.draftStorage.read())
        storage.draftStorage.delete()
    }
    withRoomStorage(openDatabase) { storage ->
        assertNull(storage.draftStorage.read())
        assertFalse(storage.draftStorage.attachGuest(saved.clientRequestId, "demo-owner"))
        assertTrue(storage.draftStorage.attachGuest(guest.clientRequestId, "demo-owner"))
    }
    withRoomStorage(openDatabase) { storage ->
        assertNull(storage.draftStorage.read(DraftSlot.OfflineGuest))
        assertEquals(
            guest.copy(ownerId = "demo-owner", location = guest.location.copy(confirmedPoint = null), requiresReview = true),
            storage.draftStorage.read(),
        )
        storage.draftStorage.delete()
    }
    val pristine = Draft(
        clientRequestId = "00000000-0000-4000-8000-000000000004", ownerId = "demo-owner",
        location = LocationSelection(), description = "", observationIsDefault = true,
        observedAtEpochMillis = 1_700_000_000_000, lastActivityEpochMillis = 1_700_000_000_000,
    )
    val conflict = saved.copy(state = DraftState.Conflict)
    val archivedAt = 1_700_000_100_000L
    withRoomStorage(openDatabase) { storage ->
        val drafts = storage.draftStorage
        drafts.write(edited)
        assertFalse(drafts.archiveConflict(edited.clientRequestId, "demo-owner", archivedAt))
        drafts.write(conflict)
        drafts.write(guest, DraftSlot.OfflineGuest)
        assertFalse(drafts.archiveConflict(saved.clientRequestId, "demo-other", archivedAt))
        assertFalse(drafts.archiveConflict(guest.clientRequestId, "demo-owner", archivedAt))
        assertEquals(conflict, drafts.read())
        assertTrue(drafts.archiveConflict(saved.clientRequestId, "demo-owner", archivedAt))
        assertNull(drafts.read())
        drafts.write(pristine)
    }
    withRoomStorage(openDatabase) { storage ->
        val drafts = storage.draftStorage
        assertEquals(pristine, drafts.read())
        assertEquals(guest, drafts.read(DraftSlot.OfflineGuest))
        val next = conflict.copy(clientRequestId = pristine.clientRequestId)
        drafts.write(next)
        assertFalse(drafts.archiveConflict(next.clientRequestId, "demo-owner", archivedAt))
        assertFalse(drafts.deleteArchive(saved.clientRequestId, "demo-other"))
        assertFalse(drafts.deleteArchive(next.clientRequestId, "demo-owner"))
        assertEquals(conflict.copy(lastActivityEpochMillis = archivedAt), drafts.read(DraftSlot.Archive))
        assertTrue(drafts.deleteArchive(saved.clientRequestId, "demo-owner"))
        assertNull(drafts.read(DraftSlot.Archive))
        assertEquals(next, drafts.read())
        drafts.delete()
        drafts.delete(DraftSlot.OfflineGuest)
    }
    verifyPublicCacheRoundTrip(openDatabase)
}

private suspend fun verifyPublicCacheRoundTrip(openDatabase: () -> DraftDatabase) {
    val checkedAt = Instant.parse("2026-11-26T00:00:00Z")
    val summary = CaseSummary(
        id = "00000000-0000-4000-8000-000000000002",
        animalType = DraftAnimal.Dog,
        situation = DraftSituation.Injured,
        status = CaseStatus.Open,
        observedAt = checkedAt,
        updatedAt = checkedAt,
        approximatePoint = GeoPoint(0.1, -0.25),
        district = "DEMO public district",
    )
    val entry = InboxEntry(
        id = "demo-notice", type = NotificationType.CaseStatusChanged, caseId = summary.id,
        reportId = null, createdAt = checkedAt, isRead = false, reportReply = null,
    )
    val reply = entry.copy(id = "demo-reply", type = NotificationType.ReportReply, reportReply = ReportReply.ActionTaken)
    val reminder = entry.copy(id = "demo-reminder", type = NotificationType.OperatorReminder)
    val contact = entry.copy(id = "demo-contact", type = NotificationType.OperatorContact, outreachReply = OutreachReply.NeedHelp)
    withRoomStorage(openDatabase) { storage ->
        assertNull(storage.publicCaseCache.readNearby())
        storage.publicCaseCache.writeNearby(listOf(summary), checkedAt)
        storage.inboxPreviewCache.write("demo-owner", listOf(entry, reply, reminder, contact), checkedAt)
    }
    withRoomStorage(openDatabase) { storage ->
        assertEquals(CachedNearby(listOf(summary), checkedAt), storage.publicCaseCache.readNearby())
        assertNull(storage.inboxPreviewCache.read("demo-other"))
        storage.inboxPreviewCache.clear("demo-other")
        assertEquals(CachedInbox(listOf(entry.copy(caseId = null)), checkedAt), storage.inboxPreviewCache.read("demo-owner"))
        storage.inboxPreviewCache.clear("demo-owner")
        storage.publicCaseCache.clearNearby()
    }
    withRoomStorage(openDatabase) { storage ->
        assertNull(storage.publicCaseCache.readNearby())
        assertNull(storage.inboxPreviewCache.read("demo-owner"))
        assertNull(storage.draftStorage.read())
    }
}

internal suspend fun verifyDraftDatabaseMigration(path: String, openDatabase: () -> DraftDatabase) {
    BundledSQLiteDriver().open(path).use { connection ->
        // Recreate the shipped v1 Room shape and identity from the exported 1.json.
        connection.execSQL(
            """
            CREATE TABLE drafts (
                client_request_id TEXT NOT NULL, owner_id TEXT, latitude_text TEXT NOT NULL,
                longitude_text TEXT NOT NULL, point_confirmed INTEGER NOT NULL, description TEXT NOT NULL,
                observed_at_epoch_millis INTEGER NOT NULL, last_activity_epoch_millis INTEGER NOT NULL,
                state TEXT NOT NULL, requires_review INTEGER NOT NULL, slot INTEGER NOT NULL PRIMARY KEY
            )
            """.trimIndent(),
        )
        connection.execSQL("CREATE TABLE room_master_table (id INTEGER PRIMARY KEY,identity_hash TEXT)")
        connection.execSQL(
            "INSERT INTO room_master_table VALUES (42, 'c6ee6d6c3934bcf0a0dd31c5f578ce59')",
        )
        connection.execSQL(
            """
            INSERT INTO drafts VALUES (
                '00000000-0000-4000-8000-000000000001', 'demo-owner', ' +0,1 ', '-0.2500', 1,
                'DEMO legacy draft', 1700000000000, 1700000000001, 'Draft', 1, 1
            )
            """.trimIndent(),
        )
        connection.execSQL("PRAGMA user_version = 1")
    }
    withRoomStorage(openDatabase) { storage ->
        assertEquals(
            Draft(
                clientRequestId = "00000000-0000-4000-8000-000000000001",
                ownerId = "demo-owner",
                location = LocationSelection(latitudeText = " +0,1 ", longitudeText = "-0.2500").confirm(),
                description = "DEMO legacy draft",
                observedAtEpochMillis = 1_700_000_000_000,
                lastActivityEpochMillis = 1_700_000_000_001,
                requiresReview = true,
            ),
            storage.draftStorage.read(),
        )
        assertNull(storage.publicCaseCache.readNearby())
    }
}

private suspend fun withRoomStorage(
    openDatabase: () -> DraftDatabase,
    action: suspend (RoomAppStorage) -> Unit,
) {
    val storage = RoomAppStorage(openDatabase)
    try {
        action(storage)
    } finally {
        storage.close()
    }
}
