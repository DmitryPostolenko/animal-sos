package animalsos.drafts

import animalsos.location.GeoPoint
import animalsos.report.LocationSelection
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
    fun offlineEditingNeverReadsOrPurgesThePrimaryEvenAfterRestart() = runTest {
        val primary = repository.open("demo-owner").copy(
            description = "DEMO signed in",
            location = LocationSelection().select(GeoPoint(12.0, 120.0)).confirm(),
            state = DraftState.Submitting,
            ugcRulesVersion = "demo-rules",
        )
        repository.save(primary)
        storage.reads.clear()
        val offline = repository.openEditor(null, DraftTarget.Unverified)
        assertEquals(DraftSlot.OfflineGuest, offline.slot)
        assertNull(offline.choice)
        assertNull(offline.draft.ownerId)
        assertNotEquals(primary.clientRequestId, offline.draft.clientRequestId)
        assertNull(offline.draft.location.point)
        assertEquals("", offline.draft.description)
        assertFailsWith<IllegalStateException> { repository.save(primary) }
        val edit = repository.save(offline.draft.copy(description = "DEMO local"))
        val reopened = repository().openEditor(null, DraftTarget.Unverified)
        assertEquals(edit.copy(requiresReview = true), reopened.draft)
        assertEquals(listOf(DraftSlot.OfflineGuest, DraftSlot.OfflineGuest), storage.reads)
        assertEquals(primary, storage.draft)
        val verified = repository().openEditor("demo-owner", DraftTarget.Primary)
        assertEquals(primary.copy(state = DraftState.RetryNeeded), verified.draft)
        assertEquals(DraftChoice.OpenGuest, verified.choice)
        assertEquals(reopened.draft, storage.guest)
    }

    @Test
    fun aLegacyGuestAndAnOfflineGuestStayDistinctAfterVerificationAndAccountChange() = runTest {
        val legacy = repository.save(repository.open().copy(description = "DEMO original"))
        val offline = repository.openEditor(null, DraftTarget.Unverified).draft
        val guest = repository.save(offline.copy(description = "DEMO local"))
        val linked = repository.openEditor("demo-a", DraftTarget.Primary)
        assertEquals("demo-a", linked.draft.ownerId)
        assertEquals(legacy.clientRequestId, linked.draft.clientRequestId)
        assertEquals(DraftChoice.OpenGuest, linked.choice)
        assertFalse(storage.attachGuest(guest.clientRequestId, "demo-a"))
        assertEquals(linked.draft, storage.draft)
        assertEquals(guest, storage.guest)
        val other = repository.openEditor("demo-b", DraftTarget.Primary)
        assertNull(storage.draft)
        assertEquals(guest.clientRequestId, other.draft.clientRequestId)
        assertNull(other.draft.ownerId)
        assertEquals(DraftChoice.AttachGuest, other.choice)
        assertFailsWith<IllegalStateException> { repository.save(linked.draft) }
        assertFailsWith<IllegalStateException> { repository.attachGuest(legacy.clientRequestId, "demo-b") }
    }

    @Test
    fun guestExpiryCannotPurgeTheHiddenPrimaryAndExpiredDataCannotBeAdopted() = runTest {
        val primary = repository.open("demo-owner")
        val guest = repository.openEditor(null, DraftTarget.Unverified).draft
        repository.save(guest.copy(description = "DEMO expired"))
        now += retentionMillis
        val refreshed = repository.openEditor(null, DraftTarget.Unverified).draft
        repository.save(refreshed.copy(description = "DEMO recent"))
        assertNotEquals(guest.clientRequestId, refreshed.clientRequestId)
        assertEquals(primary, storage.draft)
        assertEquals(1, storage.deletions)
        assertEquals(DraftChoice.AttachGuest, repository.openEditor("demo-owner", DraftTarget.Primary).choice)
        now += retentionMillis
        repository.attachGuest(refreshed.clientRequestId, "demo-owner")
        assertNull(storage.draft)
        assertNotEquals(refreshed.clientRequestId, repository.open("demo-owner").clientRequestId)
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
    var guest: Draft? = null
        private set
    var archive: Draft? = null
        private set
    val reads = mutableListOf<DraftSlot>()
    var deletions: Int = 0
        private set
    var beforeRead: suspend () -> Unit = {}
    var beforeWrite: suspend (Draft) -> Unit = {}
    var beforeDelete: suspend () -> Unit = {}

    override suspend fun read(slot: DraftSlot): Draft? {
        reads += slot
        beforeRead()
        return when (slot) {
            DraftSlot.Primary -> draft
            DraftSlot.OfflineGuest -> guest
            DraftSlot.Archive -> archive
        }
    }

    override suspend fun write(draft: Draft, slot: DraftSlot) {
        beforeWrite(draft)
        if (slot == DraftSlot.Primary) this.draft = draft else {
            check(slot == DraftSlot.OfflineGuest && draft.ownerId == null && draft.state == DraftState.Draft)
            guest = draft
        }
    }

    override suspend fun delete(slot: DraftSlot) {
        beforeDelete()
        when (slot) {
            DraftSlot.Primary -> draft = null
            DraftSlot.OfflineGuest -> guest = null
            DraftSlot.Archive -> archive = null
        }
        deletions++
    }

    override suspend fun archiveConflict(requestId: String, ownerId: String, archivedAt: Long): Boolean {
        val current = draft ?: return false
        if (current.state != DraftState.Conflict || current.clientRequestId != requestId ||
            current.ownerId != ownerId || archive != null
        ) return false
        val copy = current.copy(lastActivityEpochMillis = archivedAt)
        beforeWrite(copy)
        archive = copy
        draft = null
        return true
    }

    override suspend fun deleteArchive(requestId: String, ownerId: String): Boolean {
        val current = archive ?: return false
        if (current.clientRequestId != requestId || current.ownerId != ownerId) return false
        delete(DraftSlot.Archive)
        return true
    }

    override suspend fun attachGuest(requestId: String, ownerId: String): Boolean {
        val previous = guest ?: return false
        if (draft != null || previous.clientRequestId != requestId || previous.ownerId != null || previous.state != DraftState.Draft) return false
        draft = previous.copy(
            ownerId = ownerId, requiresReview = true, ugcRulesVersion = null,
            location = previous.location.copy(confirmedPoint = null),
        )
        guest = null
        return true
    }
}
