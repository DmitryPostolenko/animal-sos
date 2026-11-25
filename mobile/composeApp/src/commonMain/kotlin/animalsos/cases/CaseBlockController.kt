package animalsos.cases

import animalsos.auth.AuthApiError
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch
import kotlin.uuid.Uuid

internal interface CaseBlockApi {
    suspend fun block(ownerId: String, targetId: String, key: String)
    suspend fun unblock(ownerId: String, targetId: String, key: String)
}

internal data class CaseBlockSource(val ownerId: String, val caseId: String, val reporter: Boolean)

internal data class CaseBlockCandidate(val source: CaseBlockSource, val userId: String)

internal enum class CaseBlockStatus {
    Blocking, Unblocking, RetryBlock, RetryUnblock, Blocked, Unblocked, Changed, BlockFailed, UnblockFailed;

    val working: Boolean get() = this == Blocking || this == Unblocking
    val retryable: Boolean get() = this == RetryBlock || this == RetryUnblock
}

internal data class CaseBlockState(val ownerId: String, val status: CaseBlockStatus)

// Keep the retry command and the latest undo target in memory for the current account.
internal class CaseBlockController(
    private val api: CaseBlockApi,
    private val scope: CoroutineScope,
    private val currentOwner: () -> String?,
    private val counterpart: (CaseBlockSource) -> String?,
    private val onAccessChanging: (ownerId: String, working: Boolean) -> Unit,
    private val newKey: () -> String = { Uuid.random().toString() },
) {
    private val mutableState = MutableStateFlow<CaseBlockState?>(null)
    val state = mutableState.asStateFlow()
    private var pending: Command? = null
    private var established: CaseBlockCandidate? = null
    private var job: Job? = null

    fun onSessionChanged(ownerId: String?) {
        if (state.value?.ownerId == ownerId) return
        job?.cancel()
        pending = null
        established = null
        mutableState.value = null
    }

    fun candidate(source: CaseBlockSource): CaseBlockCandidate? {
        if (source.ownerId != currentOwner() || pending != null) return null
        val userId = counterpart(source)?.takeIf { it != source.ownerId } ?: return null
        if (established?.source?.ownerId == source.ownerId && established?.userId == userId) return null
        return CaseBlockCandidate(source, userId)
    }

    fun block(candidate: CaseBlockCandidate) {
        if (this.candidate(candidate.source) != candidate) return
        execute(Command(candidate, newKey(), blocking = true))
    }

    fun unblock(ownerId: String) {
        val target = established?.takeIf { it.source.ownerId == ownerId } ?: return
        if (ownerId != currentOwner() || pending != null || state.value?.status != CaseBlockStatus.Blocked) return
        execute(Command(target, newKey(), blocking = false))
    }

    fun retry(ownerId: String) {
        val command = pending?.takeIf { it.target.source.ownerId == ownerId } ?: return
        if (ownerId != currentOwner() || state.value?.status?.retryable != true) return
        execute(command)
    }

    fun dismiss(ownerId: String) {
        if (ownerId != currentOwner() || state.value?.ownerId != ownerId || pending != null) return
        established = null
        mutableState.value = null
    }

    private fun execute(command: Command) {
        val ownerId = command.target.source.ownerId
        val targetId = command.target.userId
        val blocking = command.blocking
        pending = command
        mutableState.value = CaseBlockState(
            ownerId, if (blocking) CaseBlockStatus.Blocking else CaseBlockStatus.Unblocking,
        )
        onAccessChanging(ownerId, true)
        job = scope.launch {
            val status = try {
                if (blocking) api.block(ownerId, targetId, command.key)
                else api.unblock(ownerId, targetId, command.key)
                if (blocking) CaseBlockStatus.Blocked else CaseBlockStatus.Unblocked
            } catch (cancelled: CancellationException) {
                throw cancelled
            } catch (error: AuthApiError) {
                when {
                    error.status == 409 && error.code == "BLOCK_STATE_CHANGED" -> CaseBlockStatus.Changed
                    error.status == 409 && error.code == "REQUEST_IN_PROGRESS" -> command.retry
                    error.status == 429 || error.status >= 500 -> command.retry
                    else -> if (blocking) CaseBlockStatus.BlockFailed else CaseBlockStatus.UnblockFailed
                }
            } catch (_: Exception) {
                command.retry
            }
            currentCoroutineContext().ensureActive()
            if (ownerId != currentOwner() || pending !== command) return@launch
            if (!status.retryable) {
                pending = null
                established = command.target.takeIf { status == CaseBlockStatus.Blocked }
            }
            // Even a lost response may have ended the assignment. Get a fresh projection.
            onAccessChanging(ownerId, false)
            mutableState.value = CaseBlockState(ownerId, status)
        }
    }

    private class Command(val target: CaseBlockCandidate, val key: String, val blocking: Boolean) {
        val retry: CaseBlockStatus get() = if (blocking) CaseBlockStatus.RetryBlock else CaseBlockStatus.RetryUnblock
    }
}
