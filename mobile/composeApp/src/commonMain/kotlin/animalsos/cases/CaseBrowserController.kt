package animalsos.cases

import animalsos.responder.ResponderIssue
import animalsos.responder.readResponder
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch
import kotlin.uuid.Uuid

internal data class CaseBrowserPage<T>(
    val items: List<T> = emptyList(),
    val nextCursor: String? = null,
    val loading: Boolean = false,
    val failed: Boolean = false,
    val loaded: Boolean = false,
    val contextId: String? = null,
)

internal data class CaseBrowserDetail<T>(
    val id: String,
    val value: T? = null,
    val failed: Boolean = false,
    val ownerId: String? = null,
    val working: Boolean = false,
    val issue: ResponderIssue? = null,
    val recovering: Boolean = false,
    val canRetry: Boolean = false,
    val receipt: CaseReviewReceipt? = null,
)

// Call actions on the same UI dispatcher as scope. The case collections live in memory.
internal class CaseBrowserController(
    private val api: CaseApi,
    private val scope: CoroutineScope,
    private val newKey: () -> String = { Uuid.random().toString() },
) {
    private val nearbyPages = PageLoader<CaseSummary>(scope)
    private val reportedPages = PageLoader<CaseSummary>(scope)
    private val regionPages = PageLoader<ServiceRegion>(scope)
    private val contactPages = PageLoader<RegionalContact>(scope)
    private val ownerContactPages = PageLoader<RegionalContact>(scope)

    val nearby = nearbyPages.state
    val reported = reportedPages.state
    val regions = regionPages.state
    val contacts = contactPages.state
    val ownerContacts = ownerContactPages.state

    private val mutableOwnerId = MutableStateFlow<String?>(null)
    val ownerId = mutableOwnerId.asStateFlow()
    private val mutableContactRegionId = MutableStateFlow<String?>(null)
    val contactRegionId = mutableContactRegionId.asStateFlow()

    private val mutablePublicCase = MutableStateFlow<CaseBrowserDetail<CaseSummary>?>(null)
    val publicCase = mutablePublicCase.asStateFlow()
    private val mutableOwnerCase = MutableStateFlow<CaseBrowserDetail<CaseDetail>?>(null)
    val ownerCase = mutableOwnerCase.asStateFlow()
    private val publicHistory = CaseTimeline(api, scope)
    val publicTimeline = publicHistory.page
    private val ownerHistory = CaseTimeline(api, scope)
    val ownerTimeline = ownerHistory.page
    private var publicCaseRequest: Job? = null
    private var ownerCaseRequest: Job? = null
    private var ownerWriteRequest: Job? = null
    private var pendingOwnerAction: OwnerAction? = null
    private var ownerWriting = false
    private var blockChanging = false

    fun onSessionChanged(ownerId: String?) {
        if (mutableOwnerId.value == ownerId) return
        ownerCaseRequest?.cancel()
        ownerCaseRequest = null
        ownerWriteRequest?.cancel()
        ownerWriteRequest = null
        ownerHistory.clear()
        pendingOwnerAction = null
        ownerWriting = false
        blockChanging = false
        showOwnerCase(null)
        reportedPages.reset()
        mutableOwnerId.value = ownerId
    }

    fun loadNearby(append: Boolean = false) {
        if (!append) clearPublicCase()
        nearbyPages.load(append) { cursor ->
            val page = api.nearby(cursor = cursor)
            page.items to page.nextCursor
        }
    }

    fun loadReported(ownerId: String, append: Boolean = false) {
        if (ownerId != this.ownerId.value || blockChanging) return
        reportedPages.load(append, contextId = ownerId) { cursor ->
            val page = api.reported(ownerId, cursor)
            page.items to page.nextCursor
        }
    }

    fun loadRegions(append: Boolean = false) {
        regionPages.load(append) { cursor ->
            val page = api.regions(cursor)
            page.items to page.nextCursor
        }
    }

    fun loadContacts(regionId: String, append: Boolean = false) {
        if (regionId != contactRegionId.value) {
            contactPages.reset()
            mutableContactRegionId.value = regionId
        }
        contactPages.load(append, contextId = regionId) { cursor ->
            val page = api.contacts(regionId, cursor)
            page.items to page.nextCursor
        }
    }

    fun loadOwnerContacts(owner: String, caseId: String, append: Boolean = false) {
        val current = ownerCase.value ?: return
        if (ownerId.value != owner || current.ownerId != owner || current.id != caseId) return
        val region = current.value?.contactRegionId ?: return
        ownerContactPages.load(append, contextId = caseId) { cursor ->
            val page = api.contacts(region, cursor)
            page.items to page.nextCursor
        }
    }

    fun loadPublicCase(id: String) {
        if (nearby.value.items.none { it.id == id }) return
        publicCaseRequest?.cancel()
        publicHistory.clear()
        mutablePublicCase.value = CaseBrowserDetail(id)
        publicCaseRequest = scope.launch {
            val result = caseRead { api.detail(id).summary }
            mutablePublicCase.value = CaseBrowserDetail(id, result, failed = result == null)
            if (result != null) loadPublicTimeline()
        }
    }

    fun loadPublicTimeline(append: Boolean = false) {
        val detail = publicCase.value?.value ?: return
        publicHistory.load(detail.id, null, privateView = false, append = append) {
            mutablePublicCase.value = CaseBrowserDetail(detail.id, failed = true)
        }
    }

    fun clearPublicCase() {
        publicCaseRequest?.cancel()
        publicCaseRequest = null
        publicHistory.clear()
        mutablePublicCase.value = null
    }

    fun rememberPublishedCase(ownerId: String, detail: CaseDetail) {
        if (ownerId != this.ownerId.value) return
        ownerCaseRequest?.cancel()
        ownerCaseRequest = null
        ownerWriteRequest?.cancel()
        ownerWriteRequest = null
        ownerHistory.clear()
        pendingOwnerAction = null
        ownerWriting = false
        showOwnerCase(CaseBrowserDetail(detail.summary.id, detail.takeUnless { blockChanging }, ownerId = ownerId))
    }

    fun loadOwnerCase(ownerId: String, id: String, refresh: Boolean = false) {
        if (ownerId != this.ownerId.value || ownerWriting) return
        val current = ownerCase.value
        if (blockChanging) {
            showOwnerCase(CaseBrowserDetail(id, ownerId = ownerId, working = true))
            return
        }
        if (current?.id == id) {
            if (!refresh) return
        } else {
            pendingOwnerAction = null
        }
        refreshOwnerCase(ownerId, id, current?.issue.takeIf { pendingOwnerAction != null }, current?.receipt.takeIf {
            current?.id == id
        })
    }

    fun clearOwnerCase(ownerId: String, id: String) {
        if (ownerId != this.ownerId.value || ownerCase.value?.id != id) return
        ownerCaseRequest?.cancel()
        ownerCaseRequest = null
        ownerWriteRequest?.cancel()
        ownerWriteRequest = null
        ownerHistory.clear()
        pendingOwnerAction = null
        ownerWriting = false
        showOwnerCase(null)
    }

    fun onForeground() {
        val current = ownerCase.value ?: return
        val owner = current.ownerId ?: return
        loadOwnerCase(owner, current.id, refresh = true)
    }

    fun blockCounterpart(ownerId: String, caseId: String): String? {
        val current = ownerCase.value ?: return null
        if (blockChanging || pendingOwnerAction != null || current.working || current.id != caseId ||
            current.ownerId != ownerId || this.ownerId.value != ownerId
        ) return null
        return current.value?.takeIf { it.summary.status.assigned }?.assignedResponderId
    }

    fun onBlockChanging(ownerId: String, working: Boolean) {
        if (this.ownerId.value != ownerId) return
        blockChanging = working
        ownerCaseRequest?.cancel()
        ownerWriteRequest?.cancel()
        ownerWriting = false
        ownerHistory.clear()
        reportedPages.reset()
        val current = ownerCase.value
        if (current != null) {
            showOwnerCase(CaseBrowserDetail(current.id, ownerId = ownerId, working = true))
            if (!working) refreshOwnerCase(ownerId, current.id, receipt = current.receipt)
        }
        if (!working) loadReported(ownerId)
    }

    fun loadOwnerTimeline(append: Boolean = false) {
        val current = ownerCase.value ?: return
        val owner = current.ownerId ?: return
        if (current.value == null || owner != ownerId.value) return
        ownerHistory.load(current.id, owner, privateView = true, append = append) {
            pendingOwnerAction = null
            showOwnerCase(CaseBrowserDetail(current.id, failed = true, ownerId = owner))
        }
    }

    fun actOnOwnerCase(owner: String, action: CaseAction) {
        val current = ownerCase.value ?: return
        val detail = current.value ?: return
        val version = detail.version ?: return
        if (owner != ownerId.value || current.ownerId != owner || current.working || pendingOwnerAction != null) return
        if (!action.available(detail.summary.status, reporter = true)) return
        if (current.receipt?.type == CaseReviewType.Cancellation && action is CaseAction.Cancel) return
        if (current.receipt?.type == CaseReviewType.Reopening && action is CaseAction.RequestReopening) return
        performOwnerAction(owner, OwnerAction(current.id, version, newKey(), action))
    }

    fun retryOwnerAction(owner: String) {
        val current = ownerCase.value ?: return
        val command = pendingOwnerAction ?: return
        if (owner == ownerId.value && current.ownerId == owner && current.canRetry) performOwnerAction(owner, command)
    }

    private fun performOwnerAction(owner: String, command: OwnerAction) {
        ownerCaseRequest?.cancel()
        ownerHistory.clear()
        pendingOwnerAction = command
        ownerWriting = true
        val id = command.id
        val receipt = ownerCase.value?.receipt
        showOwnerCase(CaseBrowserDetail(id, ownerId = owner, working = true))
        ownerWriteRequest = scope.launch {
            val result = readResponder {
                api.mutate(owner, id, command.version, command.key, command.action, reporter = true)
            }
            if (ownerId.value != owner || ownerCase.value?.id != id) return@launch
            ownerWriting = false
            if (!result.retryable) pendingOwnerAction = null
            when (val response = result.value) {
                is CaseActionResult.Reported -> {
                    showOwnerCase(CaseBrowserDetail(id, response.detail, ownerId = owner))
                }
                is CaseActionResult.Review -> refreshOwnerCase(owner, id, receipt = response.receipt)
                else -> refreshOwnerCase(owner, id, issue = result.issue, receipt = receipt)
            }
        }
    }

    private fun refreshOwnerCase(
        owner: String, id: String, issue: ResponderIssue? = null, receipt: CaseReviewReceipt? = null,
    ) {
        ownerCaseRequest?.cancel()
        ownerHistory.clear()
        val pending = pendingOwnerAction
        showOwnerCase(CaseBrowserDetail(id, ownerId = owner, working = true, recovering = pending != null))
        ownerCaseRequest = scope.launch {
            val result = readResponder { api.detail(id, owner) }
            if (ownerId.value != owner || ownerCase.value?.id != id) return@launch
            val denied = result.status == 401 || result.status == 403 || result.status == 404
            if (denied) pendingOwnerAction = null
            val value = result.value
            val currentReceipt = if (denied) null else receipt?.takeIf {
                value == null || when (it.type) {
                    CaseReviewType.Cancellation -> value.summary.status.assigned
                    CaseReviewType.Reopening -> value.summary.status.terminal
                }
            }
            showOwnerCase(
                CaseBrowserDetail(
                    id, value, failed = value == null, ownerId = owner,
                    issue = if (denied) result.issue else issue ?: result.issue,
                    recovering = pendingOwnerAction != null,
                    canRetry = pending != null && value != null,
                    receipt = currentReceipt,
                ),
            )
        }
    }

    private fun showOwnerCase(detail: CaseBrowserDetail<CaseDetail>?) {
        ownerContactPages.reset()
        mutableOwnerCase.value = detail
        val owner = detail?.ownerId ?: return
        if (detail.value != null) {
            loadOwnerTimeline()
            loadOwnerContacts(owner, detail.id)
        }
    }

    private class OwnerAction(val id: String, val version: Long, val key: String, val action: CaseAction)
}

private class PageLoader<T>(private val scope: CoroutineScope) {
    private val mutableState = MutableStateFlow(CaseBrowserPage<T>())
    val state = mutableState.asStateFlow()
    private var request: Job? = null

    fun reset() {
        request?.cancel()
        request = null
        mutableState.value = CaseBrowserPage()
    }

    fun load(append: Boolean, contextId: String? = null, fetch: suspend (String?) -> Pair<List<T>, String?>) {
        val current = state.value
        if (current.loading) return
        val cursor = if (append) current.nextCursor ?: return else null
        val previous = if (append) current else CaseBrowserPage(contextId = contextId)
        mutableState.value = previous.copy(loading = true, failed = false)
        request = scope.launch {
            val page = caseRead { fetch(cursor) }
            mutableState.value = if (page == null) {
                previous.copy(failed = true)
            } else {
                CaseBrowserPage(
                    items = previous.items + page.first,
                    nextCursor = page.second,
                    loaded = true,
                    contextId = contextId,
                )
            }
        }
    }
}

private suspend fun <T> caseRead(load: suspend () -> T): T? {
    val result = try {
        load()
    } catch (cancelled: CancellationException) {
        throw cancelled
    } catch (_: Exception) {
        null
    }
    currentCoroutineContext().ensureActive()
    return result
}
