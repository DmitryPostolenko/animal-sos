package animalsos.auth

import animalsos.drafts.DraftChoice
import animalsos.drafts.DraftRepository
import animalsos.drafts.DraftSlot
import animalsos.drafts.TestDraftStorage
import animalsos.location.GeoPoint
import animalsos.report.DraftController
import animalsos.report.DraftSaveStatus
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
    fun lateRefreshCannotWriteOrRevokeTheReplacementLogin() = runTest {
        for (denied in listOf(false, true)) {
            val sessions = sessions()
            sessions.confirmSignIn(tokens("first"))
            now += 16.minutes
            val release = CompletableDeferred<Unit>()
            api.onRefresh = {
                release.await()
                if (denied) throw AuthApiError(401, "REFRESH_INVALID", null)
                tokens("stale")
            }
            val restore = async { sessions.restore() }
            runCurrent()
            val replacement = tokens("replacement")
            sessions.confirmSignIn(replacement)
            release.complete(Unit)
            assertNull(restore.await())
            assertEquals(profile, sessions.restore())
            assertEquals(replacement.accessToken, api.lastMeToken)
        }
    }

    @Test
    fun cancelledWaiterDoesNotCancelSharedRefresh() = runTest {
        val sessions = sessions()
        sessions.confirmSignIn(original)
        now += 16.minutes
        val release = CompletableDeferred<Unit>()
        api.onRefresh = { release.await(); tokens("replacement") }
        val leader = async { sessions.restore() }
        runCurrent()
        val waiter = async { sessions.restore() }
        runCurrent()
        waiter.cancel()
        runCurrent()
        assertTrue(waiter.isCancelled)
        release.complete(Unit)
        assertEquals(profile, leader.await())
        assertEquals(1, api.refreshCalls.size)
    }

    @Test
    fun delayedFirstChallengeJoinsTheNextRotationBeforeRetrying() = runTest {
        val sessions = sessions()
        sessions.confirmSignIn(original)
        val challenge = CompletableDeferred<Unit>()
        val retried = mutableListOf<String>()
        val slow = async {
            sessions.authenticatedForOwner(profile.id) { token ->
                if (token == original.accessToken) {
                    challenge.await()
                    throw AuthApiError(401, "AUTH_REQUIRED", null)
                }
                retried += token
                token
            }
        }
        runCurrent()
        val first = tokens("first")
        api.onRefresh = { first }
        sessions.authenticatedForOwner(profile.id) {
            if (it == original.accessToken) throw AuthApiError(401, "AUTH_REQUIRED", null)
        }
        val release = CompletableDeferred<Unit>()
        val second = tokens("second")
        api.onRefresh = { release.await(); second }
        val poll = async {
            sessions.authenticatedForOwner(profile.id) {
                if (it == first.accessToken) throw AuthApiError(401, "AUTH_REQUIRED", null)
                it
            }
        }
        runCurrent()
        challenge.complete(Unit)
        runCurrent()
        assertTrue(retried.isEmpty())
        release.complete(Unit)
        assertEquals(second.accessToken, slow.await())
        assertEquals(second.accessToken, poll.await())
        assertEquals(2, api.refreshCalls.size)
    }

    @Test
    fun failedLogoutClearStillFencesLateResponsesAndBlocksCredentialReuse() = runTest {
        val sessions = sessions()
        sessions.confirmSignIn(original)
        val release = CompletableDeferred<Unit>()
        val poll = async {
            assertFailsWith<AuthApiError> {
                sessions.authenticatedForOwner(profile.id) { release.await(); "demo-private" }
            }
        }
        runCurrent()
        store.failClear = true
        assertFailsWith<SessionStorageError> { sessions.signOut(false) }
        release.complete(Unit)
        assertEquals("AUTH_REQUIRED", poll.await().code)
        assertFailsWith<SessionStorageError> {
            sessions.authenticatedForOwner(profile.id) { error("Reused credentials after failed cleanup") }
        }
        store.failClear = false
        assertTrue(sessions.signOut(false))
        assertNull(store.value)
    }

    @Test
    fun pausedDownloadDoesNotBlockRequestsOrLoseItsResultDuringRotation() = runTest {
        val sessions = sessions()
        sessions.confirmSignIn(original)
        val release = CompletableDeferred<Unit>()
        val download = async {
            sessions.authenticatedForOwner(profile.id) { release.await(); "demo-image" }
        }
        runCurrent()
        val replacement = tokens("replacement")
        api.onRefresh = { replacement }
        val poll = async {
            sessions.authenticatedForOwner(profile.id) {
                if (it == original.accessToken) throw AuthApiError(401, "AUTH_REQUIRED", null)
                it
            }
        }
        runCurrent()
        assertTrue(poll.isCompleted)
        assertEquals(replacement.accessToken, poll.await())
        release.complete(Unit)
        assertEquals("demo-image", download.await())
    }

    @Test
    fun simultaneousAndDelayedChallengesShareOneSuccessfulOrFailedRefresh() = runTest {
        for (failure in listOf(false, true)) {
            val sessions = sessions()
            sessions.confirmSignIn(original)
            api.refreshCalls.clear()
            val release = CompletableDeferred<Unit>()
            val delayed = CompletableDeferred<Unit>()
            val challenge = CompletableDeferred<Unit>()
            val replacement = tokens("replacement")
            api.onRefresh = {
                release.await()
                if (failure) error("DEMO dropped response")
                replacement
            }
            var started = 0
            val calls = List(3) { index ->
                async {
                    runCatching {
                        sessions.authenticatedForOwner(profile.id) {
                            if (it == original.accessToken) {
                                started++
                                if (index == 2) delayed.await() else challenge.await()
                                throw AuthApiError(401, "AUTH_REQUIRED", null)
                            }
                            it
                        }
                    }
                }
            }
            runCurrent()
            assertEquals(3, started)
            challenge.complete(Unit)
            runCurrent()
            assertEquals(1, api.refreshCalls.size)
            release.complete(Unit)
            runCurrent()
            delayed.complete(Unit)
            for (call in calls) {
                if (failure) assertTrue(call.await().exceptionOrNull() is IllegalStateException)
                else assertEquals(replacement.accessToken, call.await().getOrThrow())
            }
            assertEquals(1, api.refreshCalls.size)
            if (failure) {
                api.onRefresh = { replacement }
                assertEquals(profile, sessions.restore())
                assertEquals(2, api.refreshCalls.size)
                assertEquals(api.refreshCalls.first(), api.refreshCalls.last())
            }
        }
    }

    @Test
    fun cancelledLeaderLeavesWaiterFreeToReplayTheSameRefreshKey() = runTest {
        val sessions = sessions()
        sessions.confirmSignIn(original)
        now += 16.minutes
        api.onRefresh = { CompletableDeferred<TokenPair>().await() }
        val first = async { sessions.restore() }
        val second = async { sessions.restore() }
        runCurrent()
        assertEquals(1, api.refreshCalls.size)
        api.onRefresh = { tokens("replacement") }
        first.cancel()
        runCurrent()
        assertTrue(first.isCancelled)
        assertEquals(profile, second.await())
        assertEquals(2, api.refreshCalls.size)
        assertEquals(api.refreshCalls.first(), api.refreshCalls.last())
    }

    @Test
    fun oldSuccessChallengeAndTerminalErrorsCannotAffectAnotherLoginEvenForSameOwner() = runTest {
        for (owner in listOf(profile.id, "demo-account-b")) {
            val sessions = sessions()
            api.onMe = { profile }
            sessions.confirmSignIn(original)
            val release = CompletableDeferred<Unit>()
            val responses = listOf(null, 401, 503).map { status ->
                async {
                    assertFailsWith<AuthApiError> {
                        sessions.authenticatedForOwner(profile.id) {
                            release.await()
                            if (status != null) throw AuthApiError(status, "DEMO_STALE", null)
                            "demo-private"
                        }
                    }
                }
            }
            api.onMe = { release.await(); throw AuthApiError(403, "DEMO_FORBIDDEN", null) }
            val terminal = async { sessions.restore() }
            runCurrent()
            api.onMe = { profile.copy(id = owner) }
            val replacement = async { sessions.confirmSignIn(original) }
            runCurrent()
            assertTrue(replacement.isCompleted)
            release.complete(Unit)
            assertNull(terminal.await())
            for (response in responses) assertEquals("AUTH_REQUIRED", response.await().code)
            assertTrue(api.refreshCalls.isEmpty())
            assertEquals(owner, sessions.restore()?.id)
        }
    }

    @Test
    fun signOutClearsImmediatelyAndUsesInFlightRefreshOnlyToRevoke() = runTest {
        val sessions = sessions()
        sessions.confirmSignIn(original)
        now += 16.minutes
        val release = CompletableDeferred<Unit>()
        val replacement = tokens("replacement")
        api.onRefresh = { release.await(); replacement }
        api.onLogout = { token, _ -> assertEquals(replacement.accessToken, token) }
        val restore = async { sessions.restore() }
        runCurrent()
        val logout = async { sessions.signOut(false) }
        runCurrent()
        assertNull(store.value)
        release.complete(Unit)
        assertTrue(logout.await())
        assertNull(restore.await())
        assertNull(store.value)
        assertEquals(1, api.refreshCalls.size)
    }

    @Test
    fun lateTerminalResponseCannotInterruptDeletionOrReopenTheSession() = runTest {
        val sessions = sessions()
        sessions.confirmSignIn(original)
        val terminal = CompletableDeferred<Unit>()
        api.onMe = { terminal.await(); throw AuthApiError(403, "DEMO_FORBIDDEN", null) }
        val poll = async { sessions.restore() }
        runCurrent()
        val release = CompletableDeferred<Unit>()
        val accepted = DeletionReceipt(now + 30.days, emptySet())
        api.onDeletion = { _, _, _ -> release.await(); accepted }
        var receipt: DeletionReceipt? = null
        val deletion = async { sessions.confirmDeletion(profile.id, "demo-deletion", "123456") { receipt = it } }
        runCurrent()
        terminal.complete(Unit)
        runCurrent()
        assertFalse(poll.isCompleted)
        release.complete(Unit)
        deletion.await()
        assertEquals(accepted, receipt)
        assertNull(poll.await())
        assertNull(sessions.restore())
        sessions.clearDeletedSession()
        assertNull(store.value)
    }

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
    fun theGuestEditorDoesNotWaitForIdentityAndUntouchedRestorationLeavesNoGuestRow() = runTest {
        sessions().confirmSignIn(original)
        val (_, first) = controller()
        first.editDescription("DEMO owner")
        runCurrent()
        assertNull(draftStorage.guest)
        assertNull(first.state.value.choice)
        val primary = assertNotNull(draftStorage.draft)
        val release = CompletableDeferred<Unit>()
        api.onMe = { release.await(); profile }
        draftStorage.reads.clear()
        val (auth, editor) = controller()
        assertEquals(AuthStage.Starting, auth.state.value.stage)
        assertEquals(DraftSaveStatus.NewGuest, editor.state.value.saveStatus)
        assertNull(draftStorage.guest)
        assertEquals(listOf(DraftSlot.OfflineGuest), draftStorage.reads)
        editor.editDescription("DEMO while waiting")
        runCurrent()
        assertEquals("DEMO while waiting", draftStorage.guest?.description)
        assertEquals(primary, draftStorage.draft)
        assertEquals(listOf(DraftSlot.OfflineGuest), draftStorage.reads)
        release.complete(Unit)
        runCurrent()
        assertEquals(AuthStage.SignedIn, auth.state.value.stage)
        assertEquals(primary.clientRequestId, editor.state.value.draft?.clientRequestId)
        assertEquals(DraftChoice.OpenGuest, editor.state.value.choice)
    }

    @Test
    fun coldRestoreFailureKeepsTheOwnerClosedAndReverificationPreservesQueuedGuestEdits() = runTest {
        sessions().confirmSignIn(original)
        val (_, signedIn) = controller()
        signedIn.editDescription("DEMO owner only")
        signedIn.selectPoint(GeoPoint(12.0, 120.0))
        signedIn.confirmPoint()
        runCurrent()
        val privateDraft = assertNotNull(draftStorage.draft)
        draftStorage.reads.clear()
        api.onMe = { throw AuthApiError(503, null, null) }
        val (auth, draft) = controller()
        assertEquals(AuthStage.RestoreUnavailable, auth.state.value.stage)
        val guest = assertNotNull(draft.state.value.draft)
        assertNull(guest.ownerId)
        assertNull(guest.location.point)
        assertEquals("", guest.description)
        assertEquals(listOf(DraftSlot.OfflineGuest), draftStorage.reads)
        assertEquals(privateDraft, draftStorage.draft)
        auth.restore()
        runCurrent()
        assertEquals(guest, draft.state.value.draft)
        assertEquals(listOf(DraftSlot.OfflineGuest), draftStorage.reads)

        val release = CompletableDeferred<Unit>()
        draftStorage.beforeWrite = { if (it.description == "DEMO pending") release.await() }
        draft.editDescription("DEMO pending")
        runCurrent()
        draft.editDescription("DEMO latest")
        api.onMe = { profile }
        auth.restore()
        runCurrent()
        assertEquals(AuthStage.SignedIn, auth.state.value.stage)
        assertNull(draft.state.value.draft)
        release.complete(Unit)
        runCurrent()
        val restored = assertNotNull(draft.state.value.draft)
        assertEquals(privateDraft.copy(requiresReview = true), restored)
        assertEquals(DraftChoice.OpenGuest, draft.state.value.choice)
        assertEquals("DEMO latest", draftStorage.guest?.description)
        draft.chooseDraft(restored.clientRequestId, DraftChoice.OpenGuest, profile.id)
        runCurrent()
        assertEquals(guest.clientRequestId, draft.state.value.draft?.clientRequestId)
        assertEquals("DEMO latest", draft.state.value.draft?.description)
        draft.editDescription("DEMO local revision")
        runCurrent()
        auth.signOut(false)
        runCurrent()
        assertEquals(AuthStage.Guest, auth.state.value.stage)
        assertNull(draftStorage.draft)
        assertEquals("DEMO local revision", draft.state.value.draft?.description)
        assertNull(draft.state.value.draft?.ownerId)
        assertFalse(draft.state.value.canPublish)
    }

    @Test
    fun deletingAnAccountWhileEditingTheSeparateGuestRemovesOnlyTheOwnersRow() = runTest {
        sessions().confirmSignIn(original)
        val (_, originalDraft) = controller()
        originalDraft.editDescription("DEMO private draft")
        runCurrent()
        api.onMe = { throw AuthApiError(503, null, null) }
        val (auth, draft) = controller()
        draft.editDescription("DEMO guest draft")
        runCurrent()
        api.onMe = { profile }
        auth.restore()
        runCurrent()
        draft.chooseDraft(assertNotNull(draft.state.value.draft).clientRequestId, DraftChoice.OpenGuest, profile.id)
        runCurrent()
        val guest = assertNotNull(draft.state.value.draft)
        assertNull(guest.ownerId)
        openDeletion(auth)
        api.onDeletion = { _, _, _ -> DeletionReceipt(now + 30.days, emptySet()) }
        auth.confirmDeletion("123456")
        runCurrent()
        assertEquals(AuthStage.Guest, auth.state.value.stage)
        assertNull(draftStorage.draft)
        assertEquals(guest, draftStorage.guest)
        assertEquals(guest, draft.state.value.draft)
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
        var failClear = false
        override fun read() = value
        override fun write(value: String) {
            this.value = value
        }
        override fun clear() {
            check(!failClear)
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
