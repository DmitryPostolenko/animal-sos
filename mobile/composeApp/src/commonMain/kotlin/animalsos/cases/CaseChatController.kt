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
    val canWrite: Boolean get() = loaded && !loadFailed && access?.assignmentId != null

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
    private var pollJob: Job? = null
    private var historyJob: Job? = null
    private var writeJob: Job? = null

    fun show(value: CaseChatAccess) {
        if (!isCurrent()) return
        if (projection != value) {
            projection = value
            if (state.value.denied || (access != null && access != value)) {
                pollJob?.cancel()
                resetScope()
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
        update {
            it.copy(
                access = null, loaded = false, loadingOlder = false, sending = false,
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
        if (!isCurrent() || !state.value.canWrite || pending != null || messageLength(text) > CaseMessageLimit) return
        update { it.copy(draft = text, sendIssue = null) }
    }

    fun send() {
        val current = state.value
        if (!isCurrent() || !current.canWrite || pending != null) return
        val assignmentId = current.access?.assignmentId ?: return
        val text = messageText(current.draft) ?: return
        val command = CaseMessageCommand(assignmentId, newId(), newId(), text)
        pending = command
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
        if (!isCurrent() || !state.value.loaded || state.value.loadingOlder) return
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
                    afterCursor = page.afterCursor
                    if (watermark == null) historyCursor = page.nextCursor
                    update {
                        it.copy(
                            messages = merge(it.messages, page.items), access = access, loaded = true,
                            loadFailed = false, hasOlder = historyCursor != null,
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
                update { it.copy(loadFailed = true) }
                val retryAfter = (error as? AuthApiError)?.retryAfterSeconds?.seconds ?: Duration.ZERO
                wait = maxOf(minOf(wait * 2, maxOf(pollInterval, 60.seconds)), retryAfter)
            }
            delay(wait)
            untilGrantCheck -= wait
        }
    }

    private fun write(command: CaseMessageCommand) {
        update { it.copy(sending = true, sendIssue = null) }
        writeJob = scope.launch {
            try {
                val grant = api.chatAccess(target)
                if (!canApply()) return@launch
                if (grant == null) {
                    revoke()
                    return@launch
                }
                if (grant.assignmentId != command.assignmentId) {
                    restartScope(ChatSendIssue.Changed)
                    return@launch
                }
                val message = api.sendMessage(target, command)
                if (!canApply()) return@launch
                pending = null
                update {
                    it.copy(messages = merge(it.messages, listOf(message)), draft = "", sending = false)
                }
            } catch (cancelled: CancellationException) {
                throw cancelled
            } catch (error: Exception) {
                if (!canApply()) return@launch
                when {
                    error is AuthApiError && error.isDenied() && error.code != "SERVICE_READ_ONLY" -> revoke()
                    error is AuthApiError && error.code == "CASE_ASSIGNMENT_CHANGED" -> restartScope(ChatSendIssue.Changed)
                    else -> {
                        val retry = error !is AuthApiError || error.status == 429 || error.status >= 500 ||
                            error.code == "REQUEST_IN_PROGRESS"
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
        if (access != null && access != grant) resetScope()
        access = grant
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
