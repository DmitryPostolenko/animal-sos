package animalsos.cases

import animalsos.auth.AuthApiError
import animalsos.drafts.Draft
import animalsos.drafts.DraftAnimal
import animalsos.drafts.DraftSituation
import animalsos.location.GeoPoint
import animalsos.report.DraftUiState
import animalsos.report.LocationSelection
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.flow.MutableStateFlow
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
class CaseFollowUpControllerTest {
    @Test
    fun lookupRequiresConfirmedCurrentDraftAndIgnoresItsUnrelatedEdits() = runTest {
        val oldPoint = GeoPoint(11.234, 22.345)
        val newPoint = GeoPoint(12.345, 23.456)
        val initial = report(point = oldPoint)
        val drafts = MutableStateFlow(DraftUiState(draft = initial))
        val stale = CompletableDeferred<CasesPage>()
        val requests = mutableListOf<Triple<DraftAnimal, GeoPoint, String?>>()
        val api = object : StubCaseApi() {
            override suspend fun possibleDuplicates(animal: DraftAnimal, point: GeoPoint, cursor: String?): CasesPage {
                requests += Triple(animal, point, cursor)
                if (point == oldPoint) return withContext(NonCancellable) { stale.await() }
                return if (cursor == null) {
                    CasesPage(listOf(candidate("first", animal)), "next")
                } else {
                    CasesPage(listOf(candidate("second", animal)), null)
                }
            }
        }
        val controller = CaseFollowUpController(api, drafts, backgroundScope)
        runCurrent()
        assertTrue(requests.isEmpty())

        controller.onSessionChanged("owner")
        runCurrent()
        assertEquals(Triple<DraftAnimal, GeoPoint, String?>(DraftAnimal.Dog, oldPoint, null), requests.single())
        drafts.value = DraftUiState(draft = initial.copy(description = "Updated draft"))
        runCurrent()
        assertEquals(1, requests.size)

        val updated = initial.copy(animalType = DraftAnimal.Cat, location = LocationSelection().select(newPoint))
        drafts.value = DraftUiState(draft = updated)
        runCurrent()
        assertNull(controller.suggestions.value)
        drafts.value = DraftUiState(draft = updated.copy(location = updated.location.confirm()))
        runCurrent()
        stale.complete(CasesPage(listOf(candidate("stale")), null))
        runCurrent()

        val suggestions = assertNotNull(controller.suggestions.value)
        assertEquals(listOf("first"), suggestions.page.items.map { it.id })
        assertEquals(Triple<DraftAnimal, GeoPoint, String?>(DraftAnimal.Cat, newPoint, null), requests.last())
        controller.loadDuplicates(suggestions.query, append = true)
        runCurrent()
        assertEquals(Triple(DraftAnimal.Cat, newPoint, "next"), requests.last())
        assertEquals(listOf("first", "second"), controller.suggestions.value?.page?.items?.map { it.id })

        controller.onSessionChanged("other")
        runCurrent()
        assertNull(controller.suggestions.value)
        assertEquals(3, requests.size)
    }

    @Test
    fun uncertainObservationRetriesSameCommandAndKeepsTheDraft() = runTest {
        val draft = report()
        val drafts = MutableStateFlow(DraftUiState(draft = draft))
        val observations = mutableListOf<Pair<String, CaseObservation>>()
        val follows = mutableListOf<Pair<Boolean, String?>>()
        val api = object : StubCaseApi() {
            override suspend fun possibleDuplicates(animal: DraftAnimal, point: GeoPoint, cursor: String?) =
                CasesPage(listOf(candidate("case")), null)

            override suspend fun addObservation(
                caseId: String, ownerId: String, key: String, observation: CaseObservation,
                maySend: () -> Boolean,
            ) {
                assertEquals("owner", ownerId)
                assertEquals("case", caseId)
                observations += key to observation
                if (observations.size == 1) error("Lost receipt")
            }

            override suspend fun setFollow(caseId: String, ownerId: String, following: Boolean, key: String?) {
                assertEquals("owner", ownerId)
                assertEquals("case", caseId)
                follows += following to key
            }
        }
        var keys = 0
        val controller = CaseFollowUpController(api, drafts, backgroundScope) { "key-${++keys}" }
        controller.onSessionChanged("owner")
        runCurrent()
        val query = assertNotNull(controller.suggestions.value).query
        assertNull(controller.session.value.cases["case"])

        controller.addObservation("owner", "case", "  DEMO witness note  ", seenAt, query)
        runCurrent()
        assertTrue(assertNotNull(controller.session.value.cases["case"]).canRetry)
        controller.addObservation("owner", "case", "Different note", seenAt, query)
        controller.retry("owner", "case", query)
        runCurrent()

        assertEquals(List(2) { "key-1" to CaseObservation(seenAt, "DEMO witness note") }, observations)
        val saved = assertNotNull(controller.session.value.cases["case"])
        assertEquals("key-1", saved.observationReceiptKey)
        assertNull(saved.following)
        assertFalse(saved.canRetry)
        assertEquals(draft, drafts.value.draft)

        drafts.value = DraftUiState(draft = draft.copy(animalType = DraftAnimal.Cat))
        controller.setFollow("owner", "case", following = true, query = query)
        runCurrent()
        assertTrue(follows.isEmpty())
        controller.setFollow("owner", "case", following = true)
        runCurrent()
        assertEquals(true, controller.session.value.cases["case"]?.following)
        controller.setFollow("owner", "case", following = false)
        runCurrent()
        assertEquals(false, controller.session.value.cases["case"]?.following)
        assertEquals(listOf(true to "key-2", false to null), follows)
    }

    @Test
    fun lostObservationThenBusyWaitsForManualReplayOfTheOriginalPayload() = runTest {
        val draft = report()
        val drafts = MutableStateFlow(DraftUiState(draft = draft))
        val calls = mutableListOf<Pair<String, CaseObservation>>()
        val api = object : StubCaseApi() {
            override suspend fun possibleDuplicates(animal: DraftAnimal, point: GeoPoint, cursor: String?) =
                CasesPage(listOf(candidate("case", animal)), null)

            override suspend fun addObservation(
                caseId: String, ownerId: String, key: String, observation: CaseObservation,
                maySend: () -> Boolean,
            ) {
                assertEquals("owner", ownerId)
                assertEquals("case", caseId)
                calls += key to observation
                when (calls.size) {
                    1 -> error("Lost reply")
                    2 -> throw AuthApiError(409, "REQUEST_IN_PROGRESS", 5)
                }
            }
        }
        var keys = 0
        val controller = CaseFollowUpController(api, drafts, backgroundScope) { "key-${++keys}" }
        controller.onSessionChanged("owner")
        runCurrent()
        val query = assertNotNull(controller.suggestions.value).query
        fun state() = assertNotNull(controller.session.value.cases["case"])

        controller.addObservation("owner", "case", "  DEMO note  ", seenAt, query)
        runCurrent()
        assertTrue(state().canRetry)
        controller.retry("owner", "case", query)
        runCurrent()
        assertEquals(CaseWriteStatus.Waiting, state().status)
        assertNull(state().observationReceiptKey)
        assertNull(state().following)

        advanceTimeBy(4_999)
        controller.retry("owner", "case", query)
        controller.addObservation("owner", "case", "DEMO note", seenAt, query)
        controller.setFollow("owner", "case", following = true, query = query)
        runCurrent()
        assertEquals(2, calls.size)
        assertFalse(state().canRetry)
        advanceTimeBy(1)
        runCurrent()
        assertTrue(state().canRetry)
        assertEquals(2, calls.size)

        drafts.value = DraftUiState(draft = draft.copy(animalType = DraftAnimal.Cat))
        controller.retry("owner", "case", query)
        controller.retry("other", "case")
        runCurrent()
        assertEquals(2, calls.size)
        val currentQuery = assertNotNull(controller.suggestions.value).query
        controller.addObservation("owner", "case", "DEMO changed", seenAt, currentQuery)
        controller.retry("owner", "case", currentQuery)
        controller.retry("owner", "case", currentQuery)
        runCurrent()
        assertEquals(List(3) { "key-1" to CaseObservation(seenAt, "DEMO note") }, calls)
        assertEquals(1, keys)
        assertEquals("key-1", state().observationReceiptKey)
        assertNull(state().following)
        assertFalse(state().canRetry)
    }

    @Test
    fun expiredObservationCannotBeRetriedOrSilentlyReplaced() = runTest {
        var clock = seenAt
        var keys = 0
        val attempts = mutableListOf<String>()
        val api = object : StubCaseApi() {
            override suspend fun addObservation(
                caseId: String, ownerId: String, key: String, observation: CaseObservation,
                maySend: () -> Boolean,
            ) {
                attempts += key
                if (attempts.size == 1) error("Lost reply")
                if (attempts.size == 2) throw AuthApiError(409, "REQUEST_IN_PROGRESS", 2)
            }
        }
        val controller = CaseFollowUpController(api, MutableStateFlow(DraftUiState()), backgroundScope, { clock }) {
            "key-${++keys}"
        }
        controller.onSessionChanged("owner")
        controller.addObservation("owner", "case", "DEMO one", seenAt)
        runCurrent()
        clock = Instant.fromEpochSeconds(seenAt.epochSeconds + 23 * 3600)
        controller.retry("owner", "case")
        runCurrent()
        advanceTimeBy(2_000)
        runCurrent()
        clock = Instant.fromEpochSeconds(seenAt.epochSeconds + 24 * 3600)
        controller.retry("owner", "case")
        controller.acknowledgeUnknownOutcome("other", "case", null)
        controller.addObservation("owner", "case", "DEMO one", seenAt)
        runCurrent()
        assertEquals(CaseWriteStatus.Unconfirmed, controller.session.value.cases["case"]?.status)
        assertEquals(listOf("key-1", "key-1"), attempts)
        controller.acknowledgeUnknownOutcome("owner", "case", null)
        runCurrent()
        assertEquals(2, attempts.size)
        controller.addObservation("owner", "case", "DEMO two", clock)
        runCurrent()
        assertEquals("key-2", controller.session.value.cases["case"]?.observationReceiptKey)
    }

    @Test
    fun terminalConflictClearsTheOldSuccessAndAllowsANewEdit() = runTest {
        val calls = mutableListOf<Pair<String, String>>()
        val api = object : StubCaseApi() {
            override suspend fun addObservation(
                caseId: String, ownerId: String, key: String, observation: CaseObservation,
                maySend: () -> Boolean,
            ) {
                calls += key to observation.privateNote
                if (calls.size == 2) throw AuthApiError(409, "IDEMPOTENCY_KEY_REUSED", null)
            }
        }
        var keys = 0
        val controller = CaseFollowUpController(api, MutableStateFlow(DraftUiState()), backgroundScope) { "key-${++keys}" }
        controller.onSessionChanged("owner")
        fun state() = assertNotNull(controller.session.value.cases["case"])
        controller.addObservation("owner", "case", "DEMO one", seenAt)
        runCurrent()
        assertEquals("key-1", state().observationReceiptKey)
        controller.addObservation("owner", "case", "DEMO two", seenAt)
        assertNull(state().observationReceiptKey)
        runCurrent()
        assertNull(state().observationReceiptKey)
        assertEquals(CaseWriteStatus.Rejected, state().status)
        assertFalse(state().canRetry)
        controller.retry("owner", "case")
        controller.addObservation("owner", "case", "DEMO edit", seenAt)
        runCurrent()
        assertEquals(listOf("key-1" to "DEMO one", "key-2" to "DEMO two", "key-3" to "DEMO edit"), calls)
        assertEquals("key-3", state().observationReceiptKey)
    }

    @Test
    fun busyFollowAndUnfollowKeepTheirRespectiveKeyAndMethod() = runTest {
        val calls = mutableListOf<Pair<Boolean, String?>>()
        val api = object : StubCaseApi() {
            override suspend fun setFollow(caseId: String, ownerId: String, following: Boolean, key: String?) {
                calls += following to key
                if (calls.size % 2 == 1) throw AuthApiError(409, "REQUEST_IN_PROGRESS", 2)
            }
        }
        var keys = 0
        val controller = CaseFollowUpController(api, MutableStateFlow(DraftUiState()), backgroundScope) { "key-${++keys}" }
        controller.onSessionChanged("owner")
        for (follow in listOf(true, false)) {
            controller.setFollow("owner", "case", follow)
            runCurrent()
            assertEquals(CaseWriteStatus.Waiting, controller.session.value.cases["case"]?.status)
            controller.setFollow("owner", "case", !follow)
            advanceTimeBy(2_000)
            runCurrent()
            controller.retry("owner", "case")
            runCurrent()
            val result = assertNotNull(controller.session.value.cases["case"])
            assertEquals(if (follow) null else false, result.following)
            assertFalse(result.canRetry)
        }
        assertEquals(listOf(true to "key-1", true to "key-1", false to null, false to null), calls)
        assertEquals(1, keys)
    }

    @Test
    fun endingTheSessionDuringBackoffCannotReviveAnOldRetry() = runTest {
        val calls = mutableListOf<String>()
        val api = object : StubCaseApi() {
            override suspend fun addObservation(
                caseId: String, ownerId: String, key: String, observation: CaseObservation,
                maySend: () -> Boolean,
            ) {
                calls += key
                if (calls.size == 1) throw AuthApiError(429, "RATE_LIMITED", 3)
            }
        }
        var keys = 0
        val controller = CaseFollowUpController(api, MutableStateFlow(DraftUiState()), backgroundScope) { "key-${++keys}" }
        controller.onSessionChanged("owner")
        controller.addObservation("owner", "case", "DEMO old", seenAt)
        runCurrent()
        assertEquals(CaseWriteStatus.Waiting, controller.session.value.cases["case"]?.status)
        controller.onSessionChanged(null)
        controller.onSessionChanged("owner")
        controller.addObservation("owner", "case", "DEMO new", seenAt)
        advanceTimeBy(3_001)
        controller.retry("owner", "case")
        runCurrent()
        assertEquals(listOf("key-1", "key-2"), calls)
        assertEquals("key-2", controller.session.value.cases["case"]?.observationReceiptKey)
    }

    @Test
    fun accountChangeCancelsAnOutstandingOperationAndDropsItsRetry() = runTest {
        val pending = CompletableDeferred<Unit>()
        var requests = 0
        val api = object : StubCaseApi() {
            override suspend fun addObservation(
                caseId: String, ownerId: String, key: String, observation: CaseObservation,
                maySend: () -> Boolean,
            ) {
                requests++
                withContext(NonCancellable) { pending.await() }
            }
        }
        val controller = CaseFollowUpController(api, MutableStateFlow(DraftUiState()), backgroundScope)
        controller.onSessionChanged("owner")
        controller.addObservation("owner", "case", "DEMO note", seenAt)
        runCurrent()
        assertTrue(assertNotNull(controller.session.value.cases["case"]).working)
        controller.onSessionChanged(null)
        controller.onSessionChanged("owner")
        pending.complete(Unit)
        runCurrent()

        controller.retry("owner", "case")
        runCurrent()
        assertEquals(1, requests)
        assertTrue(controller.session.value.cases.isEmpty())
    }

    private fun report(point: GeoPoint = GeoPoint(11.2, 22.3)) = Draft(
        clientRequestId = "draft",
        ownerId = "owner",
        location = LocationSelection().select(point).confirm(),
        description = "DEMO draft",
        observedAtEpochMillis = seenAt.toEpochMilliseconds(),
        lastActivityEpochMillis = seenAt.toEpochMilliseconds(),
        animalType = DraftAnimal.Dog,
    )

    private fun candidate(id: String, animal: DraftAnimal = DraftAnimal.Dog) = CaseSummary(
        id, animal, DraftSituation.Injured, CaseStatus.Open, seenAt, seenAt, GeoPoint(11.2, 22.3), null,
    )

    private companion object {
        val seenAt = Instant.parse("2026-11-24T10:00:00Z")
    }
}
