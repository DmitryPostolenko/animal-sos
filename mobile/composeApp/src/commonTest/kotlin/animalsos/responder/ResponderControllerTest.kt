package animalsos.responder

import animalsos.auth.AuthApiError
import animalsos.drafts.DraftAnimal
import animalsos.drafts.DraftSituation
import animalsos.drafts.DraftUrgency
import animalsos.location.GeoPoint
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import kotlinx.coroutines.withContext
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNotNull
import kotlin.test.assertNull
import kotlin.test.assertTrue

@OptIn(ExperimentalCoroutinesApi::class)
class ResponderControllerTest {
    @Test
    fun applicationRetainsSameRequestAfterLostReceiptAndBlocksNewCommands() = runTest {
        val submissions = mutableListOf<Pair<String, ResponderApplication>>()
        val api = object : StubResponderApi() {
            override suspend fun apply(ownerId: String, key: String, application: ResponderApplication): ResponderProfile {
                submissions += key to application
                if (submissions.size == 1) error("Lost receipt")
                return ResponderProfile(ownerId, VerificationStatus.Pending)
            }
        }
        var keys = 0
        val controller = ResponderController(api, backgroundScope, { owner }) { "key-${++keys}" }
        val application = application()
        controller.show(owner)
        runCurrent()

        controller.apply(owner, application)
        runCurrent()
        assertTrue(controller.state.value.retryWrite)

        controller.apply(owner, application.copy(displayName = "DEMO Changed"))
        controller.hide(owner)
        controller.show(owner)
        runCurrent()
        assertEquals(1, submissions.size)

        controller.retry(owner)
        runCurrent()
        assertFalse(controller.state.value.retryWrite)
        assertEquals(listOf("key-1" to application, "key-1" to application), submissions)
        assertEquals(VerificationStatus.Pending, controller.state.value.profile?.status)
    }

    @Test
    fun sessionEndDiscardsLatePrivateResultAndRetryForTheSameOwner() = runTest {
        val release = CompletableDeferred<Unit>()
        var currentOwner: String? = owner
        val writes = mutableListOf<String>()
        val api = object : StubResponderApi() {
            override suspend fun apply(ownerId: String, key: String, application: ResponderApplication): ResponderProfile {
                writes += key
                return withContext(NonCancellable) {
                    release.await()
                    ResponderProfile(ownerId, VerificationStatus.Pending)
                }
            }
        }
        var keys = 0
        val controller = ResponderController(api, backgroundScope, { currentOwner }) { "key-${++keys}" }
        controller.show(owner)
        runCurrent()
        controller.apply(owner, application())
        runCurrent()

        currentOwner = null
        controller.onSessionChanged(null)
        assertNull(controller.state.value.profile)
        currentOwner = owner
        controller.show(owner)
        release.complete(Unit)
        runCurrent()

        assertEquals(VerificationStatus.NotApplied, controller.state.value.profile?.status)
        controller.retry(owner)
        controller.update(owner, ResponderProfilePatch(newCasePush = true))
        runCurrent()
        assertEquals(listOf("key-1"), writes)
    }

    @Test
    fun pausingClearsCasesAndDeniedPagesDiscardPreviousRecommendations() = runTest {
        var availability = ResponderAvailability.Available
        val requests = mutableListOf<String?>()
        val api = object : StubResponderApi() {
            override suspend fun profile(ownerId: String) = ResponderProfile(
                ownerId, VerificationStatus.Approved, availability = availability,
            )

            override suspend fun eligibleCases(ownerId: String, cursor: String?): EligibleCasesPage {
                requests += cursor
                if (cursor != null) throw AuthApiError(403, "FORBIDDEN", null)
                return EligibleCasesPage(listOf(case()), "next")
            }

            override suspend fun update(ownerId: String, key: String, changes: ResponderProfilePatch): ResponderProfile {
                availability = assertNotNull(changes.availability)
                return profile(ownerId)
            }
        }
        val controller = ResponderController(api, backgroundScope, { owner })
        controller.show(owner)
        runCurrent()
        assertEquals(listOf(case()), controller.state.value.cases.items)
        assertTrue(controller.canClaim(owner, case()))

        controller.loadCases(owner, append = true)
        runCurrent()
        assertTrue(controller.state.value.cases.items.isEmpty())
        assertEquals(ResponderIssue.Forbidden, controller.state.value.casesIssue)

        controller.refresh(owner)
        runCurrent()
        controller.update(owner, ResponderProfilePatch(availability = ResponderAvailability.Paused))
        assertTrue(controller.state.value.cases.items.isEmpty())
        runCurrent()
        controller.loadCases(owner)
        runCurrent()

        assertEquals(listOf(null, "next", null), requests)
        assertEquals(ResponderAvailability.Paused, controller.state.value.profile?.availability)
        assertFalse(controller.canClaim(owner, case()))
    }

    @Test
    fun manualAreaUsesValidCoordinatesAndMeterPrecision() {
        assertEquals(ResponderArea(GeoPoint(0.25, 1.0), 1_502), ResponderArea.create("0,25", "1", "1,502"))
        assertNull(ResponderArea.create("NaN", "0", "2"))
        assertNull(ResponderArea.create("0", "181", "2"))
        assertNull(ResponderArea.create("0", "0", "50,01"))
        assertNull(ResponderArea.create("0", "0", "0.5"))
    }

    private fun application() = ResponderApplication(
        displayName = "DEMO Applicant",
        organization = null,
        contact = ResponderContact(ContactType.Email, "demo@example.invalid"),
        regionId = "region",
        area = ResponderArea(GeoPoint(0.25, 0.5), 2_000),
        animals = setOf(DraftAnimal.Dog),
        capabilities = setOf(ResponderCapability.BasicAssistance),
        availability = ResponderAvailability.Paused,
    )

    private fun case() = EligibleCase(
        "case", DraftAnimal.Dog, DraftSituation.Injured, null, null, emptySet(), DraftUrgency.Standard, version = 1,
    )

    private open class StubResponderApi : ResponderApi {
        override suspend fun profile(ownerId: String) = ResponderProfile(ownerId, VerificationStatus.NotApplied)
        override suspend fun apply(ownerId: String, key: String, application: ResponderApplication): ResponderProfile =
            error("Unexpected application")

        override suspend fun update(ownerId: String, key: String, changes: ResponderProfilePatch): ResponderProfile =
            error("Unexpected update")

        override suspend fun eligibleCases(ownerId: String, cursor: String?): EligibleCasesPage =
            error("Unexpected case list")
    }

    private companion object {
        const val owner = "owner"
    }
}
