package animalsos.cases

import animalsos.auth.AuthApiError
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.delay
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import kotlin.time.Duration
import kotlin.time.Duration.Companion.seconds
import kotlin.uuid.Uuid

internal data class CaseChatState(
    val messages: List<CaseMessage> = emptyList(),
    val draft: String = "",
    val access: CaseChatAccess? = null,
    val loaded: Boolean = false,
    val denied: Boolean = false,
    val loadFailed: Boolean = false,
    val hasOlder: Boolean = false,
    val loadingOlder: Boolean = false,
    val historyFailed: Boolean = false,
    val sending: Boolean = false,
    val sendIssue: ChatSendIssue? = null,
) {
    val canWrite: Boolean get() = loaded && !loadFailed && access?.assignmentId != null && !access.assignmentOnHold

    override fun toString(): String = "CaseChatState"
}

internal enum class ChatSendIssue { Retry, Changed, Rejected }

// The detail screen owns this controller and all of its private state.
internal class CaseChatController(
    private val api: CaseChatApi,
    private val target: CaseChatTarget,
    private val scope: CoroutineScope,
    private val isCurrent: () -> Boolean,
    private val pollInterval: Duration = 5.seconds,
    private val newId: () -> String = { Uuid.random().toString() },
    private val drafts: MessageDraftStore? = null,
) {
    init {
        require(pollInterval.isPositive() && pollInterval.isFinite())
    }

    private val mutableState = MutableStateFlow(CaseChatState())
    val state = mutableState.asStateFlow()
    private var projection: CaseChatAccess? = null
    private var access: CaseChatAccess? = null
    private var historyCursor: String? = null
    private var afterCursor: String? = null
    private var pending: CaseMessageCommand? = null
    private var pendingStored = false
    private var restoredAssignment: String? = null
    private var pollJob: Job? = null
    private var historyJob: Job? = null
    private var writeJob: Job? = null

    fun updateAvailability(foreground: Boolean, checking: Boolean, grant: CaseChatAccess?) {
        when {
            !foreground || checking -> pause()
            grant == null -> {
                drafts?.discard(target)
                clear()
            }
            else -> show(grant)
        }
    }

    fun show(value: CaseChatAccess) {
        if (!isCurrent()) return
        if (projection != value) {
            projection = value
            if (state.value.denied || (access != null && access?.assignmentId != value.assignmentId)) {
                pollJob?.cancel()
                drafts?.discard(target)
                resetScope()
            } else if (access != null && access != value) {
                // A hold changes contact availability, not the owner of the protected draft.
                pause()
            }
        }
        if (pollJob?.isActive != true && !state.value.denied) {
            pollJob = scope.launch { poll() }
        }
    }

    fun pause() {
        pollJob?.cancel()
        historyJob?.cancel()
        writeJob?.cancel()
        afterCursor = null
        historyCursor = null
        update {
            it.copy(
                messages = emptyList(), access = null, loaded = false, hasOlder = false,
                loadingOlder = false, sending = false,
                sendIssue = if (pending != null) ChatSendIssue.Retry else it.sendIssue,
            )
        }
    }

    fun clear() {
        pollJob?.cancel()
        projection = null
        resetScope()
    }

    fun edit(text: String) {
        val current = state.value
        if (!isCurrent() || !current.canWrite || pending != null || messageLength(text) > CaseMessageLimit) return
        val assignmentId = current.access?.assignmentId ?: return
        drafts?.save(target, assignmentId, text)
        update { it.copy(draft = text, sendIssue = null) }
    }

    fun send() {
        val current = state.value
        if (!isCurrent() || !current.canWrite || pending != null) return
        val assignmentId = current.access?.assignmentId ?: return
        val text = messageText(current.draft) ?: return
        val command = CaseMessageCommand(assignmentId, newId(), newId(), text)
        pending = command
        pendingStored = false
        write(command)
    }

    fun retry() {
        val current = state.value
        val command = pending ?: return
        if (isCurrent() && current.canWrite && !current.sending && current.access?.assignmentId == command.assignmentId) {
            write(command)
        }
    }

    fun loadOlder() {
        val cursor = historyCursor ?: return
        if (!isCurrent() || !state.value.loaded || state.value.loadFailed || state.value.loadingOlder) return
        update { it.copy(loadingOlder = true, historyFailed = false) }
        historyJob = scope.launch {
            try {
                val page = api.messages(target, cursor = cursor)
                if (!canApply()) return@launch
                if (!matchesScope(page)) {
                    restartScope()
                    return@launch
                }
                historyCursor = page.nextCursor
                update { it.copy(messages = merge(it.messages, page.items), hasOlder = historyCursor != null, loadingOlder = false) }
            } catch (cancelled: CancellationException) {
                throw cancelled
            } catch (error: Exception) {
                if (!canApply()) return@launch
                when {
                    error.isDenied() -> revoke()
                    error.isCursorError() -> restartScope()
                    else -> update { it.copy(loadingOlder = false, historyFailed = true) }
                }
            }
        }
    }

    private suspend fun poll() {
        var untilGrantCheck = Duration.ZERO
        var wait = pollInterval
        while (currentCoroutineContext().isActive && isCurrent()) {
            val cursor = afterCursor
            try {
                if (untilGrantCheck <= Duration.ZERO) {
                    val grant = api.chatAccess(target)
                    if (!canApply()) return
                    if (!accept(grant)) return
                    untilGrantCheck = 15.seconds
                }
                val watermark = afterCursor
                val page = api.messages(target, afterCursor = watermark)
                if (!canApply()) return
                if (!matchesScope(page)) {
                    resetScope()
                    untilGrantCheck = Duration.ZERO
                } else {
                    val assignmentId = access?.takeUnless { it.assignmentOnHold }?.assignmentId
                    val restoredDraft = if (assignmentId != null && restoredAssignment != assignmentId && pending == null) {
                        val stored = drafts?.restore(target, assignmentId)
                        if (!canApply() || access?.assignmentId != assignmentId) return
                        restoredAssignment = assignmentId
                        stored
                    } else null
                    restoredDraft?.command?.let {
                        pending = it
                        pendingStored = true
                    }
                    afterCursor = page.afterCursor
                    if (watermark == null) historyCursor = page.nextCursor
                    update {
                        it.copy(
                            messages = merge(it.messages, page.items), access = access, loaded = true,
                            loadFailed = false, hasOlder = historyCursor != null,
                            draft = restoredDraft?.text ?: it.draft,
                            sendIssue = if (restoredDraft?.command != null) ChatSendIssue.Retry else it.sendIssue,
                        )
                    }
                }
                wait = pollInterval
            } catch (cancelled: CancellationException) {
                throw cancelled
            } catch (error: Exception) {
                if (!canApply()) return
                if (error.isDenied()) {
                    revoke()
                    return
                }
                untilGrantCheck = Duration.ZERO
                if (cursor != null && error.isCursorError()) {
                    resetScope()
                    continue
                }
                // Received messages require a current grant. Start from a fresh page on recovery.
                historyJob?.cancel()
                historyCursor = null
                afterCursor = null
                update {
                    it.copy(messages = emptyList(), loaded = false, access = null, loadFailed = true,
                        hasOlder = false, loadingOlder = false)
                }
                val retryAfter = (error as? AuthApiError)?.retryAfterSeconds?.seconds ?: Duration.ZERO
                wait = maxOf(minOf(wait * 2, maxOf(pollInterval, 60.seconds)), retryAfter)
            }
            delay(wait)
            untilGrantCheck -= wait
        }
    }

    private suspend fun ensureProtected(command: CaseMessageCommand): Boolean {
        if (!canApply() || pending !== command) return false
        val saved = drafts?.protect(target, command, existingOnly = pendingStored) ?: PendingSave.Rejected
        if (!canApply() || pending !== command) return false
        when (saved) {
            PendingSave.Ready -> pendingStored = true
            PendingSave.Retry -> update { it.copy(sending = false, sendIssue = ChatSendIssue.Retry) }
            PendingSave.Rejected -> {
                pending = null
                update { it.copy(draft = if (pendingStored) "" else it.draft, sending = false, sendIssue = ChatSendIssue.Rejected) }
            }
        }
        return saved == PendingSave.Ready
    }

    private fun write(command: CaseMessageCommand) {
        update { it.copy(sending = true, sendIssue = null) }
        writeJob = scope.launch {
            try {
                if (!ensureProtected(command)) return@launch
                val grant = api.chatAccess(target)
                if (!canApply()) return@launch
                if (grant == null) {
                    revoke()
                    return@launch
                }
                if (grant.assignmentId != command.assignmentId || access?.assignmentId != command.assignmentId) {
                    drafts?.discard(target)
                    restartScope(ChatSendIssue.Changed)
                    return@launch
                }
                if (grant.assignmentOnHold) {
                    access = grant
                    update { it.copy(access = grant, sending = false, sendIssue = ChatSendIssue.Retry) }
                    return@launch
                }
                // The grant lookup may outlive the saved command or a session change.
                if (!ensureProtected(command)) return@launch
                if (!state.value.canWrite) {
                    update { it.copy(sending = false, sendIssue = ChatSendIssue.Retry) }
                    return@launch
                }
                val message = api.sendMessage(target, command)
                drafts?.resolve(target, command)
                if (!canApply()) return@launch
                pending = null
                update {
                    it.copy(messages = merge(it.messages, listOf(message)), draft = "", sending = false)
                }
            } catch (cancelled: CancellationException) {
                throw cancelled
            } catch (error: Exception) {
                val retry = error !is AuthApiError || error.status == 429 || error.status >= 500 ||
                    error.code == "REQUEST_IN_PROGRESS"
                if (!retry) drafts?.resolve(target, command)
                if (!canApply()) return@launch
                when {
                    error is AuthApiError && error.isDenied() && error.code != "SERVICE_READ_ONLY" -> revoke()
                    error is AuthApiError && error.code == "CASE_ASSIGNMENT_CHANGED" -> restartScope(ChatSendIssue.Changed)
                    else -> {
                        if (!retry) pending = null
                        update {
                            it.copy(sending = false, sendIssue = if (retry) ChatSendIssue.Retry else ChatSendIssue.Rejected)
                        }
                    }
                }
            }
        }
    }

    private fun accept(grant: CaseChatAccess?): Boolean {
        if (grant == null || (!target.reporter && grant.assignmentId == null)) {
            revoke()
            return false
        }
        if (access != null && access?.assignmentId != grant.assignmentId) {
            drafts?.discard(target)
            resetScope()
        } else if (access == null && grant.assignmentId == null) {
            drafts?.discard(target)
        }
        val held = projection?.takeIf { it.assignmentOnHold && it.assignmentId == grant.assignmentId }
        access = held ?: grant
        if (access?.assignmentOnHold == true) update { it.copy(access = access) }
        return true
    }

    private fun matchesScope(page: CaseMessagesPage): Boolean =
        target.reporter || page.items.all { it.assignmentId == access?.assignmentId }

    private fun restartScope(issue: ChatSendIssue? = null) {
        pollJob?.cancel()
        resetScope(issue)
        projection?.let(::show)
    }

    private fun revoke() {
        pollJob?.cancel()
        drafts?.discard(target)
        resetScope()
        update { it.copy(denied = true) }
    }

    private fun resetScope(issue: ChatSendIssue? = null) {
        historyJob?.cancel()
        writeJob?.cancel()
        access = null
        historyCursor = null
        afterCursor = null
        pending = null
        pendingStored = false
        restoredAssignment = null
        mutableState.value = CaseChatState(sendIssue = issue)
    }

    private suspend fun canApply(): Boolean {
        currentCoroutineContext().ensureActive()
        return isCurrent()
    }

    private fun update(transform: (CaseChatState) -> CaseChatState) {
        mutableState.value = transform(state.value)
    }
}

private fun Exception.isDenied(): Boolean = this is AuthApiError && status in setOf(401, 403, 404)

private fun Exception.isCursorError(): Boolean = this is AuthApiError && status == 400 && code == "VALIDATION_FAILED"

private fun merge(current: List<CaseMessage>, incoming: List<CaseMessage>): List<CaseMessage> =
    (current + incoming).distinctBy { it.id }.sortedWith(compareBy({ it.sentAt }, { it.id }))
