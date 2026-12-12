package animalsos.cases

import animalsos.cache.CachedNearby
import animalsos.cache.PublicCaseCache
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
import kotlin.test.assertFailsWith
import kotlin.test.assertFalse
import kotlin.test.assertNull
import kotlin.test.assertTrue
import kotlin.time.Instant

@OptIn(ExperimentalCoroutinesApi::class)
class NearbyFiltersTest {
    private val time = Instant.parse("2026-12-11T12:00:00Z")
    private val dog = CaseSummary(
        "dog", DraftAnimal.Dog, DraftSituation.Injured, CaseStatus.Open, time, time, GeoPoint(1.0, 1.0), null,
    )
    private val cat = dog.copy(id = "cat", animalType = DraftAnimal.Cat)
    private val outside = dog.copy(id = "outside", approximatePoint = GeoPoint(2.0, 2.0))
    private val area = CaseViewport(0.9, 0.9, 1.1, 1.1)

    @Test
    fun filtersAndAreaResetCursorsIndependentlyAndCancelOldResults() = runTest {
        val filters = NearbyFilters(DraftAnimal.Dog, CaseStatus.Open, DraftSituation.Injured)
        val oldPage = CompletableDeferred<CasesPage>()
        val requests = mutableListOf<Triple<CaseViewport?, String?, NearbyFilters>>()
        val api = object : StubCaseApi() {
            override suspend fun nearby(viewport: CaseViewport?, cursor: String?, filters: NearbyFilters): CasesPage {
                requests += Triple(viewport, cursor, filters)
                return when {
                    filters.empty -> CasesPage(listOf(dog, cat), "old")
                    filters.animal == DraftAnimal.Cat -> withContext(NonCancellable) { oldPage.await() }
                    viewport != null -> CasesPage(listOf(dog), null)
                    cursor == null -> CasesPage(listOf(dog), "filtered")
                    else -> CasesPage(listOf(dog, outside), null)
                }
            }
        }
        val controller = CaseBrowserController(api, backgroundScope)
        controller.searchNearby(area)
        runCurrent()
        controller.selectPublicCase(cat.id)
        controller.searchNearby(area, filters)
        assertNull(controller.publicCase.value)
        assertTrue(controller.nearby.value.items.isEmpty())
        runCurrent()
        assertEquals(listOf(dog), controller.nearby.value.items)
        controller.searchNearby(null)
        runCurrent()
        assertEquals(filters, controller.nearbyFilters.value)
        controller.loadNearby(append = true)
        runCurrent()
        assertEquals(listOf(dog, outside), controller.nearby.value.items)
        controller.loadNearby()
        runCurrent()
        assertEquals(listOf(null, "filtered", null, "filtered"), requests.takeLast(4).map { it.second })
        assertTrue(requests.drop(1).all { it.third == filters })
        assertEquals(Triple(area, null, filters), requests[1])
        controller.searchNearby(null, NearbyFilters(animal = DraftAnimal.Cat))
        runCurrent()
        controller.searchNearby(area, NearbyFilters())
        runCurrent()
        oldPage.complete(CasesPage(listOf(cat), "late"))
        runCurrent()
        assertEquals(area, controller.nearbyViewport.value)
        assertTrue(controller.nearbyFilters.value.empty)
        assertEquals(listOf(dog, cat), controller.nearby.value.items)
        assertEquals("old", controller.nearby.value.nextCursor)
        assertEquals(Triple(area, null, NearbyFilters()), requests.last())
    }

    @Test
    fun filtersWithoutAnAreaNeverReadOrOverwriteTheBroadDiskPreview() = runTest {
        var disk = CachedNearby(listOf(dog), time)
        var reads = 0
        var writes = 0
        val cache = object : PublicCaseCache {
            override suspend fun readNearby(): CachedNearby { reads++; return disk }
            override suspend fun writeNearby(items: List<CaseSummary>, storedAt: Instant) {
                writes++
                disk = CachedNearby(items, storedAt)
            }
            override suspend fun clearNearby() { writes++ }
        }
        var online = false
        val api = object : StubCaseApi() {
            override suspend fun nearby(viewport: CaseViewport?, cursor: String?, filters: NearbyFilters): CasesPage {
                if (!online) error("Offline")
                return CasesPage(listOf(cat), null)
            }
        }
        val controller = CaseBrowserController(api, backgroundScope, cache, now = { time })
        controller.searchNearby(null, NearbyFilters(animal = DraftAnimal.Cat))
        runCurrent()
        assertFalse(controller.nearby.value.cached)
        assertTrue(controller.nearby.value.items.isEmpty())
        online = true
        controller.loadNearby()
        runCurrent()
        assertEquals(listOf(cat), controller.nearby.value.items)
        online = false
        controller.loadNearby()
        runCurrent()
        assertTrue(controller.nearby.value.cached)
        assertEquals(listOf(cat), controller.nearby.value.items)
        assertEquals(0, reads)
        assertEquals(0, writes)
        controller.searchNearby(null, NearbyFilters())
        runCurrent()
        assertEquals(listOf(dog), controller.nearby.value.items)
        assertEquals(1, reads)
    }

    @Test
    fun terminalAndUnknownStatusesAreNotPublicSearchCriteria() {
        for (status in listOf(CaseStatus.Completed, CaseStatus.Cancelled, CaseStatus.Unknown)) {
            assertFailsWith<IllegalArgumentException> { NearbyFilters(status = status) }
        }
    }
}
