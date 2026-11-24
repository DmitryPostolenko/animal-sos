package animalsos.cases

import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch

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
)

// Call actions on the same UI dispatcher as scope. The case collections live in memory.
internal class CaseBrowserController(
    private val api: CaseApi,
    private val scope: CoroutineScope,
) {
    private val nearbyPages = PageLoader<CaseSummary>(scope)
    private val reportedPages = PageLoader<CaseSummary>(scope)
    private val regionPages = PageLoader<ServiceRegion>(scope)
    private val contactPages = PageLoader<RegionalContact>(scope)

    val nearby = nearbyPages.state
    val reported = reportedPages.state
    val regions = regionPages.state
    val contacts = contactPages.state

    private val mutableOwnerId = MutableStateFlow<String?>(null)
    val ownerId = mutableOwnerId.asStateFlow()
    private val mutableContactRegionId = MutableStateFlow<String?>(null)
    val contactRegionId = mutableContactRegionId.asStateFlow()

    private val mutablePublicCase = MutableStateFlow<CaseBrowserDetail<CaseSummary>?>(null)
    val publicCase = mutablePublicCase.asStateFlow()
    private val mutableOwnerCase = MutableStateFlow<CaseBrowserDetail<CaseDetail>?>(null)
    val ownerCase = mutableOwnerCase.asStateFlow()
    private var publicCaseRequest: Job? = null
    private var ownerCaseRequest: Job? = null

    fun onSessionChanged(ownerId: String?) {
        if (mutableOwnerId.value == ownerId) return
        ownerCaseRequest?.cancel()
        ownerCaseRequest = null
        mutableOwnerCase.value = null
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
        if (ownerId != this.ownerId.value) return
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

    fun loadPublicCase(id: String) {
        if (nearby.value.items.none { it.id == id }) return
        publicCaseRequest?.cancel()
        mutablePublicCase.value = CaseBrowserDetail(id)
        publicCaseRequest = scope.launch {
            val result = caseRead { api.detail(id).summary }
            mutablePublicCase.value = CaseBrowserDetail(id, result, failed = result == null)
        }
    }

    fun clearPublicCase() {
        publicCaseRequest?.cancel()
        publicCaseRequest = null
        mutablePublicCase.value = null
    }

    fun rememberPublishedCase(ownerId: String, detail: CaseDetail) {
        if (ownerId != this.ownerId.value) return
        ownerCaseRequest?.cancel()
        ownerCaseRequest = null
        mutableOwnerCase.value = CaseBrowserDetail(detail.summary.id, detail, ownerId = ownerId)
    }

    fun loadOwnerCase(ownerId: String, id: String, refresh: Boolean = false) {
        if (ownerId != this.ownerId.value) return
        if (!refresh && ownerCase.value?.id == id) return
        ownerCaseRequest?.cancel()
        mutableOwnerCase.value = CaseBrowserDetail(id, ownerId = ownerId)
        ownerCaseRequest = scope.launch {
            val result = caseRead { api.detail(id, ownerId) }
            if (this@CaseBrowserController.ownerId.value == ownerId) {
                mutableOwnerCase.value = CaseBrowserDetail(id, result, failed = result == null, ownerId = ownerId)
            }
        }
    }

    fun clearOwnerCase(ownerId: String, id: String) {
        if (ownerId != this.ownerId.value || ownerCase.value?.id != id) return
        ownerCaseRequest?.cancel()
        ownerCaseRequest = null
        mutableOwnerCase.value = null
    }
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
