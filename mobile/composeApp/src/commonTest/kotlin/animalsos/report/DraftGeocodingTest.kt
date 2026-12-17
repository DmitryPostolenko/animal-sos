package animalsos.report

import animalsos.cases.CaseConfiguration
import animalsos.cases.ServiceRegion
import animalsos.cases.StubCaseApi
import animalsos.drafts.DraftRepository
import animalsos.drafts.TestDraftStorage
import animalsos.location.GeoPoint
import animalsos.location.LocationResult
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNull
import kotlin.test.assertTrue
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.test.advanceTimeBy
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest

@OptIn(ExperimentalCoroutinesApi::class)
class DraftGeocodingTest {
    private val point = GeoPoint(0.25, 0.5)
    private val region = "11111111-1111-4111-8111-111111111111"
    private val other = "22222222-2222-4222-8222-222222222222"

    @Test
    fun onlyTheLatestEligibleSearchDebouncesAndCandidateIsNotConfirmed() = runTest {
        val api = Fake()
        val session = DraftGeocoding(api, "owner", "bg", GeocodingConfig(listOf(region)), backgroundScope) { true }
        session.editQuery("ab")
        advanceTimeBy(600)
        assertEquals(emptyList(), api.searches)
        session.editQuery(" old ")
        advanceTimeBy(399)
        session.editQuery(" DEMO square ")
        advanceTimeBy(399)
        assertEquals(emptyList(), api.searches)
        advanceTimeBy(1)
        runCurrent()
        assertEquals(listOf(Triple(region, "bg", "DEMO square")), api.searches)
        val offer = session.state.value.results.single()
        val selection = LocationSelection().selectAddress(assertivePoint(session.select(offer)))
        assertFalse(selection.isConfirmed)
        assertEquals(LocationSource.Address, selection.source)
        assertNull(session.select(offer))
        assertEquals(emptyList(), api.reverses)
    }

    @Test
    fun regionIsRequiredAndContextInvalidationSuppressesReverse() = runTest {
        val api = Fake()
        var current = true
        val session = DraftGeocoding(
            api, "owner", "en", GeocodingConfig(listOf(region, other)), backgroundScope,
        ) { current }
        session.editQuery("DEMO")
        advanceTimeBy(500)
        assertEquals(emptyList(), api.searches)
        session.selectRegion(other)
        advanceTimeBy(400)
        runCurrent()
        assertEquals(listOf(Triple(other, "en", "DEMO")), api.searches)

        session.lookupAddress(point)
        current = false
        runCurrent()
        assertEquals(emptyList(), api.reverses)
        assertNull(session.state.value.reverseLabel)
    }

    @Test
    fun reverseIsAdvisoryAndPointChangeClearsTheLabel() = runTest {
        val api = Fake()
        val session = DraftGeocoding(api, "owner", "en", GeocodingConfig(listOf(region)), backgroundScope) { true }
        session.lookupAddress(point)
        runCurrent()
        assertEquals(listOf(point), api.reverses)
        assertEquals("Private DEMO label", session.state.value.reverseLabel)
        assertNull(session.takeReverseLabel(GeoPoint(0.5, 0.25)))
        assertEquals("Private DEMO label", session.takeReverseLabel(point))
        assertNull(session.takeReverseLabel(point))
        session.lookupAddress(point)
        runCurrent()
        session.pointChanged()
        assertNull(session.state.value.reverseLabel)
        assertTrue(session.state.value.results.isEmpty())
    }

    @Test
    fun draftPersistsOnlyExplicitPinAndLandmarkAndIgnoresAnOldOwnerResponse() = runTest {
        val config = GeocodingConfig(listOf(region))
        val api = object : StubCaseApi() {
            override suspend fun configuration() = CaseConfiguration(true, "DEMO", geocoding = config)
        }
        val geo = Fake()
        val storage = TestDraftStorage()
        var requestId = 0
        val draft = DraftController(
            DraftRepository(storage, { 1_234_567L }, { "DEMO-${++requestId}" }),
            backgroundScope, api, openOnStart = false, geocodingApi = geo,
        )
        draft.changeOwner("owner")
        runCurrent()
        val opened = draft.state.value
        val session = requireNotNull(draft.createGeocoding(requireNotNull(opened.draft), opened.slot, config, backgroundScope))
        session.editQuery("DEMO square")
        advanceTimeBy(400)
        runCurrent()
        draft.selectAddress(requireNotNull(session.select(session.state.value.results.single())))
        runCurrent()
        assertFalse(requireNotNull(storage.draft).location.isConfirmed)
        assertTrue(geo.reverses.isEmpty())

        draft.editPrivateLandmark("Keep my manual landmark")
        draft.confirmPoint()
        runCurrent()
        assertTrue(geo.reverses.isEmpty(), "Confirmation alone never looks up the address")
        draft.lookupConfirmedAddress(session)
        runCurrent()
        assertEquals(listOf(point), geo.reverses)
        assertEquals(point, storage.draft?.location?.confirmedPoint)
        assertEquals(LocationSource.Address, storage.draft?.location?.source)
        assertEquals("Keep my manual landmark", storage.draft?.privateLandmark)
        draft.acceptPrivateAddress(session)
        runCurrent()
        assertEquals("Keep my manual landmark", storage.draft?.privateLandmark)
        draft.editPrivateLandmark("")
        draft.acceptPrivateAddress(session)
        runCurrent()
        assertEquals("Private DEMO label", storage.draft?.privateLandmark)

        val pending = CompletableDeferred<String?>()
        geo.pendingReverse = pending
        draft.selectPoint(point)
        draft.lookupConfirmedAddress(session)
        runCurrent()
        assertEquals(1, geo.reverses.size, "No lookup for an unconfirmed pin")
        draft.confirmPoint()
        runCurrent()
        assertEquals(1, geo.reverses.size, "Manual confirmation is offline")
        draft.selectDeviceLocation(LocationResult.Found(point, 12.0))
        draft.confirmPoint()
        runCurrent()
        assertEquals(1, geo.reverses.size, "GPS confirmation is offline")
        draft.lookupConfirmedAddress(session)
        runCurrent()
        assertEquals(2, geo.reverses.size)
        draft.changeOwner("different owner")
        runCurrent()
        pending.complete("STALE DEMO label")
        runCurrent()
        assertNull(session.state.value.reverseLabel)
        assertNull(session.takeReverseLabel(point))
        assertEquals("", draft.state.value.draft?.privateLandmark)
    }

    private fun assertivePoint(value: GeoPoint?) = requireNotNull(value)

    private inner class Fake : DraftGeocodingApi {
        val searches = mutableListOf<Triple<String, String, String>>()
        val reverses = mutableListOf<GeoPoint>()
        var pendingReverse: CompletableDeferred<String?>? = null
        override suspend fun regions() = listOf(
            ServiceRegion(region, "DEMO North", true, "UTC"),
            ServiceRegion(other, "DEMO South", true, "UTC"),
        )
        override suspend fun search(owner: String, region: String, locale: String, query: String): List<AddressCandidate> {
            assertEquals("owner", owner)
            searches += Triple(region, locale, query)
            return listOf(AddressCandidate("DEMO square", point))
        }
        override suspend fun reverse(owner: String, region: String, locale: String, point: GeoPoint): String? {
            reverses += point
            return pendingReverse?.await() ?: "Private DEMO label"
        }
    }
}
