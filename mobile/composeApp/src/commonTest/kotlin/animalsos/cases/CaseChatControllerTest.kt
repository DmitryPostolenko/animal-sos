package animalsos.cases

import animalsos.auth.AuthApiError
import animalsos.auth.SecureSessionStore
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.test.StandardTestDispatcher
import kotlinx.coroutines.test.advanceTimeBy
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import kotlinx.coroutines.withContext
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNull
import kotlin.test.assertSame
import kotlin.test.assertTrue
import kotlin.time.Duration.Companion.minutes
import kotlin.time.Instant

@OptIn(ExperimentalCoroutinesApi::class)
class CaseChatControllerTest {
    @Test
    fun pairChangeImmediatelyDropsMountedChatHistoryAndPendingDraft() = runTest {
        val api = ChatApi(CaseChatAccess(assignment))
        api.read = { _, _ -> CaseMessagesPage(listOf(message("a")), null, "current") }
        val support = CaseChatSupport(api, MutableStateFlow(true)) { reporter.ownerId }
        val revision = support.revision.value
        val chat = CaseChatController(api, reporter, backgroundScope, { support.revision.value == revision })
        support.attach(chat)
        chat.show(CaseChatAccess(assignment))
        runCurrent()
        chat.edit("DEMO pending draft")
        assertTrue(chat.state.value.messages.isNotEmpty())
        assertTrue(chat.state.value.draft.isNotEmpty())

        support.invalidate()
        assertTrue(chat.state.value.messages.isEmpty())
        assertEquals("", chat.state.value.draft)
        assertNull(chat.state.value.access)
        chat.show(CaseChatAccess(assignment))
        runCurrent()
        assertEquals(1, api.reads.size)
        support.detach(chat)
    }

    @Test
    fun reporterCanReadAndPageHistoryWithoutAnActiveAssignment() = runTest {
        val api = ChatApi(CaseChatAccess(null))
        api.read = { cursor, after ->
            when {
                cursor == "older" -> CaseMessagesPage(listOf(message("a")), null, "history-watermark")
                after == "fresh" -> CaseMessagesPage(listOf(message("c"), message("d")), null, "later")
                else -> CaseMessagesPage(listOf(message("c"), message("b")), "older", "fresh")
            }
        }
        val chat = CaseChatController(api, reporter, backgroundScope, { true })
        chat.show(CaseChatAccess(null))
        runCurrent()
        assertEquals(listOf("b", "c"), chat.state.value.ids)
        assertFalse(chat.state.value.canWrite)
        chat.edit("DEMO should stay empty")
        chat.send()
        assertEquals("", chat.state.value.draft)
        chat.loadOlder()
        runCurrent()
        assertEquals(listOf("a", "b", "c"), chat.state.value.ids)
        advanceTimeBy(4_999)
        assertEquals(2, api.reads.size)
        advanceTimeBy(1)
        runCurrent()
        assertEquals(listOf("a", "b", "c", "d"), chat.state.value.ids)
        assertEquals(listOf(null to null, "older" to null, null to "fresh"), api.reads)
        assertTrue(api.sends.isEmpty())
    }

    @Test
    fun ambiguousSendRetriesSameCommandOnlyOnExplicitAction() = runTest {
        val api = ChatApi(CaseChatAccess(assignment))
        api.write = { if (api.sends.size == 1) throw AuthApiError(503, "UNAVAILABLE", null) else message("a") }
        var nextId = 0
        val chat = CaseChatController(api, reporter, backgroundScope, { true }, newId = { "key-${++nextId}" })
        chat.show(CaseChatAccess(assignment))
        runCurrent()
        chat.edit("  DEMO message  ")
        chat.send()
        runCurrent()
        assertEquals(ChatSendIssue.Retry, chat.state.value.sendIssue)
        chat.edit("DEMO different text")
        chat.updateAvailability(foreground = false, checking = false, grant = null)
        advanceTimeBy(20_000)
        assertEquals(1, api.reads.size)
        assertFalse(chat.state.value.canWrite)
        chat.updateAvailability(foreground = true, checking = true, grant = null)
        assertEquals("  DEMO message  ", chat.state.value.draft)
        assertFalse(chat.state.value.canWrite)
        chat.updateAvailability(foreground = true, checking = false, grant = CaseChatAccess(assignment))
        runCurrent()
        assertEquals(1, api.sends.size)
        chat.retry()
        runCurrent()
        assertEquals(2, api.sends.size)
        assertSame(api.sends[0], api.sends[1])
        assertEquals("key-1", api.sends[1].clientMessageId)
        assertEquals("key-2", api.sends[1].requestKey)
        assertEquals(assignment, api.sends[1].assignmentId)
        assertEquals("DEMO message", api.sends[1].text)
        assertEquals(listOf("a"), chat.state.value.ids)
        assertEquals("", chat.state.value.draft)
    }

    @Test
    fun storedDraftRestoresAfterFreshAccessAndIsRemovedBeforeTransport() = runTest {
        val api = ChatApi(CaseChatAccess(assignment))
        val storage = ChatDraftTestStorage()
        val io = StandardTestDispatcher(testScheduler)
        val initialStore = MessageDraftStore(storage, backgroundScope, io = io)
        val first = CaseChatController(api, reporter, backgroundScope, { true }, drafts = initialStore)
        first.show(CaseChatAccess(assignment))
        runCurrent()
        first.edit("DEMO unsent message")
        first.clear()
        runCurrent()

        val reopenedStore = MessageDraftStore(storage, backgroundScope, io = io)
        val restored = CaseChatController(api, reporter, backgroundScope, { true }, drafts = reopenedStore)
        restored.show(CaseChatAccess(assignment))
        runCurrent()
        assertEquals("DEMO unsent message", restored.state.value.draft)
        assertTrue(api.sends.isEmpty())

        storage.failOnClear = true
        restored.send()
        runCurrent()
        assertEquals(ChatSendIssue.Retry, restored.state.value.sendIssue)
        assertTrue(api.sends.isEmpty())

        storage.failOnClear = false
        api.write = {
            assertNull(storage.value)
            throw AuthApiError(503, "UNAVAILABLE", null)
        }
        restored.retry()
        runCurrent()
        assertEquals(ChatSendIssue.Retry, restored.state.value.sendIssue)
        assertEquals(1, api.sends.size)
        restored.clear()

        val reopened = CaseChatController(api, reporter, backgroundScope, { true }, drafts = reopenedStore)
        reopened.show(CaseChatAccess(assignment))
        runCurrent()
        assertEquals("", reopened.state.value.draft)
        assertEquals(1, api.sends.size)
    }

    @Test
    fun messageDraftCannotCrossScopesAndExpires() = runTest {
        var now = Instant.parse("2026-11-26T09:00:00Z")
        val storage = ChatDraftTestStorage()
        val drafts = MessageDraftStore(storage, backgroundScope, { now }, StandardTestDispatcher(testScheduler))
        drafts.save(reporter, assignment, "DEMO unsent")
        assertNull(drafts.restore(reporter.copy(ownerId = "another owner"), assignment))
        assertNull(drafts.restore(reporter.copy(caseId = "another case"), assignment))
        assertNull(drafts.restore(reporter.copy(reporter = false), assignment))
        assertEquals("DEMO unsent", drafts.restore(reporter, assignment))
        assertNull(drafts.restore(reporter, replacement))
        assertNull(storage.value)

        drafts.save(reporter, assignment, "DEMO expiring")
        runCurrent()
        now += 30.minutes
        assertNull(drafts.restore(reporter, assignment))
        assertNull(storage.value)

        drafts.save(reporter, assignment, "DEMO sign out")
        drafts.retainOwner(null)
        runCurrent()
        assertNull(storage.value)
    }

    @Test
    fun readOnlyServiceRejectsSendButKeepsHistoryAndDraft() = runTest {
        val api = ChatApi(CaseChatAccess(assignment))
        api.read = { _, _ -> CaseMessagesPage(listOf(message("a")), null, "current") }
        api.write = { throw AuthApiError(403, "SERVICE_READ_ONLY", null) }
        var nextId = 0
        val chat = CaseChatController(api, reporter, backgroundScope, { true }, newId = { "key-${++nextId}" })
        chat.show(CaseChatAccess(assignment))
        runCurrent()
        chat.edit("DEMO message")
        chat.send()
        runCurrent()

        assertEquals(ChatSendIssue.Rejected, chat.state.value.sendIssue)
        assertEquals(listOf("a"), chat.state.value.ids)
        assertEquals("DEMO message", chat.state.value.draft)
        assertTrue(chat.state.value.canWrite)
        advanceTimeBy(5_000)
        runCurrent()
        chat.retry()
        runCurrent()
        assertEquals(2, api.reads.size)
        assertEquals(1, api.sends.size)

        api.write = { message("b") }
        chat.send()
        runCurrent()
        assertEquals(listOf("a", "b"), chat.state.value.ids)
        assertEquals("", chat.state.value.draft)
        assertEquals("key-4", api.sends.last().requestKey)
    }

    @Test
    fun moderationInvalidatesForwardCursorAndRefreshesVisibleHistoryWithinSameAssignment() = runTest {
        val grant = CaseChatAccess(assignment)
        val api = ChatApi(grant)
        val older = message("older").copy(sentAt = Instant.parse("2026-11-25T09:00:00Z"))
        val latest = message("latest")
        val refreshAfterHide = CompletableDeferred<Unit>()
        var revision = 1
        api.read = { cursor, after ->
            assertNull(cursor)
            val watermark = "revision-$revision"
            when {
                after == watermark -> CaseMessagesPage(emptyList(), null, watermark)
                after != null -> throw AuthApiError(400, "VALIDATION_FAILED", null)
                revision == 2 -> {
                    refreshAfterHide.await()
                    CaseMessagesPage(listOf(latest), null, watermark)
                }
                else -> CaseMessagesPage(listOf(latest, older), null, watermark)
            }
        }
        val chat = CaseChatController(api, reporter.copy(reporter = false), backgroundScope, { true })
        chat.show(grant)
        runCurrent()
        advanceTimeBy(5_000)
        runCurrent()
        assertEquals(listOf("older", "latest"), chat.state.value.ids)

        revision = 2
        advanceTimeBy(5_000)
        runCurrent()
        assertTrue(chat.state.value.messages.isEmpty())
        assertFalse(chat.state.value.loaded)
        refreshAfterHide.complete(Unit)
        runCurrent()
        assertEquals(listOf("latest"), chat.state.value.ids)

        revision = 3
        advanceTimeBy(5_000)
        runCurrent()
        assertEquals(listOf("older", "latest"), chat.state.value.ids)
        assertEquals(grant, chat.state.value.access)
        assertEquals(
            listOf<Pair<String?, String?>>(null to null, null to "revision-1", null to "revision-1", null to null, null to "revision-2", null to null),
            api.reads,
        )
    }

    @Test
    fun invalidatedReporterCursorResetsScopeAndDropsThePriorAssignmentRetry() = runTest {
        val api = ChatApi(CaseChatAccess(assignment))
        api.write = { throw AuthApiError(503, "UNAVAILABLE", null) }
        api.read = { _, after ->
            if (after == "old") throw AuthApiError(400, "VALIDATION_FAILED", null)
            if (api.access?.assignmentId == assignment) CaseMessagesPage(listOf(message("old")), "older", "old")
            else CaseMessagesPage(listOf(message("permitted"), message("new", replacement)), null, "new")
        }
        val chat = CaseChatController(api, reporter, backgroundScope, { true })
        chat.show(CaseChatAccess(assignment))
        runCurrent()
        chat.edit("DEMO pending")
        chat.send()
        runCurrent()
        api.access = CaseChatAccess(replacement)
        advanceTimeBy(5_000)
        runCurrent()
        assertEquals(listOf("new", "permitted"), chat.state.value.ids)
        assertEquals(CaseChatAccess(replacement), chat.state.value.access)
        assertFalse(chat.state.value.hasOlder)
        assertEquals("", chat.state.value.draft)
        assertNull(chat.state.value.sendIssue)
        chat.retry()
        runCurrent()
        assertEquals(1, api.sends.size)
        assertEquals(listOf<Pair<String?, String?>>(null to null, null to "old", null to null), api.reads)
    }

    @Test
    fun revokedAssigneeLosesPrivateStateAndCannotSendOrKeepPolling() = runTest {
        val api = ChatApi(CaseChatAccess(assignment))
        api.read = { _, _ -> CaseMessagesPage(listOf(message("a")), null, "current") }
        val chat = CaseChatController(api, reporter.copy(reporter = false), backgroundScope, { true })
        chat.show(CaseChatAccess(assignment))
        runCurrent()
        assertEquals(listOf("a"), chat.state.value.ids)
        chat.edit("DEMO old assignment")
        api.access = null
        chat.send()
        runCurrent()
        assertTrue(chat.state.value.denied)
        assertTrue(chat.state.value.messages.isEmpty())
        assertEquals("", chat.state.value.draft)
        assertTrue(api.sends.isEmpty())
        advanceTimeBy(40_000)
        assertEquals(1, api.reads.size)
    }

    @Test
    fun failedPollRemovesReceivedMessagesAndChecksFreshHistoryBeforeAnotherSend() = runTest {
        val grant = CaseChatAccess(assignment)
        val api = ChatApi(grant)
        var offline = false
        api.read = { _, _ ->
            if (offline) error("Offline")
            CaseMessagesPage(listOf(message("permitted")), null, "cursor")
        }
        val chat = CaseChatController(api, reporter, backgroundScope, { true })
        chat.show(grant)
        runCurrent()
        chat.edit("DEMO draft")
        offline = true
        advanceTimeBy(5_000)
        runCurrent()
        assertTrue(chat.state.value.messages.isEmpty())
        assertFalse(chat.state.value.canWrite)
        chat.send()
        assertTrue(api.sends.isEmpty())
        offline = false
        advanceTimeBy(10_000)
        runCurrent()
        assertEquals(null to null, api.reads.last())
        assertEquals("DEMO draft", chat.state.value.draft)
        assertTrue(chat.state.value.canWrite)
    }

    @Test
    fun pollingBacksOffAndDiscardsLateReadAfterScreenExit() = runTest {
        val api = ChatApi(CaseChatAccess(assignment))
        val latePage = CompletableDeferred<CaseMessagesPage>()
        api.read = { _, _ ->
            if (api.reads.size == 1) throw AuthApiError(429, "RATE_LIMITED", 13)
            withContext(NonCancellable) { latePage.await() }
        }
        val chat = CaseChatController(api, reporter, backgroundScope, { true })
        chat.show(CaseChatAccess(assignment))
        runCurrent()
        assertTrue(chat.state.value.loadFailed)
        advanceTimeBy(12_999)
        assertEquals(1, api.reads.size)
        advanceTimeBy(1)
        runCurrent()
        assertEquals(2, api.reads.size)
        chat.clear()
        latePage.complete(CaseMessagesPage(listOf(message("late")), null, "late"))
        runCurrent()
        assertEquals(CaseChatState(), chat.state.value)
        advanceTimeBy(40_000)
        assertEquals(2, api.reads.size)
    }
}

private const val assignment = "assignment-1"
private const val replacement = "assignment-2"
private val reporter = CaseChatTarget("owner", "case", reporter = true)
private val CaseChatState.ids: List<String> get() = messages.map(CaseMessage::id)

private fun message(id: String, assignmentId: String = assignment) =
    CaseMessage(id, "owner", assignmentId, "DEMO message", Instant.parse("2026-11-25T10:00:00Z"))

private class ChatDraftTestStorage : SecureSessionStore {
    var value: String? = null
    var failOnClear = false

    override fun read(): String? = value

    override fun write(value: String) {
        this.value = value
    }

    override fun clear() {
        check(!failOnClear)
        value = null
    }
}

private class ChatApi(var access: CaseChatAccess?) : CaseChatApi {
    val reads = mutableListOf<Pair<String?, String?>>()
    val sends = mutableListOf<CaseMessageCommand>()
    var read: suspend (String?, String?) -> CaseMessagesPage = { _, _ -> CaseMessagesPage(emptyList(), null, "empty") }
    var write: suspend (CaseMessageCommand) -> CaseMessage = { error("Unexpected send") }

    override suspend fun chatAccess(target: CaseChatTarget) = access

    override suspend fun messages(target: CaseChatTarget, cursor: String?, afterCursor: String?): CaseMessagesPage {
        reads += cursor to afterCursor
        return read(cursor, afterCursor)
    }

    override suspend fun sendMessage(target: CaseChatTarget, command: CaseMessageCommand): CaseMessage {
        sends += command
        return write(command)
    }
}
