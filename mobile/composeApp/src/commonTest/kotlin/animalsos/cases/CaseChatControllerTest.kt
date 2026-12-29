package animalsos.cases

import animalsos.auth.AuthApiError
import animalsos.auth.SecureSessionStore
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.test.StandardTestDispatcher
import kotlinx.coroutines.test.TestScope
import kotlinx.coroutines.test.advanceTimeBy
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import kotlinx.coroutines.withContext
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNotNull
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
    fun holdDetectedBeforeSendKeepsReporterHistoryAndRequiresExplicitRetryAfterRestore() = runTest {
        val active = CaseChatAccess(assignment)
        val held = active.copy(assignmentOnHold = true)
        val api = ChatApi(active)
        api.read = { _, _ -> CaseMessagesPage(listOf(message("prior")), null, "current") }
        api.write = { message("sent") }
        val storage = ChatDraftTestStorage()
        var nextId = 0
        val chat = CaseChatController(api, reporter, backgroundScope, { true },
            newId = { key(++nextId) }, drafts = draftStore(storage))
        chat.show(active)
        runCurrent()
        chat.edit("DEMO pending")
        api.access = held
        chat.send()
        runCurrent()
        assertEquals(held, chat.state.value.access)
        assertFalse(chat.state.value.canWrite)
        assertEquals(listOf("prior"), chat.state.value.ids)
        assertNotNull(storage.value)

        chat.show(held)
        chat.retry()
        advanceTimeBy(15_001)
        runCurrent()
        assertFalse(chat.state.value.canWrite)
        assertTrue(api.sends.isEmpty())
        api.access = active
        chat.show(active)
        runCurrent()
        assertTrue(chat.state.value.canWrite)
        assertEquals(ChatSendIssue.Retry, chat.state.value.sendIssue)
        assertTrue(api.sends.isEmpty())
        chat.retry()
        runCurrent()
        assertEquals(key(1), api.sends.single().clientMessageId)
        assertEquals(key(2), api.sends.single().requestKey)
        assertNull(storage.value)
    }

    @Test
    fun heldDetailOverridesAnOlderChatGrantForTheSameAssignment() = runTest {
        val active = CaseChatAccess(assignment)
        val api = ChatApi(active)
        val chat = CaseChatController(api, reporter, backgroundScope, { true }, drafts = draftStore())
        chat.show(active)
        runCurrent()
        assertTrue(chat.state.value.canWrite)
        chat.show(active.copy(assignmentOnHold = true))
        assertFalse(chat.state.value.canWrite)
        runCurrent()
        assertTrue(chat.state.value.loaded)
        assertFalse(chat.state.value.canWrite)
        chat.edit("DEMO not sent")
        chat.send()
        runCurrent()
        assertTrue(api.sends.isEmpty())
    }

    @Test
    fun ambiguousSendRetriesSameCommandOnlyOnExplicitAction() = runTest {
        val api = ChatApi(CaseChatAccess(assignment))
        api.write = { if (api.sends.size == 1) throw AuthApiError(503, "UNAVAILABLE", null) else message("a") }
        var nextId = 0
        val chat = CaseChatController(api, reporter, backgroundScope, { true }, newId = { key(++nextId) }, drafts = draftStore())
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
        assertEquals(key(1), api.sends[1].clientMessageId)
        assertEquals(key(2), api.sends[1].requestKey)
        assertEquals(assignment, api.sends[1].assignmentId)
        assertEquals("DEMO message", api.sends[1].text)
        assertEquals(listOf("a"), chat.state.value.ids)
        assertEquals("", chat.state.value.draft)
    }

    @Test
    fun lostAcknowledgementRestoresFrozenCommandOnlyAfterFreshHistoryAndManualRetry() = runTest {
        val api = ChatApi(CaseChatAccess(assignment))
        val storage = ChatDraftTestStorage()
        fun reopen() = CaseChatController(api, reporter, backgroundScope, { true }, drafts = draftStore(storage))
        val first = reopen()
        first.show(CaseChatAccess(assignment))
        runCurrent()
        first.edit("  DEMO message  ")
        first.clear()
        runCurrent()

        val restored = reopen()
        restored.show(CaseChatAccess(assignment))
        runCurrent()
        assertTrue(restored.state.value.draft == "  DEMO message  ")
        assertTrue(api.sends.isEmpty())
        storage.failOnWrite = true
        restored.send()
        runCurrent()
        assertEquals(ChatSendIssue.Retry, restored.state.value.sendIssue)
        assertTrue(api.sends.isEmpty())

        storage.failOnWrite = false
        api.write = { command ->
            val frozen = assertNotNull(draftStore(storage).restore(reporter, assignment))
            assertTrue(frozen.matches(command))
            assertEquals("StoredMessageDraft", frozen.toString())
            throw AuthApiError(503, "UNAVAILABLE", null)
        }
        restored.retry()
        runCurrent()
        assertEquals(ChatSendIssue.Retry, restored.state.value.sendIssue)
        val original = api.sends.single()
        restored.clear()

        val history = CompletableDeferred<CaseMessagesPage>()
        api.read = { _, _ -> history.await() }
        val reopened = reopen()
        reopened.show(CaseChatAccess(assignment))
        runCurrent()
        assertTrue(reopened.state.value.draft.isEmpty())
        reopened.retry()
        runCurrent()
        assertEquals(1, api.sends.size)
        history.complete(CaseMessagesPage(listOf(message("a")), null, "fresh"))
        runCurrent()
        assertEquals(ChatSendIssue.Retry, reopened.state.value.sendIssue)
        assertTrue(reopened.state.value.draft == original.text)
        reopened.edit("DEMO changed")
        reopened.send()
        advanceTimeBy(15_001)
        runCurrent()
        assertEquals(1, api.sends.size)

        api.write = { message("a") }
        reopened.retry()
        reopened.retry()
        runCurrent()
        assertEquals(2, api.sends.size)
        assertEquals(original.clientMessageId, api.sends.last().clientMessageId)
        assertEquals(original.requestKey, api.sends.last().requestKey)
        assertEquals(original.assignmentId, api.sends.last().assignmentId)
        assertTrue(original.text == api.sends.last().text)
        assertEquals(listOf("a"), reopened.state.value.ids)
        assertTrue(reopened.state.value.draft.isEmpty())
        assertNull(reopened.state.value.sendIssue)
        assertNull(storage.value)
    }

    @Test
    fun cancelledSendSurvivesRestartButChangedAssignmentPreventsReplay() = runTest {
        val storage = ChatDraftTestStorage()
        val grant = CaseChatAccess(assignment)
        val api = ChatApi(grant)
        api.write = { CompletableDeferred<CaseMessage>().await() }
        val first = CaseChatController(api, reporter, backgroundScope, { true }, drafts = draftStore(storage))
        first.show(grant)
        runCurrent()
        first.edit("DEMO interrupted")
        first.send()
        runCurrent()
        assertTrue(first.state.value.sending)
        first.clear()
        runCurrent()

        var ownerVerified = false
        val restored = CaseChatController(api, reporter, backgroundScope, { ownerVerified }, drafts = draftStore(storage))
        restored.show(grant)
        runCurrent()
        assertTrue(restored.state.value.draft.isEmpty())
        ownerVerified = true
        restored.show(grant)
        runCurrent()
        assertEquals(ChatSendIssue.Retry, restored.state.value.sendIssue)
        api.access = CaseChatAccess(replacement)
        restored.retry()
        runCurrent()
        assertEquals(ChatSendIssue.Changed, restored.state.value.sendIssue)
        assertTrue(restored.state.value.draft.isEmpty())
        assertNull(storage.value)
        assertEquals(1, api.sends.size)
    }

    @Test
    fun unavailableHistoryHidesFrozenCommandAndRevocationErasesIt() = runTest {
        val storage = ChatDraftTestStorage()
        val target = reporter.copy(reporter = false)
        val frozen = command(1)
        assertEquals(PendingSave.Ready, draftStore(storage).protect(target, frozen, existingOnly = false))
        val grant = CaseChatAccess(assignment)
        val api = ChatApi(grant)
        api.read = { _, _ -> error("DEMO offline") }
        val restored = CaseChatController(api, target, backgroundScope, { true }, drafts = draftStore(storage))
        restored.show(grant)
        runCurrent()
        assertTrue(restored.state.value.loadFailed)
        assertTrue(restored.state.value.draft.isEmpty())
        assertNotNull(storage.value)
        api.access = null
        advanceTimeBy(10_001)
        runCurrent()
        assertTrue(restored.state.value.denied)
        restored.retry()
        runCurrent()
        assertNull(storage.value)
        assertTrue(api.sends.isEmpty())
    }

    @Test
    fun absentProtectedStorageCannotSendAnUntrackedCommand() = runTest {
        val grant = CaseChatAccess(assignment)
        val api = ChatApi(grant)
        val chat = CaseChatController(api, reporter, backgroundScope, { true })
        chat.show(grant)
        runCurrent()
        chat.edit("DEMO not protected")
        chat.send()
        runCurrent()
        assertTrue(api.sends.isEmpty())
        assertEquals(ChatSendIssue.Rejected, chat.state.value.sendIssue)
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
        assertTrue(drafts.restore(reporter, assignment)?.text == "DEMO unsent")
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
    fun editableDraftAndOtherCasesCannotEvictOrReplaceLivePendingCommands() = runTest {
        val storage = ChatDraftTestStorage()
        val drafts = draftStore(storage)
        val targets = (1..4).map { reporter.copy(caseId = "case-$it") }
        targets.forEachIndexed { index, target ->
            assertEquals(PendingSave.Ready, drafts.protect(target, command(index), existingOnly = false))
        }
        drafts.save(reporter, assignment, "DEMO separate draft")
        drafts.save(targets.first(), assignment, "DEMO stale edit")
        assertEquals(PendingSave.Rejected, drafts.protect(reporter, command(5), existingOnly = false))
        assertEquals(PendingSave.Rejected, drafts.protect(targets.first(), command(6), existingOnly = false))
        assertTrue(drafts.restore(reporter, assignment)?.text == "DEMO separate draft")

        val reopened = draftStore(storage)
        targets.forEachIndexed { index, target ->
            assertTrue(reopened.restore(target, assignment)?.matches(command(index)) == true)
            assertNull(reopened.restore(target.copy(ownerId = "other"), assignment))
            assertNull(reopened.restore(target.copy(reporter = false), assignment))
        }
        reopened.retainOwner("other")
        runCurrent()
        assertTrue(storage.value == null)
        assertEquals(PendingSave.Ready, reopened.protect(reporter, command(7), existingOnly = false))
        reopened.retainOwner(null)
        runCurrent()
        assertTrue(storage.value == null)
    }

    @Test
    fun legacyEditableDraftIsReadableButExpiredOrReplacedCommandsCannotBeRevived() = runTest {
        var now = Instant.parse("2026-11-26T09:00:00Z")
        val storage = ChatDraftTestStorage()
        storage.value = """{"owner":"owner","case":"case","reporter":true,"assignment":"$assignment","saved_at":"$now","text":"DEMO prior"}"""
        val drafts = MessageDraftStore(storage, backgroundScope, { now }, StandardTestDispatcher(testScheduler))
        val legacy = assertNotNull(drafts.restore(reporter, assignment))
        assertTrue(legacy.text == "DEMO prior")
        assertNull(legacy.command)

        val original = command(1)
        assertEquals(PendingSave.Ready, drafts.protect(reporter, original, existingOnly = false))
        now += 29.minutes
        assertEquals(PendingSave.Ready, drafts.protect(reporter, original, existingOnly = true))
        now += 1.minutes
        assertEquals(PendingSave.Rejected, drafts.protect(reporter, original, existingOnly = true))
        assertTrue(storage.value == null)

        val newer = command(2)
        assertEquals(PendingSave.Ready, drafts.protect(reporter, newer, existingOnly = false))
        drafts.resolve(reporter, original)
        assertTrue(drafts.restore(reporter, assignment)?.matches(newer) == true)
        assertNull(drafts.restore(reporter, replacement))
        assertTrue(storage.value == null)
    }

    @Test
    fun commandExpiringDuringGrantCheckCannotBeSentOrResaved() = runTest {
        val storage = ChatDraftTestStorage()
        var now = Instant.parse("2026-11-26T09:00:00Z")
        val drafts = MessageDraftStore(storage, backgroundScope, { now }, StandardTestDispatcher(testScheduler))
        val grant = CaseChatAccess(assignment)
        val api = ChatApi(grant)
        val chat = CaseChatController(api, reporter, backgroundScope, { true }, drafts = drafts)
        chat.show(grant)
        runCurrent()
        val current = CompletableDeferred<CaseChatAccess?>()
        api.checkAccess = { current.await() }
        chat.edit("DEMO expiring command")
        chat.send()
        runCurrent()
        assertNotNull(drafts.restore(reporter, assignment)?.command)
        now += 30.minutes
        current.complete(grant)
        runCurrent()
        chat.retry()
        runCurrent()
        assertTrue(api.sends.isEmpty())
        assertTrue(storage.value == null)
        assertTrue(chat.state.value.draft.isEmpty())
    }

    @Test
    fun terminalAssignmentConflictCannotBeRestoredEvenWhenDeletionFails() = runTest {
        val storage = ChatDraftTestStorage()
        val grant = CaseChatAccess(assignment)
        val api = ChatApi(grant)
        api.write = { throw AuthApiError(409, "CASE_ASSIGNMENT_CHANGED", null) }
        val chat = CaseChatController(api, reporter, backgroundScope, { true }, drafts = draftStore(storage))
        chat.show(grant)
        runCurrent()
        chat.edit("DEMO no longer assigned")
        storage.failOnClear = true
        chat.send()
        runCurrent()
        assertEquals(ChatSendIssue.Changed, chat.state.value.sendIssue)
        assertTrue(chat.state.value.draft.isEmpty())
        assertNull(draftStore(storage).restore(reporter, assignment))
        chat.retry()
        runCurrent()
        assertEquals(1, api.sends.size)
    }

    @Test
    fun readOnlyServiceRejectsSendButKeepsHistoryAndDraft() = runTest {
        val api = ChatApi(CaseChatAccess(assignment))
        api.read = { _, _ -> CaseMessagesPage(listOf(message("a")), null, "current") }
        api.write = { throw AuthApiError(403, "SERVICE_READ_ONLY", null) }
        var nextId = 0
        val storage = ChatDraftTestStorage()
        val chat = CaseChatController(api, reporter, backgroundScope, { true }, newId = { key(++nextId) }, drafts = draftStore(storage))
        chat.show(CaseChatAccess(assignment))
        runCurrent()
        chat.edit("DEMO message")
        chat.send()
        runCurrent()

        assertEquals(ChatSendIssue.Rejected, chat.state.value.sendIssue)
        assertNull(storage.value)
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
        assertEquals(key(4), api.sends.last().requestKey)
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
        val chat = CaseChatController(api, reporter, backgroundScope, { true }, drafts = draftStore())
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
        val chat = CaseChatController(api, reporter.copy(reporter = false), backgroundScope, { true }, drafts = draftStore())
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

private fun key(index: Int) = "00000000-0000-4000-8000-" + index.toString().padStart(12, '0')
private fun command(index: Int) = CaseMessageCommand(assignment, key(index), key(100 + index), "DEMO message")
private fun TestScope.draftStore(storage: ChatDraftTestStorage = ChatDraftTestStorage()) =
    MessageDraftStore(storage, backgroundScope, io = StandardTestDispatcher(testScheduler))

private fun message(id: String, assignmentId: String = assignment) =
    CaseMessage(id, "owner", assignmentId, "DEMO message", Instant.parse("2026-11-25T10:00:00Z"))

private class ChatDraftTestStorage : SecureSessionStore {
    var value: String? = null
    var failOnWrite = false
    var failOnClear = false

    override fun read(): String? = value

    override fun write(value: String) {
        check(!failOnWrite)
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

    var checkAccess: suspend () -> CaseChatAccess? = { access }

    override suspend fun chatAccess(target: CaseChatTarget) = checkAccess()

    override suspend fun messages(target: CaseChatTarget, cursor: String?, afterCursor: String?): CaseMessagesPage {
        reads += cursor to afterCursor
        return read(cursor, afterCursor)
    }

    override suspend fun sendMessage(target: CaseChatTarget, command: CaseMessageCommand): CaseMessage {
        sends += command
        return write(command)
    }
}
