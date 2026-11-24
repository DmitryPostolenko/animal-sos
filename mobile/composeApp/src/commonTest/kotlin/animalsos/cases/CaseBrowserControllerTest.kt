package animalsos.cases

import animalsos.drafts.Draft
import animalsos.drafts.DraftAnimal
import animalsos.drafts.DraftSituation
import animalsos.location.GeoPoint
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import kotlinx.coroutines.withContext
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNull
import kotlin.test.assertTrue
import kotlin.time.Instant

@OptIn(ExperimentalCoroutinesApi::class)
class CaseBrowserControllerTest {
    @Test
    fun ownerChangeClearsPublishedDetailAndDiscardsOutstandingPrivateReads() = runTest {
        val oldCase = syntheticCase("first-case")
        val newCase = syntheticCase("second-case")
        val oldListResult = CompletableDeferred<CasesPage>()
        val oldDetailResult = CompletableDeferred<CaseDetail>()
        val api = object : TestCaseApi() {
            override suspend fun reported(ownerId: String, cursor: String?): CasesPage =
                if (ownerId == "first") withContext(NonCancellable) { oldListResult.await() }
                else CasesPage(listOf(newCase.summary), null)

            override suspend fun detail(caseId: String, ownerId: String?): CaseDetail =
                if (ownerId == "first") withContext(NonCancellable) { oldDetailResult.await() }
                else newCase
        }
        val controller = CaseBrowserController(api, backgroundScope)
        controller.onSessionChanged("first")
        controller.rememberPublishedCase("first", oldCase)
        assertEquals(oldCase, controller.ownerCase.value?.value)
        controller.loadReported("first")
        controller.loadOwnerCase("first", oldCase.summary.id, refresh = true)
        runCurrent()
        assertTrue(controller.reported.value.loading)

        controller.onSessionChanged("second")
        assertNull(controller.ownerCase.value)
        assertTrue(controller.reported.value.items.isEmpty())
        controller.rememberPublishedCase("first", oldCase)
        assertNull(controller.ownerCase.value)

        controller.loadReported("second")
        controller.loadOwnerCase("second", newCase.summary.id)
        runCurrent()
        oldListResult.complete(CasesPage(listOf(oldCase.summary), null))
        oldDetailResult.complete(oldCase)
        runCurrent()

        assertEquals("second", controller.reported.value.contextId)
        assertEquals(listOf(newCase.summary), controller.reported.value.items)
        assertEquals("second", controller.ownerCase.value?.ownerId)
        assertEquals(newCase, controller.ownerCase.value?.value)
    }

    @Test
    fun publicSelectionUsesGuestDetailEvenForSignedInOwner() = runTest {
        val selected = syntheticCase("public-case")
        val api = object : TestCaseApi() {
            override suspend fun nearby(viewport: CaseViewport?, cursor: String?) =
                CasesPage(listOf(selected.summary), null)

            override suspend fun detail(caseId: String, ownerId: String?): CaseDetail {
                assertEquals(selected.summary.id, caseId)
                assertNull(ownerId)
                return selected
            }
        }
        val controller = CaseBrowserController(api, backgroundScope)
        controller.onSessionChanged("owner")
        controller.loadNearby()
        runCurrent()
        controller.loadPublicCase(selected.summary.id)
        runCurrent()

        assertEquals(selected.summary, controller.publicCase.value?.value)
        assertNull(controller.ownerCase.value)
    }

    private fun syntheticCase(id: String): CaseDetail {
        val observedAt = Instant.parse("2026-01-01T12:00:00Z")
        return CaseDetail(
            summary = CaseSummary(
                id, DraftAnimal.Dog, DraftSituation.Injured, CaseStatus.Open, observedAt, observedAt,
                approximatePoint = GeoPoint(1.0, 1.0), district = null,
            ),
            description = "DEMO private details",
            exactPoint = GeoPoint(1.1, 1.1),
        )
    }

    private abstract class TestCaseApi : CaseApi {
        override suspend fun configuration(): CaseConfiguration = error("Unexpected config request")
        override suspend fun publish(draft: Draft): CaseDetail = error("Unexpected publication")
        override suspend fun nearby(viewport: CaseViewport?, cursor: String?): CasesPage = error("Unexpected public list")
        override suspend fun reported(ownerId: String, cursor: String?): CasesPage = error("Unexpected private list")
        override suspend fun detail(caseId: String, ownerId: String?): CaseDetail = error("Unexpected detail request")
        override suspend fun regions(cursor: String?): RegionsPage = error("Unexpected regions request")
        override suspend fun contacts(regionId: String, cursor: String?): ContactsPage = error("Unexpected contacts request")
    }
}
