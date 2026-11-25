package animalsos.responder

import animalsos.auth.AuthApiError
import animalsos.cases.CaseAction
import animalsos.cases.CaseActionResult
import animalsos.cases.CaseBrowserPage
import animalsos.cases.CaseTimeline
import animalsos.cases.available
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch
import kotlin.uuid.Uuid

internal data class AssignmentUiState(
    val ownerId: String? = null,
    val list: AssignmentList? = null,
    val page: CaseBrowserPage<AssignmentEntry> = CaseBrowserPage(),
    val detail: AssignmentDetailState? = null,
)

internal data class AssignmentDetailState(
    val caseId: String,
    val view: AssignmentView? = null,
    val working: Boolean = false,
    val issue: ResponderIssue? = null,
    val recovering: Boolean = false,
    val canRetry: Boolean = false,
    val released: Boolean = false,
)

// Only the selected, freshly authorized detail contains participant fields.
internal class CaseAssignmentController(
    private val api: CaseAssignmentApi,
    private val scope: CoroutineScope,
    private val currentOwner: () -> String?,
    private val newKey: () -> String = { Uuid.random().toString() },
) {
    private val mutableState = MutableStateFlow(AssignmentUiState())
    val state = mutableState.asStateFlow()
    private val caseHistory = CaseTimeline(api, scope)
    val timeline = caseHistory.page
    private var actor = Actor(null)
    private var pending: Command? = null
    private var pageJob: Job? = null
    private var detailJob: Job? = null
    private var writeJob: Job? = null
    private var writing = false
    private var blockChanging = false
    private var inboxAllowsEligible: Boolean? = null

    fun onSessionChanged(ownerId: String?) {
        if (actor.id == ownerId) return
        clearReads()
        writeJob?.cancel()
        writing = false
        blockChanging = false
        inboxAllowsEligible = null
        pending = null
        actor = Actor(ownerId)
        mutableState.value = AssignmentUiState(ownerId)
    }

    fun show(ownerId: String, list: AssignmentList) {
        if (currentOwner() != ownerId) return
        onSessionChanged(ownerId)
        if (state.value.list == list) return
        clearReads()
        inboxAllowsEligible = null
        val detail = pending?.let { AssignmentDetailState(it.caseId, working = writing, recovering = !writing) }
        mutableState.value = AssignmentUiState(ownerId, list, detail = detail)
        onForeground()
    }

    fun hide(ownerId: String, list: AssignmentList) {
        if (state.value.ownerId != ownerId || state.value.list != list) return
        clearReads()
        inboxAllowsEligible = null
        mutableState.value = AssignmentUiState(ownerId)
    }

    fun openFromInbox(ownerId: String, caseId: String, allowEligible: Boolean) {
        if (currentOwner() != ownerId) return
        onSessionChanged(ownerId)
        val command = pending
        if (command != null && command.caseId != caseId) return
        clearReads()
        inboxAllowsEligible = allowEligible
        val list = AssignmentList.Accepted
        val detail = AssignmentDetailState(caseId, working = writing, recovering = command != null)
        mutableState.value = AssignmentUiState(ownerId, list, detail = detail)
        refreshDetail(ownerId, list)
    }

    fun onForeground() {
        val ownerId = state.value.ownerId ?: return
        val list = state.value.list ?: return
        val detail = state.value.detail
        if (detail != null) {
            refreshDetail(ownerId, list)
        } else {
            pageJob?.cancel()
            mutableState.value = state.value.copy(page = CaseBrowserPage())
            loadPage(ownerId, list)
        }
    }

    fun loadPage(ownerId: String, list: AssignmentList, append: Boolean = false) {
        val current = state.value
        if (!isVisible(ownerId, list) || current.detail != null || current.page.loading) return
        val cursor = if (append) current.page.nextCursor ?: return else null
        val previous = if (append) current.page else CaseBrowserPage()
        val requestActor = actor
        mutableState.value = current.copy(page = previous.copy(loading = true, failed = false))
        pageJob = scope.launch {
            val result = readResponder { api.assignments(ownerId, list, cursor) }
            if (!isVisible(ownerId, list, requestActor) || state.value.detail != null) return@launch
            val page = result.value
            mutableState.value = state.value.copy(page = if (page == null) {
                CaseBrowserPage(failed = true)
            } else {
                CaseBrowserPage(
                    items = (previous.items + page.items).distinctBy { it.id },
                    nextCursor = page.nextCursor,
                    loaded = true,
                )
            })
        }
    }

    fun open(ownerId: String, list: AssignmentList, caseId: String) {
        if (!isVisible(ownerId, list) || state.value.page.items.none { it.id == caseId }) return
        pageJob?.cancel()
        mutableState.value = state.value.copy(page = CaseBrowserPage(), detail = AssignmentDetailState(caseId))
        refreshDetail(ownerId, list)
    }

    fun close(ownerId: String, list: AssignmentList) {
        if (!isVisible(ownerId, list) || pending != null) return
        detailJob?.cancel()
        caseHistory.clear()
        inboxAllowsEligible = null
        mutableState.value = state.value.copy(detail = null)
        loadPage(ownerId, list)
    }

    fun refreshDetail(ownerId: String, list: AssignmentList) {
        val detail = state.value.detail ?: return
        if (!isVisible(ownerId, list) || writing) return
        checkGrant(ownerId, list, detail.caseId, issue = detail.issue.takeIf { pending != null })
    }

    fun blockCounterpart(ownerId: String, caseId: String): String? {
        val list = state.value.list ?: return null
        val current = state.value.detail ?: return null
        if (!isVisible(ownerId, list) || pending != null || current.working || current.caseId != caseId) return null
        return current.view?.participant?.reporterId
    }

    fun onBlockChanging(ownerId: String, working: Boolean) {
        if (!owns(ownerId, actor)) return
        blockChanging = working
        clearReads()
        writeJob?.cancel()
        writing = false
        val current = state.value
        mutableState.value = current.copy(
            page = CaseBrowserPage(),
            detail = current.detail?.let { AssignmentDetailState(it.caseId, working = true) },
        )
        if (!working) onForeground()
    }

    fun claim(ownerId: String, case: EligibleCase) {
        val list = AssignmentList.Active
        if (!isVisible(ownerId, list) || pending != null || state.value.detail != null) return
        pageJob?.cancel()
        mutableState.value = state.value.copy(page = CaseBrowserPage())
        execute(ownerId, Command(case.id, case.version, newKey()))
    }

    fun claimFromInbox(ownerId: String, case: EligibleCase) {
        val list = AssignmentList.Accepted
        val detail = state.value.detail ?: return
        if (inboxAllowsEligible != true || !isVisible(ownerId, list) || pending != null || detail.working) return
        if (detail.view?.eligible != case) return
        execute(ownerId, Command(case.id, case.version, newKey()))
    }

    fun release(ownerId: String, list: AssignmentList, reason: String) {
        val current = state.value.detail ?: return
        if (!isVisible(ownerId, list) || pending != null || current.working) return
        val version = current.view?.participant?.detail?.version ?: return
        val normalized = releaseReason(reason) ?: return
        execute(ownerId, Command(current.caseId, version, newKey(), normalized))
    }

    fun act(ownerId: String, list: AssignmentList, action: CaseAction) {
        val current = state.value.detail ?: return
        val detail = current.view?.participant?.detail ?: return
        val version = detail.version ?: return
        if (!isVisible(ownerId, list) || pending != null || current.working) return
        if (!action.available(detail.summary.status, reporter = false)) return
        execute(ownerId, Command(current.caseId, version, newKey(), lifecycle = action))
    }

    fun loadTimeline(ownerId: String, list: AssignmentList, append: Boolean = false) {
        val detail = state.value.detail ?: return
        val view = detail.view ?: return
        if (!isVisible(ownerId, list)) return
        caseHistory.load(detail.caseId, ownerId, privateView = view.participant != null, append = append) {
            showDetail(detail.copy(view = null, canRetry = false, issue = ResponderIssue.Forbidden))
        }
    }

    fun retry(ownerId: String, list: AssignmentList) {
        if (!isVisible(ownerId, list) || state.value.detail?.canRetry != true) return
        val command = pending ?: return
        execute(ownerId, command)
    }

    private fun execute(ownerId: String, command: Command) {
        val requestActor = actor
        val reason = command.reason
        val action = command.lifecycle
        detailJob?.cancel()
        pending = command
        writing = true
        showDetail(AssignmentDetailState(command.caseId, working = true))
        writeJob = scope.launch {
            val result = readResponder {
                val view = when {
                    action != null -> {
                        val result = api.mutate(ownerId, command.caseId, command.version, command.key, action, reporter = false)
                        (result as CaseActionResult.Assigned).view.also {
                            if (action is CaseAction.Complete) check(it.participant == null)
                        }
                    }
                    reason != null -> api.release(ownerId, command.caseId, command.version, command.key, reason).also {
                        check(it?.participant == null)
                    }
                    else -> api.claim(ownerId, command.caseId, command.version, command.key)
                }
                view.also { check(it == null || it.entry.id == command.caseId) }
            }
            if (!owns(ownerId, requestActor)) return@launch
            writing = false
            if (!result.retryable) pending = null
            val list = state.value.list ?: return@launch
            if (result.issue == null) {
                showDetail(AssignmentDetailState(command.caseId, view = result.value, released = reason != null))
            } else {
                checkGrant(ownerId, list, command.caseId, result.issue)
            }
        }
    }

    private fun checkGrant(ownerId: String, list: AssignmentList, caseId: String, issue: ResponderIssue?) {
        val requestActor = actor
        val command = pending?.takeIf { it.caseId == caseId }
        detailJob?.cancel()
        showDetail(AssignmentDetailState(caseId, working = true, issue = issue, recovering = command != null))
        detailJob = scope.launch {
            val result = readResponder {
                val view = api.assignment(ownerId, caseId)
                check(view.entry.id == caseId)
                val allowEligible = inboxAllowsEligible
                if (allowEligible != null && !view.supportsInbox(allowEligible)) throw AuthApiError(404, null, null)
                view
            }
            if (!isVisible(ownerId, list, requestActor) || state.value.detail?.caseId != caseId) return@launch
            // A fresh safe projection or a 404 can precede an authorized replay.
            val currentGrantKnown = result.issue == null || result.status == 404
            val losingGrant = command?.reason != null || command?.lifecycle is CaseAction.Complete
            val value = result.value?.takeUnless { losingGrant && it.participant != null }
            val denied = result.status == 401 || result.status == 403
            if (denied) pending = null
            showDetail(
                AssignmentDetailState(
                    caseId,
                    view = value,
                    issue = if (denied) result.issue else issue ?: result.issue,
                    recovering = pending != null,
                    canRetry = command != null && currentGrantKnown,
                ),
            )
        }
    }

    private fun clearReads() {
        pageJob?.cancel()
        detailJob?.cancel()
        caseHistory.clear()
    }

    private fun isVisible(ownerId: String, list: AssignmentList, requestActor: Actor = actor): Boolean =
        !blockChanging && owns(ownerId, requestActor) && state.value.list == list

    private fun owns(ownerId: String, requestActor: Actor): Boolean =
        actor === requestActor && actor.id == ownerId && currentOwner() == ownerId

    private fun showDetail(detail: AssignmentDetailState) {
        caseHistory.clear()
        mutableState.value = state.value.copy(detail = detail)
        val ownerId = state.value.ownerId ?: return
        val list = state.value.list ?: return
        if (detail.view != null) loadTimeline(ownerId, list)
    }

    private class Actor(val id: String?)
    private class Command(
        val caseId: String,
        val version: Long,
        val key: String,
        val reason: String? = null,
        val lifecycle: CaseAction? = null,
    )
}
