package animalsos.report

import animalsos.auth.AuthApiError
import animalsos.auth.DocumentVersions
import animalsos.cases.CaseConfiguration
import animalsos.cases.CaseDetail
import animalsos.cases.CaseSessionFailure
import animalsos.cases.CaseStatus
import animalsos.cases.CaseSummary
import animalsos.cases.StubCaseApi
import animalsos.drafts.Draft
import animalsos.drafts.DraftAnimal
import animalsos.drafts.DraftChoice
import animalsos.drafts.DraftObservation
import animalsos.drafts.DraftRepository
import animalsos.drafts.DraftSituation
import animalsos.drafts.DraftSlot
import animalsos.drafts.DraftState
import animalsos.drafts.DraftUrgency
import animalsos.drafts.TestDraftStorage
import animalsos.location.GeoPoint
import animalsos.network.CaseResponseError
import animalsos.policy.PolicyCatalog
import animalsos.policy.PolicyDocument
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNotEquals
import kotlin.test.assertNotNull
import kotlin.test.assertNull
import kotlin.test.assertTrue
import kotlin.time.Instant
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.Job
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.awaitCancellation
import kotlinx.coroutines.test.TestScope
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import kotlinx.coroutines.withContext

@OptIn(ExperimentalCoroutinesApi::class)
class DraftPublicationTest {
    private val storage = TestDraftStorage()
    private val api = TestCaseApi()
    private var nextRequestId = 0
    private var now = 1_700_000_000_000L

    @Test
    fun theGuestCannotReplaceOrPublishAlongsideAnAccountDraftAndMustBeReviewedAfterAttachment() = runTest {
        val primary = controller()
        prepare(primary)
        val original = assertNotNull(storage.draft)
        val draft = DraftController(
            DraftRepository(storage, { now }, { "demo-request-${++nextRequestId}" }),
            backgroundScope, caseApi = api, openOnStart = false,
        )
        draft.openUnverifiedGuest()
        runCurrent()
        prepare(draft)
        val guest = assertNotNull(storage.guest)
        now += 2 * day
        assertNull(guest.ownerId)
        assertNull(guest.ugcRulesVersion)
        draft.publishDraft()
        draft.changeOwner("demo-account")
        runCurrent()
        assertEquals(original.clientRequestId, draft.state.value.draft?.clientRequestId)
        draft.chooseDraft(original.clientRequestId, DraftChoice.OpenGuest, "demo-account")
        runCurrent()
        assertEquals(DraftChoice.OpenPrimary, draft.state.value.choice)
        draft.chooseDraft(guest.clientRequestId, DraftChoice.AttachGuest, "demo-account")
        draft.acceptRules(true)
        draft.publishDraft()
        runCurrent()
        assertTrue(api.commands.isEmpty())
        assertEquals(original.clientRequestId, storage.draft?.clientRequestId)
        assertNull(storage.guest?.ownerId)
        draft.chooseDraft(guest.clientRequestId, DraftChoice.OpenPrimary, "demo-account")
        runCurrent()
        draft.deleteDraft(original.clientRequestId)
        runCurrent()
        assertNull(storage.draft)
        assertEquals(DraftChoice.AttachGuest, draft.state.value.choice)
        draft.chooseDraft(guest.clientRequestId, DraftChoice.AttachGuest, "demo-account")
        runCurrent()
        val attached = assertNotNull(draft.state.value.draft)
        assertEquals("demo-account", attached.ownerId)
        assertEquals(guest.clientRequestId, attached.clientRequestId)
        assertEquals(guest.observedAtEpochMillis, attached.observedAtEpochMillis)
        assertTrue(attached.requiresReview)
        assertFalse(attached.location.isConfirmed)
        assertNull(attached.ugcRulesVersion)
        assertNull(storage.guest)
        draft.deleteDraft(guest.clientRequestId, DraftSlot.OfflineGuest)
        draft.publishDraft()
        draft.confirmPoint()
        runCurrent()
        assertFalse(draft.state.value.canPublish)
        draft.acceptRules(true)
        runCurrent()
        assertTrue(draft.state.value.canPublish)
        assertTrue(api.commands.isEmpty())
        draft.publishDraft()
        runCurrent()
        assertEquals(guest.clientRequestId, api.commands.single().clientRequestId)
        assertEquals(guest.observedAtEpochMillis, api.commands.single().observedAtEpochMillis)
    }

    @Test
    fun submittingSurvivesProcessDeathAndReplaysTheFrozenDraft() = runTest {
        val process = SupervisorJob(backgroundScope.coroutineContext[Job])
        val first = controller(scope = CoroutineScope(backgroundScope.coroutineContext + process))
        prepare(first)
        api.send = { command ->
            assertEquals(command, storage.draft)
            awaitCancellation()
        }

        first.publishDraft()
        first.publishDraft()
        runCurrent()
        val sent = assertNotNull(storage.draft)
        assertEquals(DraftState.Submitting, sent.state)
        assertEquals("demo-ugc-v1", sent.ugcRulesVersion)
        assertEquals(listOf(sent), api.commands)
        process.cancel()
        runCurrent()

        now += 2 * day
        api.config = CaseConfiguration(reportsEnabled = false, ugcRulesVersion = "unavailable-ugc")
        val restarted = controller()
        val pending = assertNotNull(restarted.state.value.draft)
        assertEquals(sent.copy(state = DraftState.RetryNeeded), pending)
        assertTrue(restarted.state.value.canPublish)
        restarted.editDescription("DEMO changed")
        restarted.editLongitude("23")
        restarted.editObservation(now + 1_000_000)
        restarted.editAnimalType(DraftAnimal.Cat)
        restarted.acceptRules(false)
        restarted.deleteDraft()
        restarted.archiveConflict(sent.clientRequestId, "demo-account")
        assertEquals(pending, restarted.state.value.draft)
        assertFalse(restarted.state.value.observationInFuture)

        api.send = { command -> confirmedCase(command) }
        restarted.publishDraft()
        runCurrent()
        assertEquals(listOf(sent, sent), api.commands)
        assertEquals(confirmedCase(sent), restarted.state.value.publishedCase)
        assertNotEquals(sent.clientRequestId, storage.draft?.clientRequestId)
    }

    @Test
    fun transportDecodeAndUnavailableFailuresKeepTheOriginalCommand() = runTest {
        val draft = controller()
        prepare(draft)
        val failures = listOf(
            CaseSessionFailure(7),
            IllegalStateException("DEMO disconnected transport"),
            CaseResponseError(),
            AuthApiError(503, "PROVIDER_UNAVAILABLE", null),
            AuthApiError(409, "REQUEST_IN_PROGRESS", 2),
        )
        for (failure in failures) {
            api.send = { throw failure }
            draft.publishDraft()
            runCurrent()
            val pending = assertNotNull(draft.state.value.draft)
            assertEquals(DraftState.RetryNeeded, pending.state)
            assertEquals(pending, storage.draft)
            assertEquals(DraftPublicationError.Unavailable, draft.state.value.publication.error)
            assertNull(draft.state.value.publishedCase)
        }
        assertEquals(failures.size, api.commands.size)
        assertEquals(1, api.commands.distinct().size)
        val command = api.commands.first()
        draft.archiveConflict(command.clientRequestId, "demo-account")
        now += 2 * day
        runCurrent()
        assertNull(storage.archive)
        val replay = controller()
        api.send = ::confirmedCase
        replay.publishDraft()
        runCurrent()
        assertEquals(command, api.commands.last())
        assertEquals(confirmedCase(command), replay.state.value.publishedCase)
    }

    @Test
    fun bothPermanentConflictsRequireAnExplicitOwnerArchiveEvenWhenOfflineAfterRestart() = runTest {
        for (code in listOf("IDEMPOTENCY_KEY_REUSED", "CLIENT_REQUEST_ID_REUSED")) {
            api.offline = false
            val editor = controller()
            prepare(editor)
            val attempts = api.commands.size
            api.send = { throw AuthApiError(409, code, null) }
            editor.publishDraft()
            runCurrent()
            val original = api.commands.last()
            val conflict = original.copy(state = DraftState.Conflict)
            assertEquals(conflict, storage.draft)
            assertEquals(DraftPublicationError.Conflict, editor.state.value.publication.error)
            assertNull(editor.state.value.publishedCase)

            now += 2 * day
            api.offline = true
            val restarted = controller()
            assertEquals(conflict, restarted.state.value.draft)
            assertEquals(DraftPublicationError.Conflict, restarted.state.value.publication.error)
            assertFalse(restarted.state.value.canPublish)
            restarted.publishDraft()
            restarted.editDescription("DEMO changed")
            restarted.deleteDraft()
            restarted.archiveConflict(conflict.clientRequestId, "demo-other")
            restarted.archiveConflict("demo-stale", "demo-account")
            runCurrent()
            assertEquals(conflict, storage.draft)
            assertNull(storage.archive)

            restarted.archiveConflict(conflict.clientRequestId, "demo-account")
            restarted.archiveConflict(conflict.clientRequestId, "demo-account")
            runCurrent()
            val archived = conflict.copy(lastActivityEpochMillis = now)
            assertEquals(archived, storage.archive)
            val fresh = assertNotNull(storage.draft)
            assertNotEquals(conflict.clientRequestId, fresh.clientRequestId)
            assertTrue(fresh.description.isEmpty())
            assertNull(fresh.location.point)
            assertNull(fresh.ugcRulesVersion)
            val reopened = controller()
            assertEquals(archived, reopened.state.value.archive)
            assertEquals(fresh.clientRequestId, reopened.state.value.draft?.clientRequestId)
            reopened.publishDraft()
            reopened.deleteArchive(archived.clientRequestId, "demo-other")
            reopened.deleteArchive("demo-stale", "demo-account")
            runCurrent()
            assertEquals(archived, storage.archive)
            reopened.deleteArchive(archived.clientRequestId, "demo-account")
            runCurrent()
            assertNull(storage.archive)
            assertEquals(attempts + 1, api.commands.size)
        }
    }

    @Test
    fun anArchiveCannotBeOverwrittenOrPublishedAndNeverBlocksAnUnrelatedReport() = runTest {
        val editor = controller()
        val first = conflict(editor)
        editor.archiveConflict(first.clientRequestId, "demo-account")
        runCurrent()
        prepare(editor)
        api.send = ::confirmedCase
        editor.publishDraft()
        runCurrent()
        assertNotNull(editor.state.value.publishedCase)
        assertNotEquals(first.clientRequestId, api.commands.last().clientRequestId)
        assertEquals(first, storage.archive)

        editor.clearPublishedCase()
        val second = conflict(editor)
        editor.archiveConflict(second.clientRequestId, "demo-account")
        runCurrent()
        assertEquals(first, storage.archive)
        assertEquals(second, storage.draft)
        storage.beforeDelete = { error("DEMO delete failed") }
        editor.deleteArchive(first.clientRequestId, "demo-account")
        runCurrent()
        assertTrue(editor.state.value.archiveDeleteFailed)
        assertEquals(first, editor.state.value.archive)
        storage.beforeDelete = {}
        editor.deleteArchive(first.clientRequestId, "demo-account")
        runCurrent()
        editor.archiveConflict(second.clientRequestId, "demo-account")
        runCurrent()
        assertEquals(second, editor.state.value.archive)
        assertEquals(3, api.commands.size)
    }

    @Test
    fun aFailedMoveLeavesTheOriginalConflictAndAnUnverifiedSessionCannotReadIt() = runTest {
        val editor = controller()
        val original = conflict(editor)
        storage.beforeWrite = { error("DEMO disk full") }
        editor.archiveConflict(original.clientRequestId, "demo-account")
        runCurrent()
        assertEquals(DraftErrorOperation.Open, editor.state.value.errorOperation)
        assertEquals(original, storage.draft)
        assertNull(storage.archive)
        storage.beforeWrite = {}
        editor.retry()
        runCurrent()
        assertEquals(original, editor.state.value.draft)
        editor.archiveConflict(original.clientRequestId, "demo-account")
        runCurrent()
        storage.reads.clear()
        editor.openUnverifiedGuest()
        runCurrent()
        assertNull(editor.state.value.archive)
        assertEquals(listOf(DraftSlot.OfflineGuest), storage.reads)
        assertEquals(original, storage.archive)
        editor.changeOwner("demo-account")
        runCurrent()
        assertEquals(original, editor.state.value.archive)
        editor.changeOwner("demo-other")
        assertNull(editor.state.value.archive)
        runCurrent()
        assertNull(editor.state.value.archive)
        assertNull(storage.archive)
        assertEquals(1, api.commands.size)
    }

    @Test
    fun expiredArchiveIsHiddenOnDeleteFailureAndRetriedWithoutTouchingTheNewerDraft() = runTest {
        val editor = controller()
        val original = conflict(editor)
        editor.archiveConflict(original.clientRequestId, "demo-account")
        runCurrent()
        now += 29 * day
        editor.editDescription("DEMO later")
        runCurrent()
        val active = assertNotNull(storage.draft)
        now += day
        var attempts = 0
        storage.beforeDelete = { if (++attempts == 1) error("DEMO temporarily unavailable") }
        editor.onForeground()
        assertNull(editor.state.value.archive)
        runCurrent()
        assertEquals(1, attempts)
        assertEquals(original, storage.archive)
        assertNull(editor.state.value.archive)
        assertEquals(active, editor.state.value.draft)

        editor.onForeground()
        runCurrent()
        assertEquals(2, attempts)
        assertNull(storage.archive)
        assertNull(editor.state.value.archive)
        assertEquals(active, storage.draft)
        assertEquals(active, editor.state.value.draft)
        val next = conflict(editor)
        editor.archiveConflict(next.clientRequestId, "demo-account")
        runCurrent()
        editor.onForeground()
        runCurrent()
        assertEquals(next, storage.archive)
    }

    @Test
    fun unverifiedSessionDoesNotRetryAnExpiredAccountArchiveDeletion() = runTest {
        val editor = controller()
        val original = conflict(editor)
        editor.archiveConflict(original.clientRequestId, "demo-account")
        runCurrent()
        now += 29 * day
        editor.editDescription("DEMO later")
        runCurrent()
        now += day
        storage.beforeDelete = { error("DEMO temporarily unavailable") }
        editor.onForeground()
        runCurrent()
        storage.beforeDelete = {}
        editor.onForeground()
        editor.openUnverifiedGuest()
        runCurrent()
        editor.onForeground()
        runCurrent()
        assertNull(editor.state.value.archive)
        assertEquals(original, storage.archive)
        editor.changeOwner("demo-account")
        runCurrent()
        assertNull(storage.archive)
        assertEquals("DEMO later", editor.state.value.draft?.description)
    }

    @Test
    fun failedArchiveCleanupOnSignOutMustFinishBeforeTheSameOwnerCanReturn() = runTest {
        val editor = controller()
        val original = conflict(editor)
        editor.archiveConflict(original.clientRequestId, "demo-account")
        runCurrent()
        editor.openUnverifiedGuest()
        runCurrent()
        editor.editDescription("DEMO separate guest")
        runCurrent()
        editor.changeOwner("demo-account")
        runCurrent()
        val guest = assertNotNull(storage.guest)
        assertEquals(original, editor.state.value.archive)

        storage.beforeDelete = { if (storage.draft == null) error("DEMO archive unavailable") }
        editor.changeOwner(null)
        runCurrent()
        assertEquals(DraftErrorOperation.Open, editor.state.value.errorOperation)
        assertNull(editor.state.value.archive)
        assertNull(storage.draft)
        assertEquals(original, storage.archive)
        assertEquals(guest, storage.guest)

        storage.beforeDelete = {}
        editor.changeOwner("demo-account")
        runCurrent()
        assertNull(storage.archive)
        assertNull(editor.state.value.archive)
        assertEquals(guest.clientRequestId, editor.state.value.draft?.clientRequestId)
        assertEquals(guest.description, editor.state.value.draft?.description)
        assertEquals(DraftChoice.AttachGuest, editor.state.value.choice)
    }

    @Test
    fun failedAccountSwitchCannotResurrectPrivateRowsOrBlockTheUnverifiedGuest() = runTest {
        val editor = controller()
        val original = conflict(editor)
        editor.archiveConflict(original.clientRequestId, "demo-account")
        runCurrent()
        editor.editDescription("DEMO private")
        runCurrent()
        storage.beforeDelete = { error("DEMO unavailable") }
        editor.changeOwner("demo-other")
        runCurrent()
        assertEquals(DraftErrorOperation.Open, editor.state.value.errorOperation)
        assertEquals(original, storage.archive)
        assertEquals("DEMO private", storage.draft?.description)

        storage.reads.clear()
        editor.openUnverifiedGuest()
        runCurrent()
        assertEquals(listOf(DraftSlot.OfflineGuest), storage.reads)
        assertNull(editor.state.value.archive)
        assertEquals(original, storage.archive)
        editor.editDescription("DEMO separate guest")
        runCurrent()
        storage.beforeDelete = {}
        editor.changeOwner("demo-account")
        runCurrent()
        assertNull(storage.draft)
        assertNull(storage.archive)
        assertNull(editor.state.value.archive)
        assertEquals("DEMO separate guest", editor.state.value.draft?.description)
        assertNull(editor.state.value.draft?.ownerId)
    }

    @Test
    fun aSupersededAccountChangeNeverDeletesAnUnownedPrimary() = runTest {
        val editor = DraftController(
            DraftRepository(storage, { now }, { "demo-request-${++nextRequestId}" }),
            backgroundScope, caseApi = api,
        )
        runCurrent()
        editor.editDescription("DEMO guest in primary")
        runCurrent()
        val unowned = assertNotNull(storage.draft)
        editor.changeOwner("demo-account")
        editor.changeOwner(null)
        runCurrent()
        assertEquals(unowned.clientRequestId, storage.draft?.clientRequestId)
        assertEquals(unowned.description, editor.state.value.draft?.description)
        assertNull(storage.draft?.ownerId)
    }

    @Test
    fun archivedContentExpiresSeparatelyAndIsPurgedOnLogoutAndAccountDeletion() = runTest {
        val editor = controller()
        val original = conflict(editor)
        editor.archiveConflict(original.clientRequestId, "demo-account")
        runCurrent()
        now += 29 * day
        editor.editDescription("DEMO later")
        runCurrent()
        val later = storage.draft
        now += day
        editor.onForeground()
        assertNull(editor.state.value.archive)
        runCurrent()
        assertNull(storage.archive)
        assertEquals(later, storage.draft)

        val second = conflict(editor)
        editor.archiveConflict(second.clientRequestId, "demo-account")
        runCurrent()
        assertEquals(second, storage.archive)
        editor.changeOwner(null)
        runCurrent()
        assertNull(storage.archive)
        editor.changeOwner("demo-account")
        runCurrent()
        val third = conflict(editor)
        editor.archiveConflict(third.clientRequestId, "demo-account")
        runCurrent()
        assertEquals(third, storage.archive)
        editor.beginDeletedOwnerCleanup("demo-account")
        editor.finishDeletedOwnerCleanup()
        assertNull(storage.archive)
        assertNull(editor.state.value.archive)
    }

    @Test
    fun acceptingRulesAloneDoesNotFixTheObservationTime() = runTest {
        val editor = controller()
        editor.acceptRules(true)
        runCurrent()
        assertTrue(assertNotNull(storage.draft).observationIsDefault)
        now += 2 * day
        editor.editDescription("DEMO sighting")
        runCurrent()
        assertEquals(now, storage.draft?.observedAtEpochMillis)
    }

    private fun TestScope.conflict(editor: DraftController): Draft {
        prepare(editor)
        api.send = { throw AuthApiError(409, "CLIENT_REQUEST_ID_REUSED", null) }
        editor.publishDraft()
        runCurrent()
        val draft = assertNotNull(storage.draft)
        assertEquals(DraftState.Conflict, draft.state)
        return draft
    }

    @Test
    fun errorsKnownToRejectPublicationRestoreAnEditableDraft() = runTest {
        val controller = controller()
        prepare(controller)
        api.send = { throw AuthApiError(400, "OUTSIDE_SERVICE_AREA", null) }
        controller.publishDraft()
        runCurrent()
        val rejected = assertNotNull(storage.draft)
        assertEquals(DraftState.Draft, rejected.state)
        assertEquals(DraftPublicationError.OutsideCoverage, controller.state.value.publication.error)

        controller.selectPoint(GeoPoint(10.0, 20.0))
        controller.confirmPoint()
        runCurrent()
        api.send = { throw AuthApiError(409, "DOCUMENT_VERSION_CONFLICT", null) }
        controller.publishDraft()
        runCurrent()
        val policyRejected = assertNotNull(storage.draft)
        assertEquals(rejected.clientRequestId, policyRejected.clientRequestId)
        assertEquals(DraftState.Draft, policyRejected.state)
        assertNull(policyRejected.ugcRulesVersion)
        assertEquals(DraftPublicationError.PolicyChanged, controller.state.value.publication.error)
        assertFalse(controller.state.value.canPublish)
        assertEquals(2, api.commands.size)
    }

    @Test
    fun aLocalSaveFailurePreventsPostingUntilStorageRecovers() = runTest {
        val controller = controller()
        prepare(controller)
        val editable = storage.draft
        storage.beforeWrite = { error("DEMO storage failure") }
        controller.publishDraft()
        runCurrent()

        assertTrue(api.commands.isEmpty())
        assertEquals(editable, controller.state.value.draft)
        assertEquals(DraftErrorOperation.Save, controller.state.value.errorOperation)

        storage.beforeWrite = {}
        controller.retry()
        runCurrent()
        controller.publishDraft()
        runCurrent()
        assertEquals(1, api.commands.size)
        assertNotNull(controller.state.value.publishedCase)
    }

    @Test
    fun localCleanupFailureKeepsTheConfirmationAndNeverRepublishes() = runTest {
        val controller = controller()
        prepare(controller)
        storage.beforeDelete = { error("DEMO cleanup failure") }
        controller.publishDraft()
        runCurrent()

        assertEquals(DraftErrorOperation.Delete, controller.state.value.errorOperation)
        assertEquals(confirmedCase(api.commands.single()), controller.state.value.publishedCase)
        assertNull(controller.state.value.draft)
        controller.publishDraft()
        runCurrent()
        assertEquals(1, api.commands.size)

        storage.beforeDelete = {}
        controller.clearPublishedCase()
        controller.retry()
        runCurrent()
        assertNotEquals(api.commands.single().clientRequestId, storage.draft?.clientRequestId)
        assertNull(controller.state.value.publishedCase)
    }

    @Test
    fun aLatePrivateResponseCannotClearTheNextOwnersDraftOrOpenTheCase() = runTest {
        val controller = controller()
        prepare(controller)
        val lateResponse = CompletableDeferred<CaseDetail>()
        api.send = { withContext(NonCancellable) { lateResponse.await() } }
        controller.publishDraft()
        runCurrent()
        val sent = api.commands.single()

        controller.changeOwner("demo-other-account")
        runCurrent()
        controller.editDescription("DEMO other draft")
        runCurrent()
        val other = assertNotNull(storage.draft)
        assertEquals("demo-other-account", other.ownerId)
        assertNotEquals(sent.clientRequestId, other.clientRequestId)

        lateResponse.complete(confirmedCase(sent))
        runCurrent()
        assertEquals(other, storage.draft)
        assertEquals(other, controller.state.value.draft)
        assertNull(controller.state.value.publishedCase)
    }

    @Test
    fun freshPublicationRequiresTheVersionOfRulesDisplayedToTheReporter() = runTest {
        api.config = CaseConfiguration(reportsEnabled = true, ugcRulesVersion = "future-ugc")
        val controller = controller()
        prepare(controller)
        assertNull(storage.draft?.ugcRulesVersion)
        assertFalse(controller.state.value.canPublish)
        controller.publishDraft()
        runCurrent()
        assertTrue(api.commands.isEmpty())
    }

    @Test
    fun refreshingConfigurationRestoresPublicationWithoutLosingTheDraft() = runTest {
        val enabled = api.config
        val paused = enabled.copy(reportsEnabled = false)
        api.config = paused
        val controller = controller()
        prepare(controller)
        val draft = assertNotNull(controller.state.value.draft)
        assertFalse(controller.state.value.canPublish)
        assertNull(draft.ugcRulesVersion)

        api.config = enabled
        controller.loadPublicationConfiguration()
        runCurrent()
        assertEquals(draft, controller.state.value.draft)
        controller.acceptRules(true)
        runCurrent()
        assertTrue(controller.state.value.canPublish)

        api.send = {
            api.config = paused
            throw AuthApiError(403, "SERVICE_READ_ONLY", null)
        }
        controller.publishDraft()
        runCurrent()
        val parked = assertNotNull(controller.state.value.draft)
        assertEquals(DraftPublicationError.ReadOnly, controller.state.value.publication.error)
        assertFalse(controller.state.value.canPublish)
        assertEquals(DraftState.Draft, parked.state)

        api.config = enabled
        controller.loadPublicationConfiguration()
        runCurrent()
        assertNull(controller.state.value.publication.error)
        assertEquals(parked, controller.state.value.draft)
        assertTrue(controller.state.value.canPublish)
    }

    @Test
    fun pilotRequiresAllPackagedRevisionsAndKeepsTheDraftWhenVersionsChange() = runTest {
        val versions = DocumentVersions("pilot-terms", "pilot-privacy")
        val policies = PolicyCatalog(
            versions, "pilot-rules", mapOf("en" to PolicyDocument.entries.associateWith { "DEMO fixture" }), "en",
        )
        val current = CaseConfiguration(true, policies.rulesVersion, documents = versions)
        api.config = current.copy(documents = versions.copy(privacy = "new-privacy"))
        val draft = controller(policies = policies)
        prepare(draft)
        assertFalse(draft.state.value.publication.canAcceptRules)
        assertFalse(draft.state.value.canPublish)
        val saved = assertNotNull(storage.draft)
        assertNull(saved.ugcRulesVersion)
        assertEquals("DEMO description", saved.description)
        assertTrue(saved.location.isConfirmed)

        api.config = current
        draft.loadPublicationConfiguration()
        runCurrent()
        assertTrue(draft.state.value.publication.canAcceptRules)
        draft.acceptRules(true)
        runCurrent()
        assertTrue(draft.state.value.canPublish)

        api.config = current.copy(ugcRulesVersion = "other-rules")
        draft.loadPublicationConfiguration()
        runCurrent()
        assertFalse(draft.state.value.canPublish)
        draft.publishDraft()
        runCurrent()
        assertTrue(api.commands.isEmpty())
        assertEquals(saved.clientRequestId, storage.draft?.clientRequestId)
        assertEquals(saved.description, storage.draft?.description)
    }

    private fun TestScope.controller(
        scope: CoroutineScope = backgroundScope,
        policies: PolicyCatalog = PolicyCatalog.Development,
    ): DraftController {
        val repository = DraftRepository(storage, { now }, { "demo-request-${++nextRequestId}" })
        val controller = DraftController(repository, scope, caseApi = api, openOnStart = false, policies = policies)
        controller.changeOwner("demo-account")
        runCurrent()
        return controller
    }

    private fun TestScope.prepare(controller: DraftController) {
        controller.editAnimalType(DraftAnimal.Dog)
        controller.editSituation(DraftSituation.Injured)
        controller.editUrgency(DraftUrgency.Urgent)
        controller.editObservationFlag(DraftObservation.VisibleInjury, true)
        controller.editObservationFlag(DraftObservation.NotMoving, true)
        controller.editDescription("DEMO description")
        controller.editPrivateLandmark("DEMO landmark")
        controller.editReporterIsNearby(true)
        controller.selectPoint(GeoPoint(12.0, 22.0))
        controller.confirmPoint()
        controller.acceptRules(true)
        runCurrent()
    }

    private class TestCaseApi : StubCaseApi() {
        var config = CaseConfiguration(reportsEnabled = true, ugcRulesVersion = "demo-ugc-v1")
        val commands = mutableListOf<Draft>()
        var send: suspend (Draft) -> CaseDetail = ::confirmedCase

        var offline = false

        override suspend fun configuration(): CaseConfiguration {
            if (offline) throw AuthApiError(503, "PROVIDER_UNAVAILABLE", null)
            return config
        }

        override suspend fun publish(draft: Draft): CaseDetail {
            commands += draft
            return send(draft)
        }

    }

    private companion object {
        const val day = 24 * 60 * 60 * 1000L

        fun confirmedCase(draft: Draft): CaseDetail {
            val timestamp = Instant.fromEpochMilliseconds(draft.observedAtEpochMillis)
            return CaseDetail(
                summary = CaseSummary(
                    id = "00000000-0000-4000-8000-000000000099",
                    animalType = draft.animalType,
                    situation = draft.situation,
                    status = CaseStatus.Open,
                    observedAt = timestamp,
                    updatedAt = timestamp,
                    approximatePoint = null,
                    district = null,
                ),
                description = draft.description,
                exactPoint = draft.location.confirmedPoint,
                version = 1L,
            )
        }
    }
}
