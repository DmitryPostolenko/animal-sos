package animalsos.responder

import animalsos.auth.AuthApiError
import animalsos.cases.CaseBrowserPage
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch
import kotlin.uuid.Uuid

internal enum class ResponderIssue {
    Unauthorized,
    Forbidden,
    Invalid,
    Conflict,
    Unavailable,
}

internal data class ResponderUiState(
    val ownerId: String? = null,
    val profile: ResponderProfile? = null,
    val loading: Boolean = false,
    val profileIssue: ResponderIssue? = null,
    val saving: Boolean = false,
    val writeIssue: ResponderIssue? = null,
    val retryWrite: Boolean = false,
    val cases: CaseBrowserPage<EligibleCase> = CaseBrowserPage(),
    val casesIssue: ResponderIssue? = null,
)

// Actions run on the same UI dispatcher as scope. Private data and retry commands stay in memory.
internal class ResponderController(
    private val api: ResponderApi,
    private val scope: CoroutineScope,
    private val currentOwner: () -> String?,
    private val newKey: () -> String = { Uuid.random().toString() },
) {
    private val mutableState = MutableStateFlow(ResponderUiState())
    val state = mutableState.asStateFlow()
    private var session = Session(null)
    private var visible = false
    private var profileJob: Job? = null
    private var casesJob: Job? = null
    private var writeJob: Job? = null
    private var pending: Write? = null
    private var blockChanging = false

    fun onSessionChanged(ownerId: String?) {
        if (session.ownerId == ownerId) return
        profileJob?.cancel()
        casesJob?.cancel()
        writeJob?.cancel()
        pending = null
        blockChanging = false
        visible = false
        session = Session(ownerId)
        mutableState.value = ResponderUiState(ownerId)
    }

    fun show(ownerId: String) {
        if (currentOwner() != ownerId) return
        onSessionChanged(ownerId)
        visible = true
        refresh(ownerId)
    }

    fun hide(ownerId: String) {
        if (session.ownerId != ownerId) return
        visible = false
        clearCases()
    }

    fun onForeground() {
        val ownerId = session.ownerId ?: return
        if (visible) refresh(ownerId)
    }

    fun refresh(ownerId: String) {
        val current = state.value
        if (!visible || !owns(ownerId) || current.loading || current.saving) return
        val actor = session
        clearCases()
        setState {
            copy(loading = true, profileIssue = null, writeIssue = writeIssue.takeIf { pending != null })
        }
        profileJob = scope.launch {
            val result = readResponder { api.profile(ownerId).also { check(it.ownerId == ownerId) } }
            if (!owns(ownerId, actor)) return@launch
            setState { copy(profile = result.value, loading = false, profileIssue = result.issue) }
            loadCases(ownerId)
        }
    }

    fun apply(ownerId: String, application: ResponderApplication) {
        if (!canWrite(ownerId) || state.value.profile?.status?.mayApply != true) return
        val key = newKey()
        execute(ownerId, Write { api.apply(ownerId, key, application) })
    }

    fun update(ownerId: String, changes: ResponderProfilePatch) {
        val profile = state.value.profile ?: return
        if (!canWrite(ownerId) || (!profile.status.mayUpdate && (!profile.ordinaryAccess || changes.area != null))) return
        val key = newKey()
        execute(ownerId, Write { api.update(ownerId, key, changes) })
    }

    fun retry(ownerId: String) {
        if (!visible || !owns(ownerId) || state.value.saving || state.value.loading) return
        val command = pending ?: return
        execute(ownerId, command)
    }

    fun loadCases(ownerId: String, append: Boolean = false) {
        val current = state.value
        if (blockChanging || !visible || !owns(ownerId) || current.loading || current.saving || pending != null ||
            current.profile?.mayLoadCases != true || current.cases.loading
        ) return
        val cursor = if (append) current.cases.nextCursor ?: return else null
        val actor = session
        val previous = if (append) current.cases else CaseBrowserPage()
        setState { copy(cases = previous.copy(loading = true, failed = false), casesIssue = null) }
        casesJob = scope.launch {
            val result = readResponder { api.eligibleCases(ownerId, cursor) }
            if (!visible || !owns(ownerId, actor)) return@launch
            val page = result.value
            val next: CaseBrowserPage<EligibleCase> = if (page != null) {
                CaseBrowserPage(
                    items = (previous.items + page.items).distinctBy { it.id },
                    nextCursor = page.nextCursor,
                    loaded = true,
                )
            } else {
                // A failed access check invalidates previously displayed recommendations.
                CaseBrowserPage(failed = true)
            }
            setState { copy(cases = next, casesIssue = result.issue) }
        }
    }

    fun onBlockChanging(ownerId: String, working: Boolean) {
        if (!owns(ownerId)) return
        blockChanging = working
        clearCases()
        if (!working) loadCases(ownerId)
    }

    private fun execute(ownerId: String, command: Write) {
        val actor = session
        pending = command
        clearCases()
        setState { copy(saving = true, writeIssue = null, retryWrite = false) }
        writeJob = scope.launch {
            val result = readResponder { command.send().also { check(it.ownerId == ownerId) } }
            if (!owns(ownerId, actor)) return@launch
            if (!result.retryable) pending = null
            setState {
                copy(
                    profile = result.value ?: profile.takeUnless { result.issue == ResponderIssue.Unauthorized },
                    saving = false,
                    writeIssue = result.issue,
                    retryWrite = result.retryable,
                )
            }
            if (result.value != null || result.issue == ResponderIssue.Invalid) loadCases(ownerId)
        }
    }

    fun canClaim(ownerId: String, case: EligibleCase): Boolean {
        val current = state.value
        return visible && owns(ownerId) && !current.loading && !current.saving && !current.cases.loading &&
            pending == null && current.profile?.mayLoadCases == true && case in current.cases.items
    }

    private fun canWrite(ownerId: String): Boolean {
        val current = state.value
        return visible && owns(ownerId) && !current.loading && !current.saving && pending == null &&
            current.writeIssue != ResponderIssue.Conflict
    }

    private fun owns(ownerId: String, actor: Session = session): Boolean =
        session === actor && actor.ownerId == ownerId && currentOwner() == ownerId

    private fun clearCases() {
        casesJob?.cancel()
        setState { copy(cases = CaseBrowserPage(), casesIssue = null) }
    }

    private fun setState(change: ResponderUiState.() -> ResponderUiState) {
        mutableState.value = state.value.change()
    }

    private class Session(val ownerId: String?)
    private class Write(val send: suspend () -> ResponderProfile)
}

internal class ResponderResult<T>(
    val value: T? = null,
    val issue: ResponderIssue? = null,
    val retryable: Boolean = false,
    val status: Int? = null,
)

internal suspend fun <T> readResponder(request: suspend () -> T): ResponderResult<T> {
    val result: ResponderResult<T> = try {
        ResponderResult(value = request())
    } catch (cancelled: CancellationException) {
        throw cancelled
    } catch (error: AuthApiError) {
        val issue = when (error.status) {
            401 -> ResponderIssue.Unauthorized
            403, 404 -> ResponderIssue.Forbidden
            400, 422, 428 -> ResponderIssue.Invalid
            409 -> if (error.code == "REQUEST_IN_PROGRESS") ResponderIssue.Unavailable else ResponderIssue.Conflict
            else -> ResponderIssue.Unavailable
        }
        ResponderResult(issue = issue, retryable = issue == ResponderIssue.Unavailable, status = error.status)
    } catch (_: Exception) {
        ResponderResult(issue = ResponderIssue.Unavailable, retryable = true)
    }
    currentCoroutineContext().ensureActive()
    return result
}
