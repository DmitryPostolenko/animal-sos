package animalsos.cases

import animalsos.auth.AuthApiError
import animalsos.cache.PublicCaseCache
import animalsos.cache.PublicCaseCacheTtl
import animalsos.responder.ResponderIssue
import animalsos.responder.readResponder
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.delay
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.collectLatest
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import kotlin.time.Clock
import kotlin.time.Duration
import kotlin.time.Duration.Companion.seconds
import kotlin.time.Instant
import kotlin.uuid.Uuid

internal data class CaseBrowserPage<T>(
    val items: List<T> = emptyList(),
    val nextCursor: String? = null,
    val loading: Boolean = false,
    val failed: Boolean = false,
    val loaded: Boolean = false,
    val contextId: String? = null,
    val cached: Boolean = false,
    val storedAt: Instant? = null,
    val retryAppend: Boolean = false,
    val zoomInRequired: Boolean = false,
    val issue: ResponderIssue? = null,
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
    val cached: Boolean = false,
    val storedAt: Instant? = null,
)

// Call actions on the same UI dispatcher as scope. Only the public first page may be stored on disk.
internal class CaseBrowserController(
    private val api: CaseApi,
    private val scope: CoroutineScope,
    private val publicCache: PublicCaseCache? = null,
    private val listInterval: Duration = 30.seconds,
    private val detailInterval: Duration = 15.seconds,
    private val now: () -> Instant = { Clock.System.now() },
    private val newKey: () -> String = { Uuid.random().toString() },
) {
    private val appliedNearbyFilters = MutableStateFlow(NearbyFilters())
    private val appliedNearbyViewport = MutableStateFlow<CaseViewport?>(null)
    private val nearbyPage = MutableStateFlow(CaseBrowserPage<CaseSummary>())
    private var nearbyRequest: Job? = null
    private var nearbyExpiry: Job? = null
    private var publicExpiry: Job? = null
    private var nearbyDepth = 1
    private var nearbyVisible = false
    private val reportedPages = PageLoader<ReportedCase>(scope)
    private val regionPages = PageLoader<ServiceRegion>(scope)
    private val contactPages = PageLoader<RegionalContact>(scope)
    private val ownerContactPages = PageLoader<RegionalContact>(scope)

    val nearby = nearbyPage.asStateFlow()
    val nearbyViewport = appliedNearbyViewport.asStateFlow()
    val nearbyFilters = appliedNearbyFilters.asStateFlow()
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

    fun searchNearby(viewport: CaseViewport?, filters: NearbyFilters = nearbyFilters.value) {
        nearbyRequest?.cancel()
        nearbyRequest = null
        nearbyExpiry?.cancel()
        clearPublicCase()
        nearbyDepth = 1
        nearbyPage.value = CaseBrowserPage()
        appliedNearbyViewport.value = viewport
        appliedNearbyFilters.value = filters
        loadNearby()
    }

    fun loadNearby(append: Boolean = false) {
        val previous = nearby.value
        if (nearbyRequest?.isActive == true) return
        val viewport = nearbyViewport.value
        val filters = nearbyFilters.value
        val unfiltered = viewport == null && filters.empty
        val nextPage = append && !previous.cached
        val requestedDepth = nearbyDepth + if (append && previous.nextCursor != null) 1 else 0
        val start = if (nextPage) previous.nextCursor ?: return else null
        nearbyPage.value = previous.copy(loading = true, failed = false, zoomInRequired = false)
        nearbyRequest = scope.launch {
            // Revalidate already displayed pages through the server's current cursor chain.
            val pages = mutableListOf<CasesPage>()
            var cursor = start
            var zoomInRequired = false
            val result = readResponder {
                try {
                    do {
                        val page = api.nearby(viewport, cursor, filters)
                        currentCoroutineContext().ensureActive()
                        pages += page
                        cursor = page.nextCursor
                    } while (!nextPage && pages.size < requestedDepth && cursor != null)
                } catch (error: AuthApiError) {
                    zoomInRequired = error.status == 409 && error.code == "ZOOM_IN_REQUIRED"
                    throw error
                }
            }
            if (result.issue == null) {
                val items = ((if (nextPage) previous.items else emptyList()) + pages.flatMap { it.items }).distinctBy { it.id }
                nearbyDepth = if (nextPage) requestedDepth else pages.size
                val storedAt = if (nextPage) previous.storedAt ?: now() else now()
                nearbyPage.value = CaseBrowserPage(items, cursor, loaded = true, storedAt = storedAt)
                val selection = publicCase.value?.id
                if (selection != null && items.none { it.id == selection }) clearPublicCase()
                if (unfiltered && !nextPage) caseRead { publicCache?.writeNearby(pages.first().items, storedAt) }
            } else if (result.retryable) {
                val persisted = if (unfiltered && !previous.loaded) caseRead { publicCache?.readNearby() } else null
                val storedAt = previous.storedAt ?: persisted?.storedAt
                if (storedAt != null && now() < storedAt + PublicCaseCacheTtl && now() >= storedAt) {
                    nearbyPage.value = previous.copy(
                        items = persisted?.items ?: previous.items, loading = false, failed = true, loaded = true,
                        cached = true, storedAt = storedAt, issue = result.issue, retryAppend = append && previous.nextCursor != null,
                    )
                    expireNearby(storedAt)
                } else {
                    nearbyPage.value = CaseBrowserPage(failed = true, issue = result.issue)
                }
            } else {
                clearPublicCase()
                nearbyDepth = 1
                nearbyPage.value = CaseBrowserPage(failed = true, issue = result.issue, zoomInRequired = zoomInRequired)
                if (unfiltered || result.issue == ResponderIssue.Unauthorized || result.issue == ResponderIssue.Forbidden) {
                    caseRead { publicCache?.clearNearby() }
                }
            }
        }
    }

    private fun expireNearby(storedAt: Instant) {
        nearbyExpiry?.cancel()
        nearbyExpiry = scope.launch {
            delay(storedAt + PublicCaseCacheTtl - now())
            val current = nearby.value
            if (current.cached && current.storedAt == storedAt) {
                nearbyPage.value = CaseBrowserPage(failed = true, issue = ResponderIssue.Unavailable)
            }
        }
    }

    private fun cachePublicCase(detail: CaseBrowserDetail<CaseSummary>) {
        publicExpiry?.cancel()
        val storedAt = detail.storedAt
        if (detail.value == null || storedAt == null || (now() < storedAt || now() >= storedAt + PublicCaseCacheTtl)) {
            mutablePublicCase.value = detail.copy(value = null, cached = false)
            return
        }
        mutablePublicCase.value = detail.copy(cached = true)
        publicExpiry = scope.launch {
            delay(storedAt + PublicCaseCacheTtl - now())
            val current = publicCase.value ?: return@launch
            if (current.id == detail.id && current.cached && current.storedAt == storedAt) {
                mutablePublicCase.value = current.copy(value = null, cached = false, failed = true)
            }
        }
    }

    suspend fun watchNearby(foreground: StateFlow<Boolean>) {
        foreground.collectLatest { active ->
            if (!active) return@collectLatest
            nearbyVisible = true
            try {
                pollWhileVisible(listInterval) {
                    loadNearby()
                    nearbyRequest?.join()
                    !nearby.value.failed
                }
            } finally {
                nearbyVisible = false
                nearbyRequest?.cancel()
                nearbyRequest = null
                val current = nearby.value
                nearbyPage.value = current.copy(loading = false, cached = current.loaded)
                current.storedAt?.let(::expireNearby)
            }
        }
    }

    suspend fun watchPublicCase(id: String, foreground: StateFlow<Boolean>) {
        foreground.collectLatest { active ->
            if (!active) return@collectLatest
            try {
                pollWhileVisible(detailInterval) {
                    if (publicCase.value?.id == id) refreshPublicCase(id)
                    publicCaseRequest?.join()
                    publicCase.value?.failed != true
                }
            } finally {
                if (publicCase.value?.id == id) {
                    publicCaseRequest?.cancel()
                    publicCaseRequest = null
                    publicHistory.clear()
                    publicCase.value?.let(::cachePublicCase)
                }
            }
        }
    }

    suspend fun watchOwnerCase(owner: String, id: String, foreground: StateFlow<Boolean>) {
        foreground.collectLatest { active ->
            if (!active) return@collectLatest
            try {
                pollWhileVisible(detailInterval) {
                    if (ownerCaseRequest?.isActive != true && !ownerWriting && !blockChanging) {
                        loadOwnerCase(owner, id, refresh = true, polling = true)
                    }
                    ownerCaseRequest?.join()
                    ownerCase.value?.failed != true
                }
            } finally {
                if (ownerId.value == owner && ownerCase.value?.id == id) {
                    ownerCaseRequest?.cancel()
                    ownerCaseRequest = null
                    ownerWriteRequest?.cancel()
                    ownerWriteRequest = null
                    ownerWriting = false
                    ownerHistory.clear()
                    showOwnerCase(CaseBrowserDetail(id, ownerId = owner, working = true))
                }
            }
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

    fun selectPublicCase(id: String) {
        if (nearby.value.items.none { it.id == id } || publicCase.value?.id == id) return
        clearPublicCase()
        mutablePublicCase.value = CaseBrowserDetail(id)
    }

    fun loadPublicCase(id: String) {
        selectPublicCase(id)
        if (publicCase.value?.id == id) refreshPublicCase(id)
    }

    private fun refreshPublicCase(id: String) {
        if (publicCaseRequest?.isActive == true) return
        publicCaseRequest = scope.launch {
            val result = readResponder { api.detail(id).summary }
            val previous = publicCase.value?.takeIf { it.id == id } ?: return@launch
            if (result.value != null) {
                mutablePublicCase.value = CaseBrowserDetail(id, result.value, storedAt = now())
                // The server decides membership. Refresh pins and rows together after a public edit.
                if (nearby.value.items.any { it.id == id && it != result.value }) loadNearby()
                if (previous.value != result.value || !publicTimeline.value.loaded) loadPublicTimeline()
            } else {
                publicHistory.clear()
                val cached = if (result.retryable) previous.value ?: nearby.value.items.firstOrNull { it.id == id } else null
                cachePublicCase(CaseBrowserDetail(id, cached, failed = true, issue = result.issue,
                    storedAt = previous.storedAt ?: nearby.value.storedAt))
                if (result.issue == ResponderIssue.Forbidden || result.issue == ResponderIssue.Unauthorized) {
                    removePublicPreview(id)
                }
            }
        }
    }

    private fun removePublicPreview(id: String) {
        nearbyRequest?.cancel()
        nearbyRequest = null
        nearbyPage.value = nearby.value.copy(items = nearby.value.items.filterNot { it.id == id }, loading = false)
        scope.launch { caseRead { publicCache?.clearNearby() } }
    }

    fun loadPublicTimeline(append: Boolean = false) {
        val detail = publicCase.value?.takeUnless { it.cached }?.value ?: return
        publicHistory.load(detail.id, null, privateView = false, append = append) {
            publicCaseRequest?.cancel()
            mutablePublicCase.value = CaseBrowserDetail(detail.id, failed = true, issue = ResponderIssue.Forbidden)
            removePublicPreview(detail.id)
        }
    }

    fun clearPublicCase() {
        publicExpiry?.cancel()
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

    fun loadOwnerCase(ownerId: String, id: String, refresh: Boolean = false, polling: Boolean = false) {
        if (ownerId != this.ownerId.value || ownerWriting) return
        val current = ownerCase.value
        if (blockChanging) {
            showOwnerCase(CaseBrowserDetail(id, ownerId = ownerId, working = true))
            return
        }
        if (current?.id == id) {
            if (!refresh || ownerCaseRequest?.isActive == true) return
        } else {
            pendingOwnerAction = null
        }
        refreshOwnerCase(ownerId, id, current?.issue.takeIf { pendingOwnerAction != null }, current?.receipt.takeIf {
            current?.id == id
        }, polling = polling)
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
        if (nearbyVisible) {
            loadNearby()
            publicCase.value?.id?.let(::refreshPublicCase)
        }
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
        fun hidePrivate(issue: ResponderIssue) {
            ownerCaseRequest?.cancel()
            showOwnerCase(CaseBrowserDetail(current.id, failed = true, ownerId = owner, issue = issue))
        }
        ownerHistory.load(current.id, owner, privateView = true, append = append,
            onUnavailable = { hidePrivate(ResponderIssue.Unavailable) },
        ) {
            pendingOwnerAction = null
            hidePrivate(ResponderIssue.Forbidden)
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
        val key = newKey()
        performOwnerAction(owner, OwnerAction(current.id) {
            api.mutate(owner, current.id, version, key, action, reporter = true)
        })
    }

    fun editOwnerCase(owner: String, caseId: String, version: Long, edit: ReporterEdit) {
        val current = ownerCase.value ?: return
        val detail = current.value ?: return
        if (owner != ownerId.value || current.ownerId != owner || current.id != caseId ||
            current.working || ownerWriting || blockChanging || pendingOwnerAction != null ||
            detail.version != version || !edit.allowed(detail)) return
        val key = newKey()
        performOwnerAction(owner, OwnerAction(caseId, sharesPhone = edit is ReporterEdit.SharePhone) {
            CaseActionResult.Reported(api.editCase(owner, caseId, version, key, edit))
        })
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
            val result = readResponder { command.send() }
            if (ownerId.value != owner || ownerCase.value?.id != id) return@launch
            ownerWriting = false
            if (!result.retryable) pendingOwnerAction = null
            when (val response = result.value) {
                is CaseActionResult.Reported -> {
                    showOwnerCase(CaseBrowserDetail(id, response.detail, ownerId = owner,
                        receipt = receipt?.takeIf { response.detail.summary.status.assigned }))
                }
                is CaseActionResult.Review -> refreshOwnerCase(owner, id, receipt = response.receipt)
                else -> refreshOwnerCase(owner, id, issue = result.issue, receipt = receipt)
            }
        }
    }

    private fun refreshOwnerCase(
        owner: String, id: String, issue: ResponderIssue? = null, receipt: CaseReviewReceipt? = null,
        polling: Boolean = false,
    ) {
        ownerCaseRequest?.cancel()
        val previous = ownerCase.value
        val quiet = polling && previous?.id == id && previous.value != null
        val pending = pendingOwnerAction
        if (!quiet) {
            ownerHistory.clear()
            showOwnerCase(CaseBrowserDetail(id, ownerId = owner, working = true, recovering = pending != null))
        }
        ownerCaseRequest = scope.launch {
            val result = readResponder { api.detail(id, owner) }
            if (ownerId.value != owner || ownerCase.value?.id != id) return@launch
            val denied = result.status == 401 || result.status == 403 || result.status == 404
            val value = result.value
            // A refreshed hold must not offer replay of a phone share. The current projection
            // still lets the reporter revoke a number if the original command committed.
            if (denied || (pending?.sharesPhone == true && value?.assignmentOnHold == true)) {
                pendingOwnerAction = null
            }
            val currentReceipt = if (denied) null else receipt?.takeIf {
                value == null || when (it.type) {
                    CaseReviewType.Cancellation -> value.summary.status.assigned
                    CaseReviewType.Reopening -> value.summary.status.terminal
                }
            }
            if (value == null) ownerHistory.clear()
            val next = CaseBrowserDetail(
                id, value, failed = value == null, ownerId = owner,
                issue = if (denied) result.issue else issue ?: result.issue,
                recovering = pendingOwnerAction != null,
                canRetry = pendingOwnerAction != null && value != null,
                receipt = currentReceipt,
            )
            if (quiet && previous?.value == value && value != null) {
                mutableOwnerCase.value = next
            } else {
                showOwnerCase(next)
            }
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

    private class OwnerAction(
        val id: String,
        val sharesPhone: Boolean = false,
        val send: suspend () -> CaseActionResult,
    )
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
            val result = readResponder { fetch(cursor) }
            val page = result.value
            mutableState.value = if (page == null) {
                val safe = if (result.retryable) previous else CaseBrowserPage<T>(contextId = contextId)
                safe.copy(failed = true, retryAppend = append && result.retryable, issue = result.issue)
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

internal suspend fun pollWhileVisible(interval: Duration, refresh: suspend () -> Boolean) {
    require(interval.isPositive() && interval.isFinite())
    var wait = interval
    while (currentCoroutineContext().isActive) {
        wait = if (refresh()) interval else minOf(wait * 2, maxOf(interval, 120.seconds))
        delay(wait)
    }
}
