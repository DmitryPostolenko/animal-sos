package animalsos.cases

import animalsos.auth.AuthApiError
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import kotlinx.coroutines.withContext
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNotNull
import kotlin.test.assertNull
import kotlin.test.assertTrue

@OptIn(ExperimentalCoroutinesApi::class)
class CaseBlockControllerTest {
    @Test
    fun confirmationRechecksTheOwnerAndCurrentCounterpart() = runTest {
        val api = BlockApi()
        var owner: String? = source.ownerId
        var counterpart: String? = "first-participant"
        val controller = CaseBlockController(
            api, backgroundScope, { owner },
            counterpart = { request -> counterpart.takeIf { request == source } },
            onAccessChanging = { _, _ -> },
        )
        val first = assertNotNull(controller.candidate(source))
        counterpart = "second-participant"
        controller.block(first)
        controller.block(first.copy(source = source.copy(caseId = "another-case")))
        counterpart = source.ownerId
        assertNull(controller.candidate(source))
        counterpart = "second-participant"
        val second = assertNotNull(controller.candidate(source))
        owner = "another-owner"
        controller.block(second)
        controller.unblock(source.ownerId)
        runCurrent()
        assertTrue(api.calls.isEmpty())
    }

    @Test
    fun lostResponsesKeepTheirActionKeysAndUndoUsesOnlyTheEstablishedBlock() = runTest {
        val api = BlockApi()
        api.onBlock = { if (api.calls.size == 1) throw AuthApiError(503, "UNAVAILABLE", null) }
        api.onUnblock = { if (api.calls.size == 3) error("Lost unblock response") }
        val changes = mutableListOf<Boolean>()
        var counterpart: String? = "participant"
        var keys = 0
        val controller = CaseBlockController(
            api, backgroundScope, { source.ownerId },
            counterpart = { counterpart },
            onAccessChanging = { owner, working ->
                assertEquals(source.ownerId, owner)
                changes += working
            },
            newKey = { "key-${++keys}" },
        )
        val candidate = assertNotNull(controller.candidate(source))
        controller.block(candidate)
        assertEquals(listOf(true), changes)
        assertEquals(CaseBlockStatus.Blocking, controller.state.value?.status)
        controller.block(candidate)
        runCurrent()
        assertEquals(CaseBlockStatus.RetryBlock, controller.state.value?.status)
        counterpart = null
        controller.unblock(source.ownerId)
        controller.retry(source.ownerId)
        runCurrent()
        assertEquals(CaseBlockStatus.Blocked, controller.state.value?.status)
        controller.unblock(source.ownerId)
        runCurrent()
        assertEquals(CaseBlockStatus.RetryUnblock, controller.state.value?.status)
        controller.retry(source.ownerId)
        runCurrent()
        assertEquals(CaseBlockStatus.Unblocked, controller.state.value?.status)
        controller.unblock(source.ownerId)
        runCurrent()
        assertEquals(
            listOf("block:participant:key-1", "block:participant:key-1", "unblock:participant:key-2", "unblock:participant:key-2"),
            api.calls,
        )
        assertEquals(List(4) { listOf(true, false) }.flatten(), changes)
    }

    @Test
    fun removedBlockReplayStopsRetryAndAccountChangeIgnoresLateCompletion() = runTest {
        val api = BlockApi()
        val release = CompletableDeferred<Unit>()
        api.onBlock = {
            when (api.calls.size) {
                1 -> error("Lost response")
                2 -> throw AuthApiError(409, "BLOCK_STATE_CHANGED", null)
                else -> withContext(NonCancellable) { release.await() }
            }
        }
        var owner: String? = source.ownerId
        val changes = mutableListOf<Boolean>()
        val controller = CaseBlockController(
            api, backgroundScope, { owner },
            counterpart = { "participant" },
            onAccessChanging = { _, working -> changes += working },
        )
        val candidate = assertNotNull(controller.candidate(source))
        controller.block(candidate)
        runCurrent()
        controller.retry(source.ownerId)
        runCurrent()
        assertEquals(CaseBlockStatus.Changed, controller.state.value?.status)
        controller.retry(source.ownerId)
        controller.unblock(source.ownerId)
        runCurrent()
        assertEquals(2, api.calls.size)

        controller.block(candidate)
        runCurrent()
        owner = null
        controller.onSessionChanged(null)
        release.complete(Unit)
        runCurrent()
        assertNull(controller.state.value)
        assertEquals(listOf(true, false, true, false, true), changes)
    }

    private class BlockApi : CaseBlockApi {
        val calls = mutableListOf<String>()
        var onBlock: suspend () -> Unit = {}
        var onUnblock: suspend () -> Unit = {}

        override suspend fun block(ownerId: String, targetId: String, key: String) {
            calls += "block:$targetId:$key"
            onBlock()
        }

        override suspend fun unblock(ownerId: String, targetId: String, key: String) {
            calls += "unblock:$targetId:$key"
            onUnblock()
        }
    }

    companion object {
        private val source = CaseBlockSource("owner", "case", reporter = true)
    }
}
