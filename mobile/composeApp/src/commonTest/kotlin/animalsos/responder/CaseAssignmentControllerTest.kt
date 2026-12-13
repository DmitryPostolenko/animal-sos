package animalsos.responder

import animalsos.auth.AuthApiError
import animalsos.cases.CaseAction
import animalsos.cases.CaseActionNote
import animalsos.cases.CaseActionResult
import animalsos.cases.CaseDetail
import animalsos.cases.CaseEventsPage
import animalsos.cases.CaseEventType
import animalsos.cases.CaseOutcome
import animalsos.cases.CaseStatus
import animalsos.cases.CaseSummary
import animalsos.cases.CaseTimelineEvent
import animalsos.cases.ClosedCaseSummary
import animalsos.drafts.DraftAnimal
import animalsos.drafts.DraftSituation
import animalsos.drafts.DraftUrgency
import animalsos.location.GeoPoint
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.launch
import kotlinx.coroutines.test.advanceTimeBy
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import kotlinx.coroutines.withContext
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNotNull
import kotlin.test.assertNull
import kotlin.test.assertTrue
import kotlin.time.Instant

@OptIn(ExperimentalCoroutinesApi::class)
class CaseAssignmentControllerTest {
    @Test
    fun restoredAssignmentRechecksAccessAfterInterruptedReadOnBothLists() = runTest {
        val id = "00000000-0000-4000-8000-000000000071"
        for (list in AssignmentList.entries) {
            val reads = mutableListOf<String>()
            val api = object : StubAssignmentApi() {
                override suspend fun assignment(ownerId: String, caseId: String): AssignmentView {
                    reads += caseId
                    return when (reads.size) {
                        1 -> privateView(id)
                        2 -> CompletableDeferred<AssignmentView>().await()
                        else -> throw AuthApiError(403, null, null)
                    }
                }
            }
            val controller = CaseAssignmentController(api, backgroundScope, { owner })
            val selected = AssignmentUiState(owner, list, detail = AssignmentDetailState(id, view = privateView(id)))
            val saved = assertNotNull(AssignmentRoute.save(selected))
            assertEquals(listOf(owner, list.wire, id), saved)
            controller.show(owner, list, AssignmentRoute(saved))
            runCurrent()
            assertNotNull(controller.state.value.detail?.view?.participant)
            controller.hide(owner, list)
            controller.show(owner, list, AssignmentRoute(saved))
            runCurrent()
            assertNull(controller.state.value.detail?.view)
            assertFalse(assertNotNull(controller.state.value.detail).canClose)
            val interrupted = assertNotNull(AssignmentRoute.save(controller.state.value))
            controller.hide(owner, list)
            controller.show(owner, list, AssignmentRoute(interrupted))
            runCurrent()
            val denied = assertNotNull(controller.state.value.detail)
            assertNull(denied.view)
            assertEquals(ResponderIssue.Forbidden, denied.issue)
            assertTrue(denied.canClose)
            assertEquals(listOf(id, id, id), reads)
            controller.close(owner, list)
            runCurrent()
            assertNull(AssignmentRoute.save(controller.state.value))
            assertTrue(controller.state.value.page.loaded)
        }
    }

    @Test
    fun recreationDoesNotRepeatAnAmbiguousClaimOrOverrideRecovery() = runTest {
        val list = AssignmentList.Active
        val calls = mutableListOf<String>()
        val api = object : StubAssignmentApi() {
            override suspend fun claim(ownerId: String, caseId: String, version: Long, key: String): AssignmentView {
                calls += "claim"
                error("Lost receipt")
            }

            override suspend fun assignment(ownerId: String, caseId: String): AssignmentView {
                calls += "read:$caseId"
                return privateView()
            }
        }
        val controller = CaseAssignmentController(api, backgroundScope, { owner })
        controller.show(owner, list)
        runCurrent()
        controller.claim(owner, eligible())
        runCurrent()
        controller.hide(owner, list)
        val stale = AssignmentRoute(listOf(owner, list.wire, "00000000-0000-4000-8000-000000000071"))
        controller.show(owner, list, stale)
        runCurrent()
        assertEquals(listOf("claim", "read:case", "read:case"), calls)
        val detail = assertNotNull(controller.state.value.detail)
        assertTrue(detail.canRetry)
        assertFalse(detail.canClose)
    }

    @Test
    fun replacedOwnerWrongListOrMalformedRouteNeverOpensAssignment() = runTest {
        val list = AssignmentList.Accepted
        val id = "00000000-0000-4000-8000-000000000071"
        var reads = 0
        val api = object : StubAssignmentApi() {
            override suspend fun assignment(ownerId: String, caseId: String): AssignmentView {
                reads++
                return privateView(id)
            }
        }
        val controller = CaseAssignmentController(api, backgroundScope, { owner })
        for (saved in listOf(
            listOf("other", list.wire, id),
            listOf(owner, AssignmentList.Active.wire, id),
            listOf(owner, list.wire, "../bad"),
            listOf(owner, list.wire),
        )) {
            controller.show(owner, list, AssignmentRoute(saved))
            runCurrent()
            assertNull(controller.state.value.detail)
            assertTrue(controller.state.value.page.loaded)
            controller.hide(owner, list)
        }
        assertEquals(0, reads)
    }

    @Test
    fun pairChangeClearsAssigneeDetailsThenRefreshesTheGrantAndAssignmentList() = runTest {
        var granted = true
        var details = 0
        val api = object : StubAssignmentApi() {
            override suspend fun assignments(ownerId: String, list: AssignmentList, cursor: String?): AssignmentsPage =
                AssignmentsPage(listOf(privateView().entry).filter { granted }, null)

            override suspend fun assignment(ownerId: String, caseId: String): AssignmentView {
                details++
                return if (granted) privateView() else safeView()
            }
        }
        val controller = CaseAssignmentController(api, backgroundScope, { owner })
        val list = AssignmentList.Active
        controller.show(owner, list)
        runCurrent()
        assertNull(controller.blockCounterpart(owner, caseId))
        controller.open(owner, list, caseId)
        runCurrent()
        assertEquals("reporter", controller.blockCounterpart(owner, caseId))
        assertNull(controller.blockCounterpart("another-user", caseId))
        assertNotNull(controller.state.value.detail?.view?.participant?.detail?.exactPoint)

        controller.onBlockChanging(owner, true)
        assertNull(controller.state.value.detail?.view)
        assertTrue(controller.timeline.value.items.isEmpty())
        controller.onForeground()
        runCurrent()
        assertEquals(1, details)

        granted = false
        controller.onBlockChanging(owner, false)
        runCurrent()
        assertEquals(CaseStatus.Open, controller.state.value.detail?.view?.entry?.status)
        assertNull(controller.state.value.detail?.view?.participant)
        assertNull(controller.blockCounterpart(owner, caseId))
        controller.close(owner, list)
        runCurrent()
        assertTrue(controller.state.value.page.loaded)
        assertTrue(controller.state.value.page.items.isEmpty())
    }

    @Test
    fun ambiguousClaimRequiresFreshGrantThenReplaysTheOriginalVersionAndKey() = runTest {
        val calls = mutableListOf<String>()
        var grantAvailable = false
        val api = object : StubAssignmentApi() {
            override suspend fun claim(ownerId: String, caseId: String, version: Long, key: String): AssignmentView {
                calls += "claim:$caseId:$version:$key"
                if (calls.size == 1) error("Lost receipt")
                return safeView()
            }

            override suspend fun assignment(ownerId: String, caseId: String): AssignmentView {
                calls += "grant:$caseId"
                if (!grantAvailable) error("Offline")
                return privateView()
            }
        }
        var keys = 0
        val controller = CaseAssignmentController(api, backgroundScope, { owner }) { "key-${++keys}" }
        controller.show(owner, AssignmentList.Active)
        runCurrent()
        controller.claim(owner, eligible())
        runCurrent()
        assertFalse(assertNotNull(controller.state.value.detail).canRetry)
        controller.retry(owner, AssignmentList.Active)
        runCurrent()

        grantAvailable = true
        controller.refreshDetail(owner, AssignmentList.Active)
        runCurrent()
        assertTrue(assertNotNull(controller.state.value.detail).canRetry)
        assertNotNull(controller.state.value.detail?.view?.participant)

        controller.retry(owner, AssignmentList.Active)
        assertNull(controller.state.value.detail?.view)
        runCurrent()
        assertEquals(listOf("claim:case:3:key-1", "grant:case", "grant:case", "claim:case:3:key-1"), calls)
        assertFalse(assertNotNull(controller.state.value.detail).recovering)
        assertEquals(CaseStatus.Open, controller.state.value.detail?.view?.entry?.status)
        assertNull(controller.state.value.detail?.view?.participant)
    }

    @Test
    fun releaseDiscardsPrivateDetailAndRetriesSameReasonAfterA404GrantCheck() = runTest {
        val calls = mutableListOf<String>()
        var currentGrantExists = true
        val api = object : StubAssignmentApi() {
            override suspend fun assignment(ownerId: String, caseId: String): AssignmentView {
                if (!currentGrantExists) throw AuthApiError(404, "NOT_FOUND", null)
                return privateView()
            }

            override suspend fun release(
                ownerId: String, caseId: String, version: Long, key: String, reason: String,
            ): AssignmentView? {
                calls += "$caseId:$version:$key:$reason"
                if (calls.size == 1) error("Lost receipt")
                return null
            }
        }
        var keys = 0
        val controller = CaseAssignmentController(api, backgroundScope, { owner }) { "key-${++keys}" }
        controller.show(owner, AssignmentList.Accepted)
        runCurrent()
        controller.open(owner, AssignmentList.Accepted, caseId)
        runCurrent()

        val privateDetail = controller.state.value.detail?.view?.participant?.detail
        assertNotNull(privateDetail?.exactPoint)
        controller.release(owner, AssignmentList.Accepted, " ")
        controller.release(owner, AssignmentList.Accepted, "x".repeat(1001))
        assertEquals(privateDetail, controller.state.value.detail?.view?.participant?.detail)
        controller.release(owner, AssignmentList.Accepted, " DEMO handoff ")
        assertNull(controller.state.value.detail?.view)
        runCurrent()
        assertNull(controller.state.value.detail?.view)
        assertTrue(assertNotNull(controller.state.value.detail).canRetry)

        currentGrantExists = false
        controller.refreshDetail(owner, AssignmentList.Accepted)
        runCurrent()
        assertNull(controller.state.value.detail?.view)
        assertTrue(assertNotNull(controller.state.value.detail).canRetry)

        controller.retry(owner, AssignmentList.Accepted)
        runCurrent()
        assertEquals(List(2) { "case:4:key-1:DEMO handoff" }, calls)
        assertTrue(assertNotNull(controller.state.value.detail).released)
        assertNull(controller.state.value.detail?.view)
    }

    @Test
    fun foregroundAndSessionChangeClearGrantBeforeLateReadsCanReturn() = runTest {
        val completed = CompletableDeferred<Unit>()
        var currentOwner: String? = owner
        var reads = 0
        val api = object : StubAssignmentApi() {
            override suspend fun assignment(ownerId: String, caseId: String): AssignmentView = when (++reads) {
                1 -> privateView()
                2 -> safeView()
                else -> withContext(NonCancellable) {
                    completed.await()
                    privateView()
                }
            }
        }
        val controller = CaseAssignmentController(api, backgroundScope, { currentOwner })
        controller.show(owner, AssignmentList.Active)
        runCurrent()
        controller.open(owner, AssignmentList.Active, caseId)
        runCurrent()
        assertNotNull(controller.state.value.detail?.view?.participant)

        controller.onForeground()
        assertNull(controller.state.value.detail?.view)
        runCurrent()
        assertEquals(CaseStatus.Open, controller.state.value.detail?.view?.entry?.status)
        assertNull(controller.state.value.detail?.view?.participant)
        controller.onForeground()
        runCurrent()
        currentOwner = null
        controller.onSessionChanged(null)
        currentOwner = owner
        controller.show(owner, AssignmentList.Accepted)
        completed.complete(Unit)
        runCurrent()
        assertNull(controller.state.value.detail)
        assertEquals(AssignmentList.Accepted, controller.state.value.list)
    }

    @Test
    fun competingClaimRefreshesToSafeCurrentStatusWithoutOfferingRetry() = runTest {
        val api = object : StubAssignmentApi() {
            override suspend fun claim(ownerId: String, caseId: String, version: Long, key: String): AssignmentView {
                throw AuthApiError(409, "CASE_ALREADY_ASSIGNED", null)
            }

            override suspend fun assignment(ownerId: String, caseId: String) = safeView(CaseStatus.Accepted)
        }
        val controller = CaseAssignmentController(api, backgroundScope, { owner })
        controller.show(owner, AssignmentList.Active)
        runCurrent()
        controller.claim(owner, eligible())
        runCurrent()
        val detail = assertNotNull(controller.state.value.detail)
        assertEquals(ResponderIssue.Conflict, detail.issue)
        assertEquals(CaseStatus.Accepted, detail.view?.entry?.status)
        assertFalse(detail.canRetry)
        assertNull(detail.view?.participant)
    }

    @Test
    fun lostCompletionRefreshesBeforeReplayAndDropsPrivateDetailAndTimeline() = runTest {
        val closed = ClosedCaseSummary(caseId, CaseStatus.Completed, timestamp, CaseOutcome.HandedOver, null)
        val closedView = AssignmentView(AssignmentEntry(caseId, closed.status, closure = closed))
        var completed = false
        val writes = mutableListOf<Triple<Long, String, CaseAction>>()
        val api = object : StubAssignmentApi() {
            override suspend fun assignment(ownerId: String, caseId: String): AssignmentView =
                if (completed) closedView else privateView()

            override suspend fun events(caseId: String, ownerId: String?, cursor: String?): CaseEventsPage {
                val event = if (completed) {
                    CaseTimelineEvent("closed", CaseEventType.Completed, timestamp)
                } else {
                    CaseTimelineEvent("assigned", CaseEventType.Assigned, timestamp, "DEMO participant")
                }
                return CaseEventsPage(listOf(event), null, privateView = !completed)
            }

            override suspend fun mutate(
                ownerId: String, caseId: String, version: Long, key: String, action: CaseAction, reporter: Boolean,
            ): CaseActionResult {
                assertFalse(reporter)
                writes += Triple(version, key, action)
                if (!completed) {
                    completed = true
                    error("Lost receipt")
                }
                return CaseActionResult.Assigned(closedView)
            }
        }
        val controller = CaseAssignmentController(api, backgroundScope, { owner }) { "completion-key" }
        val list = AssignmentList.Accepted
        controller.show(owner, list)
        runCurrent()
        controller.open(owner, list, caseId)
        runCurrent()
        assertNotNull(controller.state.value.detail?.view?.participant?.detail?.exactPoint)
        assertEquals("DEMO participant", controller.timeline.value.items.single().actorLabel)

        val action: CaseAction = CaseAction.Complete(CaseOutcome.HandedOver, assertNotNull(CaseActionNote.create(" DEMO note ")))
        controller.act(owner, list, action)
        assertNull(controller.state.value.detail?.view)
        assertTrue(controller.timeline.value.items.isEmpty())
        runCurrent()
        assertTrue(assertNotNull(controller.state.value.detail).canRetry)
        assertEquals(closed, controller.state.value.detail?.view?.entry?.closure)
        assertNull(controller.timeline.value.items.single().actorLabel)
        controller.retry(owner, list)
        runCurrent()
        assertEquals(List(2) { Triple(4L, "completion-key", action) }, writes)
        assertFalse(assertNotNull(controller.state.value.detail).recovering)
        assertNull(controller.state.value.detail?.view?.participant)
    }

    @Test
    fun inboxClaimUsesTheDisplayedGrantAndReplaysTheOriginalCommandAfterReopening() = runTest {
        val calls = mutableListOf<Triple<String, Long, String>>()
        val displayed = eligible()
        var grant = displayed
        val api = object : StubAssignmentApi() {
            override suspend fun assignment(ownerId: String, caseId: String): AssignmentView =
                safeView().copy(eligible = grant)

            override suspend fun claim(ownerId: String, caseId: String, version: Long, key: String): AssignmentView {
                calls += Triple(caseId, version, key)
                if (calls.size == 1) error("Lost receipt")
                return privateView()
            }
        }
        var keys = 0
        val controller = CaseAssignmentController(api, backgroundScope, { owner }) { "key-${++keys}" }
        val list = AssignmentList.Accepted
        controller.openFromInbox(owner, caseId, allowEligible = true)
        runCurrent()
        assertEquals(displayed, controller.state.value.detail?.view?.eligible)

        controller.claimFromInbox(owner, displayed.copy(version = 2))
        controller.claimFromInbox("another-owner", displayed)
        assertEquals(0, keys)
        controller.claimFromInbox(owner, displayed)
        controller.claimFromInbox(owner, displayed)
        grant = displayed.copy(version = 4)
        runCurrent()
        assertEquals(listOf(Triple(caseId, 3L, "key-1")), calls)
        assertTrue(assertNotNull(controller.state.value.detail).canRetry)
        assertEquals(grant, controller.state.value.detail?.view?.eligible)
        controller.claimFromInbox(owner, grant)
        assertEquals(1, keys)

        controller.hide(owner, list)
        controller.openFromInbox(owner, caseId, allowEligible = true)
        runCurrent()
        assertTrue(assertNotNull(controller.state.value.detail).canRetry)
        controller.retry(owner, list)
        controller.retry(owner, list)
        runCurrent()
        assertEquals(List(2) { Triple(caseId, 3L, "key-1") }, calls)
        assertEquals(1, keys)
        assertNotNull(controller.state.value.detail?.view?.participant)
        assertNull(controller.state.value.detail?.view?.eligible)
    }

    @Test
    fun inboxClaimRequiresAnEligibleNoticeAndCurrentEligibility() = runTest {
        val candidate = eligible()
        var granted = true
        val api = object : StubAssignmentApi() {
            override suspend fun assignment(ownerId: String, caseId: String): AssignmentView =
                safeView().copy(eligible = candidate.takeIf { granted })
        }
        var keys = 0
        val controller = CaseAssignmentController(api, backgroundScope, { owner }) { "key-${++keys}" }
        val list = AssignmentList.Accepted
        controller.openFromInbox(owner, caseId, allowEligible = false)
        runCurrent()
        assertEquals(ResponderIssue.Forbidden, controller.state.value.detail?.issue)
        controller.claimFromInbox(owner, candidate)

        controller.openFromInbox(owner, caseId, allowEligible = true)
        runCurrent()
        assertEquals(candidate, controller.state.value.detail?.view?.eligible)
        granted = false
        controller.refreshDetail(owner, list)
        controller.claimFromInbox(owner, candidate)
        runCurrent()
        assertEquals(ResponderIssue.Forbidden, controller.state.value.detail?.issue)
        assertNull(controller.state.value.detail?.view)
        controller.claimFromInbox(owner, candidate)
        assertEquals(0, keys)
    }

    @Test
    fun directionsRecheckTheSameAssignmentAndRefuseRevokedAccess() = runTest {
        var grant = privateView()
        var reads = 0
        val api = object : StubAssignmentApi() {
            override suspend fun assignment(ownerId: String, caseId: String): AssignmentView {
                reads++
                return grant
            }
        }
        val controller = CaseAssignmentController(api, backgroundScope, { owner })
        val list = AssignmentList.Accepted
        controller.show(owner, list)
        runCurrent()
        controller.open(owner, list, caseId)
        runCurrent()
        assertNotNull(controller.state.value.detail?.directionsPoint)
        assertNull(controller.checkDirections("different-owner", list, caseId))
        assertEquals(1, reads)

        val participant = assertNotNull(grant.participant)
        val updatedPoint = GeoPoint(0.75, 1.75)
        grant = grant.copy(participant = participant.copy(detail = participant.detail.copy(exactPoint = updatedPoint)))
        assertEquals(updatedPoint, controller.checkDirections(owner, list, caseId))
        assertEquals(2, reads)

        grant = safeView().copy(eligible = eligible())
        assertNull(controller.checkDirections(owner, list, caseId))
        assertEquals(3, reads)
        assertNull(controller.state.value.detail?.directionsPoint)
        assertNull(controller.checkDirections(owner, list, caseId))
        assertEquals(3, reads)
    }

    @Test
    fun visibleAssignmentFollowsReporterEditsAndRevocationWithoutReopening() = runTest {
        var current = privateView()
        val api = object : StubAssignmentApi() {
            override suspend fun assignment(ownerId: String, caseId: String) = current
        }
        val controller = CaseAssignmentController(api, backgroundScope, { owner })
        val list = AssignmentList.Accepted
        controller.show(owner, list)
        runCurrent()
        controller.open(owner, list, caseId)
        runCurrent()
        backgroundScope.launch { controller.watchDetail(owner, list, caseId, MutableStateFlow(true)) }
        runCurrent()
        val participant = assertNotNull(current.participant)
        val moved = participant.detail.copy(version = 5, exactPoint = GeoPoint(0.75, 1.75), reporterIsNearby = true)
        current = current.copy(participant = participant.copy(detail = moved, reporterPhone = "+1234"))
        advanceTimeBy(15_000)
        runCurrent()
        val updated = assertNotNull(controller.state.value.detail)
        assertEquals(moved.exactPoint, updated.directionsPoint)
        assertEquals(true, updated.view?.participant?.detail?.reporterIsNearby)
        assertEquals("+1234", updated.view?.participant?.reporterPhone)

        current = current.copy(participant = participant.copy(detail = moved.copy(version = 6)))
        advanceTimeBy(15_000)
        runCurrent()
        val cleared = assertNotNull(controller.state.value.detail?.view?.participant)
        assertEquals(6L, cleared.detail.version)
        assertNull(cleared.reporterPhone)
    }

    @Test
    fun visibleDetailPollsWithoutRepeatingTheInitialReadAndClearsAccessInBackground() = runTest {
        var reads = 0
        var granted = true
        val api = object : StubAssignmentApi() {
            override suspend fun assignment(ownerId: String, caseId: String): AssignmentView {
                reads++
                if (!granted) throw AuthApiError(403, "FORBIDDEN", null)
                return privateView()
            }
        }
        val controller = CaseAssignmentController(api, backgroundScope, { owner })
        val list = AssignmentList.Accepted
        val foreground = MutableStateFlow(true)
        controller.show(owner, list)
        runCurrent()
        controller.open(owner, list, caseId)
        runCurrent()
        backgroundScope.launch { controller.watchDetail(owner, list, caseId, foreground) }
        runCurrent()
        assertEquals(1, reads)

        advanceTimeBy(15_000)
        runCurrent()
        assertEquals(2, reads)
        assertNotNull(controller.state.value.detail?.directionsPoint)
        foreground.value = false
        runCurrent()
        assertNull(controller.state.value.detail?.view)
        assertNull(controller.checkDirections(owner, list, caseId))
        advanceTimeBy(60_000)
        runCurrent()
        assertEquals(2, reads)

        granted = false
        foreground.value = true
        runCurrent()
        assertEquals(3, reads)
        assertEquals(ResponderIssue.Forbidden, controller.state.value.detail?.issue)
        assertNull(controller.state.value.detail?.directionsPoint)
    }

    private open class StubAssignmentApi : CaseAssignmentApi {
        override suspend fun assignments(ownerId: String, list: AssignmentList, cursor: String?): AssignmentsPage =
            AssignmentsPage(listOf(privateView().entry), null)

        override suspend fun assignment(ownerId: String, caseId: String): AssignmentView =
            error("Unexpected detail read")

        override suspend fun claim(ownerId: String, caseId: String, version: Long, key: String): AssignmentView =
            error("Unexpected claim")

        override suspend fun release(
            ownerId: String, caseId: String, version: Long, key: String, reason: String,
        ): AssignmentView? = error("Unexpected release")

        override suspend fun events(caseId: String, ownerId: String?, cursor: String?): CaseEventsPage =
            error("Timeline unavailable")

        override suspend fun mutate(
            ownerId: String, caseId: String, version: Long, key: String, action: CaseAction, reporter: Boolean,
        ): CaseActionResult = error("Unexpected lifecycle action")
    }

    companion object {
        private const val owner = "responder"
        private const val caseId = "case"
        private val timestamp = Instant.parse("2026-11-24T12:00:00Z")

        private fun eligible() = EligibleCase(
            caseId, DraftAnimal.Dog, DraftSituation.Injured, null, null, emptySet(), DraftUrgency.Standard, version = 3,
        )

        private fun safeView(status: CaseStatus = CaseStatus.Open, id: String = caseId): AssignmentView {
            val summary = CaseSummary(id, DraftAnimal.Dog, DraftSituation.Injured, status, timestamp, timestamp, null, null)
            return AssignmentView(AssignmentEntry(id, status, summary))
        }

        private fun privateView(id: String = caseId): AssignmentView {
            val view = safeView(CaseStatus.Accepted, id)
            val detail = CaseDetail(
                requireNotNull(view.entry.summary), "DEMO report", GeoPoint(0.5, 1.5), version = 4,
                assignmentId = "demo-assignment",
            )
            return view.copy(participant = AssignedCase(detail, null, reporterId = "reporter"))
        }
    }
}
