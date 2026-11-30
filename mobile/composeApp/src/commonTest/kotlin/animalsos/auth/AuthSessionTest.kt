package animalsos.auth

import animalsos.drafts.DraftRepository
import animalsos.drafts.TestDraftStorage
import animalsos.location.GeoPoint
import animalsos.report.DraftController
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.async
import kotlinx.coroutines.test.StandardTestDispatcher
import kotlinx.coroutines.test.TestScope
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import kotlinx.coroutines.withContext
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertFalse
import kotlin.test.assertNotEquals
import kotlin.test.assertNotNull
import kotlin.test.assertNull
import kotlin.test.assertTrue
import kotlin.time.Duration.Companion.days
import kotlin.time.Duration.Companion.minutes
import kotlin.time.Duration.Companion.seconds
import kotlin.time.Instant

@OptIn(ExperimentalCoroutinesApi::class)
class AuthSessionTest {
    private var now = Instant.parse("2026-11-07T08:00:00Z")
    private val profile = AccountProfile("demo-account-a", null, "en")
    private val original = tokens("original")
    private val store = TestSecureStore()
    private val draftStorage = TestDraftStorage()
    private val api = TestAuthApi()
    private var nextKey = 0
    private var nextDraft = 0

    @Test
    fun lostRotationResponseReusesDurableKeyAfterRepositoryRecreation() = runTest {
        sessions().confirmSignIn(original)
        now += 16.minutes
        val replacement = tokens("replacement")
        api.onRefresh = { error("DEMO dropped response") }
        assertFailsWith<IllegalStateException> { sessions().restore() }
        assertEquals(listOf(original.refreshToken to "demo-key-1"), api.refreshCalls)

        api.onRefresh = { replacement }
        assertEquals(profile, sessions().restore())
        assertEquals(
            listOf(original.refreshToken to "demo-key-1", original.refreshToken to "demo-key-1"),
            api.refreshCalls,
        )
        assertEquals(replacement.accessToken, api.lastMeToken)
        assertEquals(profile, sessions().restore())
        assertEquals(2, api.refreshCalls.size)
    }

    @Test
    fun concurrentRequestsShareOneRotationAndRevocationClearsStorage() = runTest {
        val sessions = sessions()
        sessions.confirmSignIn(original)
        now += 16.minutes
        val allowResponse = CompletableDeferred<Unit>()
        val replacement = tokens("replacement")
        api.onRefresh = {
            allowResponse.await()
            replacement
        }
        val first = async { sessions.restore() }
        val second = async { sessions.restore() }
        runCurrent()
        assertEquals(1, api.refreshCalls.size)
        allowResponse.complete(Unit)
        assertEquals(profile, first.await())
        assertEquals(profile, second.await())
        assertEquals(1, api.refreshCalls.size)

        now += 16.minutes
        api.onRefresh = { throw AuthApiError(401, "REFRESH_INVALID", null) }
        assertNull(sessions.restore())
        assertNull(store.value)
    }

    @Test
    fun profileMustMatchStoredAccountAndLogoutClearsBeforeCallingServer() = runTest {
        val sessions = sessions()
        sessions.confirmSignIn(original)
        api.onMe = { profile.copy(id = "demo-account-b") }
        assertNull(sessions.restore())
        assertNull(store.value)

        api.onMe = { profile }
        sessions.confirmSignIn(original)
        api.onLogout = { _, all ->
            assertTrue(all)
            assertNull(store.value)
            throw AuthApiError(503, null, null)
        }
        assertFalse(sessions.signOut(all = true))
        assertNull(store.value)
    }

    @Test
    fun caseRequestsKeepAccessOwnerBoundAndPreserveSessionOnReadOnly() = runTest {
        val sessions = sessions()
        sessions.confirmSignIn(original)
        assertFailsWith<AuthApiError> {
            sessions.authenticatedForOwner("demo-account-b") {
                error("A stale request must not receive another account's token")
            }
        }
        val forbidden = assertFailsWith<AuthApiError> {
            sessions.authenticatedForOwner(profile.id) { token ->
                assertEquals(original.accessToken, token)
                throw AuthApiError(403, "SERVICE_READ_ONLY", null)
            }
        }
        assertEquals("SERVICE_READ_ONLY", forbidden.code)
        assertNotNull(store.value)
        assertEquals("demo-result", sessions.authenticatedForOwner(profile.id) { "demo-result" })

        api.onRefresh = { throw AuthApiError(401, "REFRESH_INVALID", null) }
        val denied = assertFailsWith<AuthApiError> {
            sessions.authenticatedForOwner(profile.id) { throw AuthApiError(401, "AUTH_REQUIRED", null) }
        }
        assertEquals(401, denied.status)
        assertNull(store.value)
    }

    @Test
    fun logoutRevokesWithUnexpiredAccessWhenRefreshReplayHasExpired() = runTest {
        sessions().confirmSignIn(original)
        api.onMe = { throw AuthApiError(401, null, null) }
        api.onRefresh = { error("DEMO dropped response") }
        assertFailsWith<IllegalStateException> { sessions().restore() }
        now += 61.seconds
        api.onRefresh = { throw AuthApiError(401, "REFRESH_INVALID", null) }
        api.onLogout = { accessToken, all ->
            assertEquals(original.accessToken, accessToken)
            assertTrue(all)
            assertNull(store.value)
        }

        assertTrue(sessions().signOut(all = true))
        assertEquals(listOf(original.refreshToken to "demo-key-1"), api.refreshCalls)
        assertNull(store.value)
    }

    @Test
    fun verifiedSignInPreservesGuestDraftThroughQueuedWriteAndPurgesItAtLogout() = runTest {
        val (auth, draft) = controller()
        val initial = assertNotNull(draft.state.value.draft)
        draft.selectPoint(GeoPoint(12.0, 120.0))
        draft.confirmPoint()
        runCurrent()
        val allowWrite = CompletableDeferred<Unit>()
        draftStorage.beforeWrite = { edited ->
            if (edited.description == "DEMO first edit") allowWrite.await()
        }
        draft.editDescription("DEMO first edit")
        runCurrent()
        draft.editDescription("DEMO latest edit")
        requestCode(auth)
        api.onMe = { throw AuthApiError(503, null, null) }
        auth.verify("123456", accepted = true)
        runCurrent()
        assertEquals(AuthStage.ConfirmedCode, auth.state.value.stage)
        assertNull(draft.state.value.draft?.ownerId)
        assertNull(store.value)

        api.onMe = { profile }
        auth.finishSignIn()
        runCurrent()
        assertEquals(AuthStage.SignedIn, auth.state.value.stage)
        assertNull(draft.state.value.draft)
        allowWrite.complete(Unit)
        runCurrent()
        val attached = assertNotNull(draft.state.value.draft)
        assertEquals(profile.id, attached.ownerId)
        assertEquals(initial.clientRequestId, attached.clientRequestId)
        assertEquals(initial.observedAtEpochMillis, attached.observedAtEpochMillis)
        assertEquals("DEMO latest edit", attached.description)
        assertEquals(GeoPoint(12.0, 120.0), attached.location.point)
        assertFalse(attached.location.isConfirmed)
        assertTrue(attached.requiresReview)

        auth.signOut(all = false)
        assertNull(draft.state.value.draft)
        runCurrent()
        val guest = assertNotNull(draft.state.value.draft)
        assertEquals(AuthStage.Guest, auth.state.value.stage)
        assertNotEquals(attached.clientRequestId, guest.clientRequestId)
        assertEquals("", guest.description)
        assertNull(guest.ownerId)
        assertNull(store.value)
    }

    @Test
    fun cancellingSignInDiscardsLateVerificationWithoutAttachingDraft() = runTest {
        val (auth, draft) = controller()
        requestCode(auth)
        val release = CompletableDeferred<Unit>()
        api.onVerify = {
            withContext(NonCancellable) { release.await() }
            original
        }
        auth.verify("123456", accepted = true)
        runCurrent()
        auth.closePanel()
        release.complete(Unit)
        runCurrent()

        assertEquals(AuthStage.Guest, auth.state.value.stage)
        assertNull(draft.state.value.draft?.ownerId)
        assertNull(store.value)
        assertNull(api.lastMeToken)
    }

    @Test
    fun staleDocumentVersionsInvalidateConfirmationAndUnknownVersionsCannotBeAccepted() = runTest {
        val (auth, _) = controller()
        requestCode(auth)
        api.onVerify = { throw AuthApiError(409, "DOCUMENT_VERSION_CONFLICT", null) }
        api.versions = DocumentVersions("demo-terms-v2", "demo-privacy-v2")
        auth.verify("123456", accepted = true)
        runCurrent()

        assertEquals(AuthStage.Code, auth.state.value.stage)
        assertEquals(1, auth.state.value.consentRevision)
        assertEquals(AuthNotice.DocumentsUnavailable, auth.state.value.notice)
        assertNull(auth.state.value.documents)
        auth.verify("123456", accepted = true)
        runCurrent()
        assertEquals(1, api.verifyCalls)
        assertNull(store.value)
    }

    @Test
    fun acceptedDeletionFencesLateWritesAndClearsTheSessionBeforeShowingTheReceipt() = runTest {
        sessions().confirmSignIn(original)
        val (auth, draft) = controller()
        val release = CompletableDeferred<Unit>()
        draftStorage.beforeWrite = { if (it.description == "DEMO private draft") release.await() }
        draft.editDescription("DEMO private draft")
        runCurrent()

        openDeletion(auth)
        auth.requestDeletionCode()
        assertEquals(1, api.deletionChallenges)
        val accepted = DeletionReceipt(now + 30.days, emptySet())
        api.onDeletion = { access, challenge, code ->
            assertEquals(original.accessToken, access)
            assertEquals("demo-deletion-challenge", challenge)
            assertEquals("123456", code)
            accepted
        }
        auth.confirmDeletion("123456")
        auth.closePanel()
        auth.onForeground()
        auth.signOut(false)
        runCurrent()
        assertNull(store.value)
        assertNull(auth.state.value.profile)
        assertNull(draft.state.value.draft)
        assertEquals(AuthStage.DeletionCleanup, auth.state.value.stage)
        release.complete(Unit)
        runCurrent()
        assertEquals(AuthStage.Guest, auth.state.value.stage)
        assertEquals(accepted, auth.state.value.deletionReceipt)
        val guest = assertNotNull(draftStorage.draft)
        assertNull(guest.ownerId)
        assertEquals("", guest.description)
        assertEquals(guest, draft.state.value.draft)
    }

    @Test
    fun challengeDenialKeepsSessionAndCleanupRetryNeverRepeatsDeletion() = runTest {
        sessions().confirmSignIn(original)
        val (auth, draft) = controller()
        openDeletion(auth)
        api.onDeletion = { _, _, _ -> throw AuthApiError(401, "AUTH_CHALLENGE_INVALID", null) }
        auth.confirmDeletion("111111")
        runCurrent()
        assertEquals(AuthNotice.CodeInvalid, auth.state.value.notice)
        assertEquals(AccountPage.DeletionCode, auth.state.value.accountPage)
        assertTrue(api.refreshCalls.isEmpty())
        assertNotNull(store.value)
        assertEquals(profile.id, draft.state.value.draft?.ownerId)

        var confirmations = 0
        api.onDeletion = { _, _, _ -> confirmations++; DeletionReceipt(now + 30.days, emptySet()) }
        draftStorage.beforeDelete = { error("DEMO storage unavailable") }
        auth.confirmDeletion("123456")
        runCurrent()
        assertEquals(AuthStage.DeletionCleanup, auth.state.value.stage)
        assertNull(store.value)
        assertNull(draft.state.value.draft)
        draftStorage.beforeDelete = {}
        auth.retryDeletionCleanup()
        runCurrent()
        assertEquals(AuthStage.Guest, auth.state.value.stage)
        assertNull(draftStorage.draft?.ownerId)
        assertEquals(1, confirmations)
    }

    @Test
    fun pollQueuedBehindDeletionNeverReceivesTheRevokedToken() = runTest {
        val sessions = sessions()
        sessions.confirmSignIn(original)
        val release = CompletableDeferred<Unit>()
        api.onDeletion = { _, _, _ ->
            release.await()
            DeletionReceipt(now + 30.days, emptySet())
        }
        val request = async { sessions.confirmDeletion(profile.id, "demo-deletion", "123456") {} }
        runCurrent()
        val poll = async {
            assertFailsWith<AuthApiError> {
                sessions.authenticatedForOwner(profile.id) { error("Poll received a deleted account token") }
            }
        }
        release.complete(Unit)
        request.await()
        assertEquals(401, poll.await().status)
        sessions.clearDeletedSession()
        assertNull(store.value)
    }

    private fun TestScope.openDeletion(auth: AuthController) {
        auth.openPanel()
        auth.openAccount()
        auth.explainDeletion()
        auth.requestDeletionCode()
        runCurrent()
        assertEquals(AccountPage.DeletionCode, auth.state.value.accountPage)
    }

    private fun TestScope.sessions() = SessionRepository(
        api,
        store,
        { "demo-key-${++nextKey}" },
        { now },
        StandardTestDispatcher(testScheduler),
    )

    private fun TestScope.controller(): Pair<AuthController, DraftController> {
        val draft = DraftController(
            DraftRepository(draftStorage, { now.toEpochMilliseconds() }, { "demo-draft-${++nextDraft}" }),
            backgroundScope,
            openOnStart = false,
        )
        val auth = AuthController(api, sessions(), draft, backgroundScope, "en", { "demo-device" }) { now }
        runCurrent()
        return auth to draft
    }

    private fun TestScope.requestCode(auth: AuthController) {
        auth.openPanel()
        auth.requestCode("demo@example.invalid")
        runCurrent()
        assertEquals(AuthStage.Code, auth.state.value.stage)
    }

    private fun tokens(tag: String) = TokenPair(
        "demo-access-$tag", now + 15.minutes, "demo-refresh-$tag", now + 30.days,
    )

    private class TestSecureStore : SecureSessionStore {
        var value: String? = null
        override fun read() = value
        override fun write(value: String) {
            this.value = value
        }
        override fun clear() {
            value = null
        }
    }

    private inner class TestAuthApi : AuthApi {
        val refreshCalls = mutableListOf<Pair<String, String>>()
        var verifyCalls = 0
        var lastMeToken: String? = null
        var versions = DocumentVersions("demo-terms-v1", "demo-privacy-v1")
        var onRefresh: suspend () -> TokenPair = { error("Unexpected rotation") }
        var onMe: suspend () -> AccountProfile = { profile }
        var onLogout: suspend (String, Boolean) -> Unit = { _, _ -> }
        var deletionChallenges = 0
        var onDeletion: suspend (String, String, String) -> DeletionReceipt = { _, _, _ -> error("Unexpected deletion") }

        override suspend fun deletionChallenge(accessToken: String): EmailChallenge {
            assertEquals(original.accessToken, accessToken)
            deletionChallenges++
            return EmailChallenge("demo-deletion-challenge", now + 10.minutes, now + 60.seconds)
        }

        override suspend fun confirmDeletion(accessToken: String, challengeId: String, code: String): DeletionReceipt =
            onDeletion(accessToken, challengeId, code)

        var onVerify: suspend () -> TokenPair = { original }

        override suspend fun documents() = versions

        override suspend fun acceptDocuments(accessToken: String, versions: DocumentVersions) {
            error("Unexpected policy acceptance")
        }

        override suspend fun requestCode(email: String, locale: String, deviceId: String) =
            EmailChallenge("demo-challenge", now + 10.minutes, now + 60.seconds)

        override suspend fun verify(
            challengeId: String,
            code: String,
            versions: DocumentVersions,
            deviceId: String,
        ): TokenPair {
            verifyCalls++
            return onVerify()
        }

        override suspend fun refresh(refreshToken: String, key: String): TokenPair {
            refreshCalls += refreshToken to key
            return onRefresh()
        }

        override suspend fun me(accessToken: String): AccountProfile {
            lastMeToken = accessToken
            return onMe()
        }

        override suspend fun saveOnboarding(accessToken: String, key: String, onboarding: PilotOnboarding) {
            error("Unexpected onboarding")
        }

        override suspend fun updateDisplayName(accessToken: String, displayName: String) =
            profile.copy(displayName = displayName)

        override suspend fun logout(accessToken: String, all: Boolean) = onLogout(accessToken, all)
    }
}
