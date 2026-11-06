package animalsos.drafts.data

import animalsos.drafts.Draft
import animalsos.drafts.DraftState
import animalsos.report.LocationSelection
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertNull

internal suspend fun verifyDraftDatabaseRoundTrip(openDatabase: () -> DraftDatabase) {
    val saved = Draft(
        clientRequestId = "00000000-0000-4000-8000-000000000001",
        ownerId = "demo-owner",
        location = LocationSelection(latitudeText = " +0,1 ", longitudeText = "-0.2500").confirm(),
        description = "DEMO draft",
        observedAtEpochMillis = 1_700_000_000_000,
        lastActivityEpochMillis = 1_700_000_000_001,
        state = DraftState.Submitting,
        requiresReview = true,
    )
    val edited = saved.copy(
        location = saved.location.editLatitude("+"),
        description = "DEMO edited draft",
        lastActivityEpochMillis = 1_700_000_000_002,
        state = DraftState.RetryNeeded,
    )

    var openAttempts = 0
    val openWithTemporaryFailure = {
        openAttempts += 1
        check(openAttempts > 1) { "DEMO draft storage is unavailable" }
        openDatabase()
    }
    withDraftStorage(openWithTemporaryFailure) { storage ->
        assertEquals(0, openAttempts)
        assertFailsWith<IllegalStateException> { storage.read() }
        assertNull(storage.read())
        storage.write(saved)
        assertEquals(2, openAttempts)
    }
    withDraftStorage(openDatabase) { storage ->
        assertEquals(saved, storage.read())
        storage.write(edited.copy(location = edited.location.confirm()))
    }
    withDraftStorage(openDatabase) { storage ->
        assertEquals(edited, storage.read())
        storage.delete()
    }
    withDraftStorage(openDatabase) { storage ->
        assertNull(storage.read())
    }
}

private suspend fun withDraftStorage(
    openDatabase: () -> DraftDatabase,
    action: suspend (RoomDraftStorage) -> Unit,
) {
    var database: DraftDatabase? = null
    val storage = RoomDraftStorage { openDatabase().also { database = it } }
    try {
        action(storage)
    } finally {
        database?.close()
    }
}
