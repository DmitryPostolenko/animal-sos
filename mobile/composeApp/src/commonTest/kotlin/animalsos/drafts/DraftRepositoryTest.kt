package animalsos.drafts

import animalsos.location.GeoPoint
import kotlinx.coroutines.test.runTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertFalse
import kotlin.test.assertNotEquals
import kotlin.test.assertNull
import kotlin.test.assertTrue

class DraftRepositoryTest {
    private var now = 1_700_000_000_000L
    private var nextId = 0
    private val storage = TestDraftStorage()
    private val repository = repository()

    @Test
    fun reopeningKeepsTheRequestIdAndFieldsUntilTheInactivityLimit() = runTest {
        val original = repository.open()
        val edited = repository.markEdited(
            original.copy(
                description = "DEMO observation",
                location = original.location.editLatitude(" 12,5 ").editLongitude("120").confirm(),
            ),
        )
        repository.save(edited)

        now += retentionMillis - 1
        val reopened = repository().open()

        assertEquals(edited.copy(requiresReview = true), reopened)
        assertEquals(reopened, storage.draft)
        assertEquals(reopened, repository().open())

        now++
        val fresh = repository().open()
        assertNotEquals(edited.clientRequestId, fresh.clientRequestId)
        assertEquals("", fresh.description)
        assertNull(fresh.location.point)
        assertEquals(now, fresh.observedAtEpochMillis)
        assertEquals(1, storage.deletions)
    }

    @Test
    fun meaningfulEditRestartsInactivityWindow() = runTest {
        val original = repository.open()
        now += retentionMillis - 1
        val edited = repository.markEdited(original.copy(description = "DEMO observation"))
        repository.save(edited)

        now++
        val reopened = repository.open()
        assertEquals(edited.clientRequestId, reopened.clientRequestId)
        assertEquals(edited.lastActivityEpochMillis, reopened.lastActivityEpochMillis)
    }

    @Test
    fun attachingAnAccountKeepsGuestFieldsButRequiresNewPointConfirmation() = runTest {
        val original = repository.open()
        val location = original.location.select(GeoPoint(12.0, 120.0)).confirm()
        val guest = repository.save(original.copy(description = "DEMO observation", location = location))
        now++

        val attached = repository.open(ownerId = "demo-account-a")

        assertEquals(
            guest.copy(
                ownerId = "demo-account-a",
                location = location.copy(confirmedPoint = null),
                requiresReview = true,
            ),
            attached,
        )
        assertFalse(attached.location.isConfirmed)
        assertFailsWith<IllegalStateException> { repository.save(guest) }
        assertEquals(0, storage.deletions)

        val confirmed = repository.save(attached.copy(location = attached.location.confirm()))
        assertTrue(repository.open(ownerId = "demo-account-a").location.isConfirmed)
        assertEquals(confirmed.clientRequestId, storage.draft?.clientRequestId)
    }

    @Test
    fun switchingAccountsAndSigningOutPurgeThePreviousOwnersDraft() = runTest {
        val original = repository.open(ownerId = "demo-account-a")
        val firstOwner = repository.save(original.copy(description = "DEMO private observation"))
        val secondOwner = repository.open(ownerId = "demo-account-b")

        assertNotEquals(firstOwner.clientRequestId, secondOwner.clientRequestId)
        assertEquals("", secondOwner.description)
        assertEquals("demo-account-b", secondOwner.ownerId)
        assertFailsWith<IllegalStateException> { repository.save(firstOwner) }

        repository.save(secondOwner.copy(description = "DEMO second private observation"))
        val signedOut = repository.open()

        assertNotEquals(secondOwner.clientRequestId, signedOut.clientRequestId)
        assertEquals("", signedOut.description)
        assertNull(signedOut.ownerId)
        assertEquals(2, storage.deletions)
    }

    @Test
    fun interruptedSubmissionRestoresAsRetryNeededWithoutChangingActivity() = runTest {
        val original = repository.open()
        val submitting = repository.save(original.copy(state = DraftState.Submitting))
        now++

        val recovered = repository().open()

        assertEquals(submitting.copy(state = DraftState.RetryNeeded, requiresReview = true), recovered)
        assertEquals(recovered, storage.draft)
    }

    @Test
    fun manualDeletionRejectsAnOldSaveAndAllowsANewId() = runTest {
        val original = repository.open()

        repository.delete()

        assertNull(storage.draft)
        assertFailsWith<IllegalStateException> { repository.save(original) }
        assertNotEquals(original.clientRequestId, repository.open().clientRequestId)
    }

    @Test
    fun observationAllowsExactlyFiveMinutesOfClockLeewayAndOlderTimes() {
        assertFalse(repository.isObservationInFuture(now + 5 * 60 * 1000L))
        assertTrue(repository.isObservationInFuture(now + 5 * 60 * 1000L + 1))
        assertFalse(repository.isObservationInFuture(now - retentionMillis))
    }

    private fun repository() = DraftRepository(storage, { now }, { "demo-request-${++nextId}" })

    private companion object {
        const val retentionMillis = 30 * 24 * 60 * 60 * 1000L
    }
}

internal class TestDraftStorage : DraftStorage {
    var draft: Draft? = null
        private set
    var deletions: Int = 0
        private set
    var beforeRead: suspend () -> Unit = {}
    var beforeWrite: suspend (Draft) -> Unit = {}
    var beforeDelete: suspend () -> Unit = {}

    override suspend fun read(): Draft? {
        beforeRead()
        return draft
    }

    override suspend fun write(draft: Draft) {
        beforeWrite(draft)
        this.draft = draft
    }

    override suspend fun delete() {
        beforeDelete()
        draft = null
        deletions++
    }
}
