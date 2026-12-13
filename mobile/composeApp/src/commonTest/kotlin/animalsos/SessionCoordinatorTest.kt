package animalsos

import animalsos.auth.AccountProfile
import animalsos.auth.AuthStage
import animalsos.auth.AuthUiState
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.cancel
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import kotlin.test.Test
import kotlin.test.assertEquals

@OptIn(ExperimentalCoroutinesApi::class)
class SessionCoordinatorTest {
    @Test
    fun pendingRestoreDefersDeviceDraftAndLinksButImmediatelyRevokesPrivateAccess() = runTest {
        val session = SessionFixture(backgroundScope)
        runCurrent()
        session.expect("chat", "photos", "cases:null", "inbox:null")

        session.auth.value = AuthUiState(stage = AuthStage.RestoreUnavailable)
        runCurrent()
        session.expect()

        session.auth.value = signedIn("DEMO-A")
        runCurrent()
        session.expect("push:DEMO-A", "draft:DEMO-A", "chat", "photos", "cases:DEMO-A", "inbox:DEMO-A")

        session.auth.value = session.auth.value.copy(stage = AuthStage.RestoreUnavailable)
        runCurrent()
        session.expect("chat", "photos", "cases:null", "inbox:null")

        session.auth.value = AuthUiState(stage = AuthStage.Guest)
        runCurrent()
        session.expect("push:null", "draft:null", "clearLinks")
    }

    @Test
    fun accountReplacementInvalidatesOnceAndForwardsTheOriginalRevokedOwnerToAuth() = runTest {
        val session = SessionFixture(backgroundScope, signedIn("DEMO-A"))
        runCurrent()
        session.expect("push:DEMO-A", "draft:DEMO-A", "chat", "photos", "cases:DEMO-A", "inbox:DEMO-A")

        session.auth.value = session.auth.value.copy(panelOpen = true)
        runCurrent()
        session.expect()

        session.auth.value = signedIn("DEMO-B")
        runCurrent()
        session.expect("push:DEMO-B", "draft:DEMO-B", "chat", "photos", "cases:DEMO-B", "inbox:DEMO-B")

        session.invalidated.emit("DEMO-A")
        runCurrent()
        session.expect("ended:DEMO-A")

        session.auth.value = session.auth.value.copy(stage = AuthStage.SigningOut)
        runCurrent()
        session.expect("push:null", "draft:null", "clearLinks", "chat", "photos", "cases:null", "inbox:null")
        session.auth.value = AuthUiState(stage = AuthStage.Guest)
        runCurrent()
        session.expect("push:null", "draft:null", "clearLinks")
    }

    @Test
    fun cancellingTheAppScopeUnsubscribesAllObservers() = runTest {
        val session = SessionFixture(backgroundScope)
        runCurrent()
        assertEquals(2, session.auth.subscriptionCount.value)
        assertEquals(1, session.invalidated.subscriptionCount.value)
        backgroundScope.cancel()
        runCurrent()
        assertEquals(0, session.auth.subscriptionCount.value)
        assertEquals(0, session.invalidated.subscriptionCount.value)
    }

    private fun signedIn(id: String) = AuthUiState(
        stage = AuthStage.SignedIn,
        profile = AccountProfile(id, null, "en"),
    )

    private class SessionFixture(scope: CoroutineScope, initial: AuthUiState = AuthUiState()) {
        val auth = MutableStateFlow(initial)
        val invalidated = MutableSharedFlow<String>()
        private val events = mutableListOf<String>()

        init {
            SessionCoordinator(
                authState = auth,
                invalidatedOwners = invalidated,
                onSessionEnded = { events += "ended:$it" },
                updatePush = { events += "push:$it" },
                changeDraftOwner = { events += "draft:$it" },
                clearPushLinks = { events += "clearLinks" },
                invalidateChat = { events += "chat" },
                invalidatePhotos = { events += "photos" },
                sessionListeners = listOf({ events += "cases:$it" }, { events += "inbox:$it" }),
            ).start(scope)
        }

        fun expect(vararg expected: String) {
            assertEquals(expected.toList(), events)
            events.clear()
        }
    }
}
