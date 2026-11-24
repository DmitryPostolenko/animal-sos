package animalsos.cases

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

            override suspend fun addObservation(caseId: String, ownerId: String, key: String, observation: CaseObservation) {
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
    fun accountChangeCancelsAnOutstandingOperationAndDropsItsRetry() = runTest {
        val pending = CompletableDeferred<Unit>()
        var requests = 0
        val api = object : StubCaseApi() {
            override suspend fun addObservation(caseId: String, ownerId: String, key: String, observation: CaseObservation) {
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
