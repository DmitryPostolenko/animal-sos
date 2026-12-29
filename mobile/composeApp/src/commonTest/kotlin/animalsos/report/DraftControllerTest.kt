package animalsos.report

import animalsos.drafts.DraftChoice
import animalsos.drafts.DraftRepository
import animalsos.drafts.DraftSlot
import animalsos.drafts.TestDraftStorage
import animalsos.location.GeoPoint
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.test.TestScope
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import kotlinx.coroutines.withContext
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNotEquals
import kotlin.test.assertNotNull
import kotlin.test.assertNull
import kotlin.test.assertTrue

@OptIn(ExperimentalCoroutinesApi::class)
class DraftControllerTest {
    private var now = 1_700_000_000_000L
    private var nextId = 0
    private val storage = TestDraftStorage()

    @Test
    fun untouchedDraftUsesFirstRealInputEvenAfterTwoDaysAndAnotherRestart() = runTest {
        val first = controller()
        val original = assertNotNull(first.state.value.draft)
        now += 2 * DAY
        val reopened = controller()
        reopened.confirmPoint()
        reopened.editDescription("")
        runCurrent()
        assertTrue(assertNotNull(storage.draft).observationIsDefault)
        assertEquals(original.lastActivityEpochMillis, storage.draft?.lastActivityEpochMillis)
        now += DAY
        val sighting = now
        reopened.editDescription("DEMO sighting")
        runCurrent()
        assertEquals(sighting, storage.draft?.observedAtEpochMillis)
        assertFalse(assertNotNull(storage.draft).observationIsDefault)
        reopened.editDescription("")
        runCurrent()
        now += DAY
        val edited = controller()
        edited.selectPoint(GeoPoint(12.0, 120.0))
        runCurrent()
        assertEquals(original.clientRequestId, storage.draft?.clientRequestId)
        assertEquals(sighting, storage.draft?.observedAtEpochMillis)
    }

    @Test
    fun anExplicitTimeIsDurableEvenIfItMatchesTheInitialDefaultAndTheGuestSignsIn() = runTest {
        for (age in listOf(0L, DAY)) {
            val guest = controller()
            val chosen = now - age
            guest.editObservation(chosen)
            runCurrent()
            assertFalse(assertNotNull(storage.draft).observationIsDefault)
            now += 2 * DAY
            val signedIn = controller()
            signedIn.changeOwner("demo-account")
            runCurrent()
            signedIn.editLatitude("12")
            runCurrent()
            assertEquals(chosen, storage.draft?.observedAtEpochMillis)
            signedIn.changeOwner(null)
            runCurrent()
        }
    }

    @Test
    fun aButtonRenderedForAnotherAccountCannotAttachTheSameUnownedGuest() = runTest {
        val editor = DraftController(
            DraftRepository(storage, { now }, { "demo-request-${++nextId}" }),
            backgroundScope, openOnStart = false,
        )
        editor.openUnverifiedGuest()
        runCurrent()
        editor.editDescription("DEMO guest")
        runCurrent()
        editor.changeOwner("demo-first")
        runCurrent()
        val request = assertNotNull(editor.state.value.draft).clientRequestId
        assertEquals(DraftChoice.AttachGuest, editor.state.value.choice)
        editor.changeOwner("demo-second")
        runCurrent()
        assertEquals(request, editor.state.value.draft?.clientRequestId)
        assertEquals(DraftChoice.AttachGuest, editor.state.value.choice)
        editor.chooseDraft(request, DraftChoice.AttachGuest, "demo-first")
        runCurrent()
        assertNull(storage.draft)
        assertEquals(request, storage.guest?.clientRequestId)
        editor.chooseDraft(request, DraftChoice.AttachGuest, "demo-second")
        runCurrent()
        assertEquals("demo-second", storage.draft?.ownerId)
        assertEquals(request, storage.draft?.clientRequestId)
        assertNull(storage.guest)
    }

    @Test
    fun aDelayedAttachmentCannotClaimTheGuestAfterSignOutOrAccountChange() = runTest {
        for (replacement in listOf(null, "demo-other-account")) {
            val storage = TestDraftStorage()
            val editor = DraftController(
                DraftRepository(storage, { now }, { "demo-request-${++nextId}" }),
                backgroundScope, openOnStart = false,
            )
            editor.openUnverifiedGuest()
            runCurrent()
            editor.editDescription("DEMO separate")
            runCurrent()
            editor.changeOwner("demo-account")
            runCurrent()
            val guest = assertNotNull(editor.state.value.draft)
            assertEquals(DraftChoice.AttachGuest, editor.state.value.choice)
            val started = CompletableDeferred<Unit>()
            val release = CompletableDeferred<Unit>()
            storage.beforeRead = {
                started.complete(Unit)
                withContext(NonCancellable) { release.await() }
            }
            editor.chooseDraft(guest.clientRequestId, DraftChoice.AttachGuest, "demo-account")
            runCurrent()
            assertTrue(started.isCompleted)
            editor.changeOwner(replacement)
            assertNull(editor.state.value.draft)
            storage.beforeRead = {}
            release.complete(Unit)
            runCurrent()
            assertNull(storage.draft)
            assertEquals(guest, storage.guest)
            assertEquals(guest, editor.state.value.draft)
            assertFalse(editor.state.value.canPublish)
        }
    }

    @Test
    fun retryingGuestDeletionCannotDeleteThePrimary() = runTest {
        val editor = openBothDrafts()
        val primary = assertNotNull(storage.draft)
        val guest = assertNotNull(storage.guest)
        storage.beforeDelete = { error("DEMO unavailable") }
        editor.deleteDraft(guest.clientRequestId, DraftSlot.OfflineGuest)
        runCurrent()
        assertEquals(DraftErrorOperation.Delete, editor.state.value.errorOperation)
        assertEquals(guest, storage.guest)
        assertEquals(primary, storage.draft)
        storage.beforeDelete = {}
        editor.retry()
        runCurrent()
        assertNull(storage.guest)
        assertEquals(primary, storage.draft)
        assertEquals(primary, editor.state.value.draft)
        assertNull(editor.state.value.choice)
    }

    @Test
    fun failedGuestSaveDoesNotRetainTheSignedOutOwnersDraft() = runTest {
        val editor = openBothDrafts()
        storage.beforeWrite = { error("DEMO unavailable") }
        editor.editDescription("DEMO pending local edit")
        runCurrent()
        assertEquals(DraftErrorOperation.Save, editor.state.value.errorOperation)
        editor.changeOwner(null)
        runCurrent()
        assertNull(storage.draft)
        assertNull(editor.state.value.draft)
        assertEquals(DraftErrorOperation.Open, editor.state.value.errorOperation)
        storage.beforeWrite = {}
        editor.retry()
        runCurrent()
        assertEquals("DEMO pending local edit", editor.state.value.draft?.description)
        assertNull(editor.state.value.draft?.ownerId)
        assertNull(storage.draft)
    }

    private fun TestScope.openBothDrafts(): DraftController {
        val first = controller()
        first.changeOwner("demo-account")
        runCurrent()
        first.editDescription("DEMO original")
        runCurrent()
        val editor = DraftController(
            DraftRepository(storage, { now }, { "demo-request-${++nextId}" }),
            backgroundScope, openOnStart = false,
        )
        editor.openUnverifiedGuest()
        runCurrent()
        editor.editDescription("DEMO local")
        runCurrent()
        editor.changeOwner("demo-account")
        runCurrent()
        editor.chooseDraft(assertNotNull(storage.draft).clientRequestId, DraftChoice.OpenGuest, "demo-account")
        runCurrent()
        assertEquals(DraftSlot.OfflineGuest, editor.state.value.slot)
        return editor
    }

    @Test
    fun retryPersistsTheLatestVisibleFieldsWithoutTouchingActivityAgain() = runTest {
        val controller = controller()
        storage.beforeWrite = { error("DEMO storage failure") }
        now++
        controller.editDescription("DEMO observation")
        runCurrent()
        assertEquals(DraftSaveStatus.Error, controller.state.value.saveStatus)
        assertEquals(DraftErrorOperation.Save, controller.state.value.errorOperation)
        assertEquals("DEMO observation", controller.state.value.draft?.description)

        now++
        controller.editLatitude(" 12,5 ")
        runCurrent()
        val current = controller.state.value
        assertEquals(DraftSaveStatus.Error, current.saveStatus)
        assertEquals(" 12,5 ", current.draft?.location?.latitudeText)
        assertEquals("", storage.draft?.description)

        now++
        storage.beforeWrite = {}
        controller.retry()
        assertEquals(DraftSaveStatus.Saving, controller.state.value.saveStatus)
        runCurrent()

        assertEquals(DraftSaveStatus.Saved, controller.state.value.saveStatus)
        assertNull(controller.state.value.errorOperation)
        assertEquals(current.draft, storage.draft)
        assertEquals(now - 1, storage.draft?.lastActivityEpochMillis)
    }

    @Test
    fun priorCommitCannotMarkANewerEditSavedAndDeletionSupersedesQueuedWrites() = runTest {
        val controller = controller()
        val oldId = storage.draft?.clientRequestId
        val releaseFirstWrite = CompletableDeferred<Unit>()
        val releaseSecondWrite = CompletableDeferred<Unit>()
        val descriptions = mutableListOf<String>()
        storage.beforeWrite = { draft ->
            descriptions += draft.description
            when (draft.description) {
                "DEMO first edit" -> releaseFirstWrite.await()
                "DEMO second edit" -> releaseSecondWrite.await()
            }
        }

        controller.editDescription("DEMO first edit")
        runCurrent()
        controller.editDescription("DEMO second edit")
        assertEquals("DEMO second edit", controller.state.value.draft?.description)
        releaseFirstWrite.complete(Unit)
        runCurrent()

        assertEquals("DEMO first edit", storage.draft?.description)
        assertEquals(DraftSaveStatus.Saving, controller.state.value.saveStatus)

        controller.editDescription("DEMO superseded edit")
        controller.deleteDraft()
        controller.editDescription("DEMO ignored during deletion")
        assertNull(controller.state.value.draft)
        releaseSecondWrite.complete(Unit)
        runCurrent()

        assertEquals(DraftSaveStatus.Saved, controller.state.value.saveStatus)
        assertEquals(listOf("DEMO first edit", "DEMO second edit", ""), descriptions)
        assertEquals(1, storage.deletions)
        assertEquals("", storage.draft?.description)
        assertNotEquals(oldId, storage.draft?.clientRequestId)
    }

    @Test
    fun staleDeletionConfirmationCannotDeleteTheReplacementDraft() = runTest {
        val controller = controller()
        val originalId = assertNotNull(controller.state.value.draft).clientRequestId
        controller.deleteDraft(originalId)
        runCurrent()
        controller.editDescription("DEMO replacement observation")
        runCurrent()
        val replacement = assertNotNull(storage.draft)
        assertNotEquals(originalId, replacement.clientRequestId)

        controller.deleteDraft(originalId)
        runCurrent()

        assertEquals(replacement, controller.state.value.draft)
        assertEquals(replacement, storage.draft)
        assertEquals(DraftSaveStatus.Saved, controller.state.value.saveStatus)
        assertEquals(1, storage.deletions)
    }

    @Test
    fun failedDeletionKeepsTheFormAndCanBeRetried() = runTest {
        val controller = controller()
        controller.editDescription("DEMO observation")
        runCurrent()
        val original = storage.draft

        storage.beforeDelete = { error("DEMO delete failure") }
        controller.deleteDraft()
        runCurrent()

        assertEquals(DraftSaveStatus.Error, controller.state.value.saveStatus)
        assertEquals(DraftErrorOperation.Delete, controller.state.value.errorOperation)
        assertEquals(original, controller.state.value.draft)
        assertEquals(original, storage.draft)

        storage.beforeDelete = {}
        controller.retry()
        runCurrent()

        assertEquals(DraftSaveStatus.Saved, controller.state.value.saveStatus)
        assertNotEquals(original?.clientRequestId, storage.draft?.clientRequestId)
        assertEquals("", storage.draft?.description)
    }

    @Test
    fun failedGuestDeletionCannotAttachOldFieldsDuringSignIn() = runTest {
        val controller = controller()
        controller.editDescription("DEMO draft pending deletion")
        runCurrent()
        val previousId = storage.draft?.clientRequestId
        val releaseDeletion = CompletableDeferred<Unit>()
        storage.beforeDelete = {
            releaseDeletion.await()
            error("DEMO delete failure")
        }
        controller.deleteDraft()
        runCurrent()
        controller.changeOwner("demo-account")
        releaseDeletion.complete(Unit)
        runCurrent()

        assertNull(controller.state.value.draft)
        assertEquals(DraftErrorOperation.Open, controller.state.value.errorOperation)
        assertEquals(previousId, storage.draft?.clientRequestId)

        storage.beforeDelete = {}
        controller.retry()
        runCurrent()
        val attached = assertNotNull(controller.state.value.draft)
        assertEquals("demo-account", attached.ownerId)
        assertEquals("", attached.description)
        assertNotEquals(previousId, attached.clientRequestId)
    }

    @Test
    fun foregroundExpiryHidesPrivateFieldsEvenWhenCleanupFails() = runTest {
        val controller = controller()
        controller.editDescription("DEMO private observation")
        runCurrent()
        val original = storage.draft

        now += RETENTION_MILLIS
        storage.beforeDelete = { error("DEMO delete failure") }
        controller.onForeground()
        assertNull(controller.state.value.draft)
        runCurrent()

        assertEquals(DraftSaveStatus.Error, controller.state.value.saveStatus)
        assertEquals(DraftErrorOperation.Delete, controller.state.value.errorOperation)
        assertNull(controller.state.value.draft)
        assertEquals(original, storage.draft)

        storage.beforeDelete = {}
        controller.retry()
        runCurrent()

        assertEquals(DraftSaveStatus.Saved, controller.state.value.saveStatus)
        assertNotEquals(original?.clientRequestId, storage.draft?.clientRequestId)
        assertEquals("", storage.draft?.description)
        assertEquals(1, storage.deletions)
    }

    @Test
    fun foregroundExpiryKeepsANewerPendingEditOfAnOlderStoredDraft() = runTest {
        val controller = controller()
        val original = storage.draft
        now += RETENTION_MILLIS - 1
        val releaseWrite = CompletableDeferred<Unit>()
        storage.beforeWrite = { releaseWrite.await() }
        controller.editDescription("DEMO fresh observation")
        runCurrent()
        now++

        controller.onForeground()

        assertEquals(DraftSaveStatus.Saving, controller.state.value.saveStatus)
        assertEquals("DEMO fresh observation", controller.state.value.draft?.description)
        assertEquals(original, storage.draft)
        releaseWrite.complete(Unit)
        runCurrent()

        assertEquals(DraftSaveStatus.Saved, controller.state.value.saveStatus)
        assertEquals(original?.clientRequestId, storage.draft?.clientRequestId)
        assertEquals("DEMO fresh observation", storage.draft?.description)
        assertEquals(0, storage.deletions)
    }

    @Test
    fun editingAfterInactivityLimitDoesNotReviveExpiredFields() = runTest {
        val controller = controller()
        controller.editDescription("DEMO private observation")
        runCurrent()
        val originalId = assertNotNull(storage.draft).clientRequestId

        now += RETENTION_MILLIS
        controller.editLatitude("12")
        assertNull(controller.state.value.draft)
        runCurrent()

        val replacement = assertNotNull(storage.draft)
        assertNotEquals(originalId, replacement.clientRequestId)
        assertEquals("", replacement.description)
        assertEquals("", replacement.location.latitudeText)
        assertEquals(1, storage.deletions)
    }

    @Test
    fun retryingAfterInactivityLimitDiscardsTheExpiredFailedEdit() = runTest {
        val controller = controller()
        val originalId = assertNotNull(storage.draft).clientRequestId
        storage.beforeWrite = { error("DEMO save failure") }
        controller.editDescription("DEMO unsaved observation")
        runCurrent()
        assertEquals(DraftErrorOperation.Save, controller.state.value.errorOperation)

        now += RETENTION_MILLIS
        storage.beforeWrite = {}
        controller.retry()
        assertNull(controller.state.value.draft)
        runCurrent()

        val replacement = assertNotNull(storage.draft)
        assertNotEquals(originalId, replacement.clientRequestId)
        assertEquals("", replacement.description)
        assertEquals(1, storage.deletions)
    }

    @Test
    fun failedOpenIsReportedSeparatelyAndRetryLoadsTheForm() = runTest {
        storage.beforeRead = { error("DEMO open failure") }
        val controller = controller()

        assertEquals(DraftSaveStatus.Error, controller.state.value.saveStatus)
        assertEquals(DraftErrorOperation.Open, controller.state.value.errorOperation)
        assertNull(controller.state.value.draft)

        storage.beforeRead = {}
        controller.retry()
        runCurrent()

        assertEquals(DraftSaveStatus.Saved, controller.state.value.saveStatus)
        assertNull(controller.state.value.errorOperation)
        assertEquals(storage.draft, controller.state.value.draft)
    }

    @Test
    fun futureObservationBlocksConfirmationAndPointEditsInvalidateIt() = runTest {
        val controller = controller()
        controller.selectPoint(GeoPoint(12.0, 120.0))
        controller.editObservation(now + 5 * 60 * 1000L + 1)
        controller.confirmPoint()
        runCurrent()

        assertTrue(controller.state.value.observationInFuture)
        assertEquals(now, storage.draft?.observedAtEpochMillis)
        assertNull(storage.draft?.location?.confirmedPoint)

        val olderObservation = now - 24 * 60 * 60 * 1000L
        controller.editObservation(olderObservation)
        controller.confirmPoint()
        runCurrent()

        assertFalse(controller.state.value.observationInFuture)
        assertEquals(olderObservation, storage.draft?.observedAtEpochMillis)
        assertTrue(storage.draft?.location?.isConfirmed == true)

        val reopened = controller()
        assertTrue(reopened.state.value.draft?.requiresReview == true)
        reopened.confirmPoint()
        runCurrent()
        assertFalse(storage.draft?.requiresReview ?: true)

        reopened.editLongitude("121")
        runCurrent()
        assertNull(storage.draft?.location?.confirmedPoint)
        assertEquals("121", storage.draft?.location?.longitudeText)
    }

    @Test
    fun invalidPointConfirmationOnlyChangesTransientValidation() = runTest {
        val controller = controller()
        val original = storage.draft
        now++

        controller.confirmPoint()
        runCurrent()

        assertTrue(controller.state.value.draft?.location?.showValidationError == true)
        assertEquals(DraftSaveStatus.Saved, controller.state.value.saveStatus)
        assertEquals(original, storage.draft)
    }

    private companion object {
        const val DAY = 24 * 60 * 60 * 1000L
        const val RETENTION_MILLIS = 30 * DAY
    }

    private fun TestScope.controller(): DraftController {
        val repository = DraftRepository(storage, { now }, { "demo-request-${++nextId}" })
        val controller = DraftController(repository, backgroundScope)
        runCurrent()
        return controller
    }
}
