package animalsos.report

import animalsos.auth.AuthApiError
import animalsos.auth.DocumentVersions
import animalsos.cases.CaseConfiguration
import animalsos.cases.CaseDetail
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
    }

    @Test
    fun publicationConflictsKeepTheFrozenCommandUntilTheOriginalIsConfirmed() = runTest {
        val controller = controller()
        prepare(controller)

        for (code in listOf("IDEMPOTENCY_KEY_REUSED", "CLIENT_REQUEST_ID_REUSED")) {
            api.send = { throw AuthApiError(409, code, null) }
            controller.publishDraft()
            runCurrent()

            val original = api.commands.first()
            assertEquals(DraftPublicationError.Conflict, controller.state.value.publication.error)
            assertNull(controller.state.value.publishedCase)
            assertEquals(original.copy(state = DraftState.RetryNeeded), storage.draft)
            controller.editDescription("DEMO subsequent edit")
        }

        api.send = ::confirmedCase
        controller.publishDraft()
        runCurrent()
        val original = api.commands.first()
        assertEquals(listOf(original, original, original), api.commands)
        assertEquals(confirmedCase(original), controller.state.value.publishedCase)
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

        override suspend fun configuration() = config

        override suspend fun publish(draft: Draft): CaseDetail {
            commands += draft
            return send(draft)
        }

    }

    private companion object {
        const val now = 1_700_000_000_000L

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
