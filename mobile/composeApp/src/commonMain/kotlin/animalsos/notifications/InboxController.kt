package animalsos.notifications

import animalsos.auth.AuthApiError
import animalsos.cache.CachedInbox
import animalsos.cache.InboxCacheTtl
import animalsos.cache.InboxPreviewCache
import animalsos.network.CaseResponseError
import animalsos.push.pushNotificationId
import kotlin.time.Clock
import kotlin.time.Instant
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.delay
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock

internal data class InboxState(
    val ownerId: String? = null,
    val items: List<InboxEntry> = emptyList(),
    val nextCursor: String? = null,
    val loaded: Boolean = false,
    val working: Boolean = false,
    val submitting: Boolean = false,
    val unconfirmedReplies: Map<String, OutreachReply> = emptyMap(),
    val issue: InboxIssue? = null,
    val caseNotificationId: String? = null,
    val openedCase: OpenedInboxCase? = null,
    val cached: Boolean = false,
    val refreshedAt: Instant? = null,
)

internal sealed interface InboxIssue {
    data class Link(val id: String, val inaccessible: Boolean) : InboxIssue
    data class Page(val append: Boolean, val deniedStatus: Int? = null) : InboxIssue
    data class Read(val id: String) : InboxIssue
    data class Case(val id: String, val inaccessible: Boolean) : InboxIssue
}

internal data class OpenedInboxCase(val id: String, val route: InboxCaseRoute, val allowEligible: Boolean)

// Actions and state updates run on the app's UI dispatcher.
internal class InboxController(
    private val api: InboxApi,
    private val scope: CoroutineScope,
    private val cache: InboxPreviewCache? = null,
    private val now: () -> Instant = { Clock.System.now() },
    private val currentOwner: () -> String?,
) {
    private val mutableState = MutableStateFlow(InboxState())
    val state = mutableState.asStateFlow()
    private var visibleSession: VisibleSession? = null
    private var operation: Job? = null
    private var expiry: Job? = null
    private val cacheLock = Mutex()
    private var sessionOwner: String? = null

    fun onSessionChanged(ownerId: String?) {
        val previous = sessionOwner
        if (previous != null && previous != ownerId) {
            hide(previous)
            scope.launch { accessCache { clear(previous) } }
        }
        sessionOwner = ownerId
    }

    fun savedNotificationId(ownerId: String): String? {
        val current = state.value
        if (current.ownerId != ownerId || currentOwner() != ownerId) return null
        return pushNotificationId(current.caseNotificationId)
    }

    fun show(ownerId: String, restoredNotificationId: String? = null) {
        if (currentOwner() != ownerId || visibleSession?.ownerId == ownerId) return
        // A push tap may already have opened a newer session before composition.
        val notice = pushNotificationId(restoredNotificationId)
        if (notice != null) return openNotification(ownerId, notice)
        onSessionChanged(ownerId)
        visibleSession = VisibleSession(ownerId)
        mutableState.value = InboxState(ownerId)
        load(ownerId)
    }

    fun hide(ownerId: String) {
        if (visibleSession?.ownerId != ownerId) return
        visibleSession = null
        expiry?.cancel()
        operation?.cancel()
        operation = null
        mutableState.value = InboxState()
    }

    fun load(ownerId: String, append: Boolean = false) {
        val session = readySession(ownerId) ?: return
        val current = state.value
        val nextPage = append && !current.cached
        val cursor = if (nextPage) current.nextCursor ?: return else null
        request(session, onFailure = { _, error ->
            val status = (error as? AuthApiError)?.status
            when {
                (status == null && error !is CaseResponseError) || (status != null && status >= 500) -> {
                    val persisted = if (session.preview == null && session.canReadDiskPreview) accessCache { read(ownerId) } else null
                    val preview = (session.preview ?: persisted)?.takeIf {
                        now() >= it.storedAt && now() < it.storedAt + InboxCacheTtl
                    }
                    if (preview != null) {
                        expire(session, preview.storedAt)
                        InboxState(ownerId, items = preview.items.safePreviews(), loaded = true,
                            cached = true, refreshedAt = preview.storedAt, issue = InboxIssue.Page(false))
                    } else InboxState(ownerId, issue = InboxIssue.Page(false))
                }
                else -> {
                    InboxState(ownerId, issue = InboxIssue.Page(false, status.takeIf { it in setOf(401, 403, 404) }))
                }
            }
        }) {
            val page = api.notifications(ownerId, cursor)
            currentCoroutineContext().ensureActive()
            if (visibleSession !== session || currentOwner() != ownerId) return@request
            expiry?.cancel()
            val previous = current.items.takeIf { nextPage }.orEmpty()
            val entries = (previous + page.items).associateBy { it.id }.values.toList()
            if (!nextPage) {
                val preview = CachedInbox(entries.safePreviews(), now())
                session.preview = preview
                session.canReadDiskPreview = true
                accessCache { write(ownerId, preview.items, preview.storedAt) }
            }
            applyTo(session) {
                it.copy(items = entries, nextCursor = page.nextCursor, loaded = true, cached = false,
                    unconfirmedReplies = if (nextPage) it.unconfirmedReplies else emptyMap(),
                    refreshedAt = session.preview?.storedAt)
            }
        }
    }

    private fun expire(session: VisibleSession, storedAt: Instant) {
        expiry?.cancel()
        expiry = scope.launch {
            delay(storedAt + InboxCacheTtl - now())
            applyTo(session) {
                if (it.cached) InboxState(it.ownerId, working = it.working, issue = InboxIssue.Page(false)) else it
            }
        }
    }

    private suspend fun <T> accessCache(block: suspend InboxPreviewCache.() -> T): T? {
        val storage = cache ?: return null
        return try {
            cacheLock.withLock { storage.block() }
        } catch (cancelled: CancellationException) {
            throw cancelled
        } catch (_: Exception) {
            null
        }
    }

    fun markRead(ownerId: String, notificationId: String) {
        val session = readySession(ownerId) ?: return
        if (state.value.cached) return
        val entry = state.value.items.firstOrNull { it.id == notificationId && !it.isRead } ?: return
        request(session, submitting = true, onFailure = { value, error ->
            val status = (error as? AuthApiError)?.status
            if (entry.type.isOutreach && status in setOf(401, 403, 404)) value.withoutPrompt(notificationId, status)
            else value.copy(issue = InboxIssue.Read(notificationId))
        }) {
            api.markNotificationRead(ownerId, notificationId)
            applyTo(session) { value ->
                value.copy(items = value.items.map { if (it.id == notificationId) it.copy(isRead = true) else it })
            }
            val preview = session.preview ?: return@request
            val updated = preview.copy(items = preview.items.map { if (it.id == notificationId) it.copy(isRead = true) else it })
            session.preview = updated
            accessCache { write(ownerId, updated.items, updated.storedAt) }
        }
    }

    fun reply(ownerId: String, notificationId: String, reply: OutreachReply) {
        val session = readySession(ownerId) ?: return
        val current = state.value
        if (current.cached || current.items.none {
            it.id == notificationId && it.type.isOutreach && it.caseId != null && it.outreachReply == null
        }) return
        // A lost response may have committed. Only retry the same choice until a fresh read.
        val pending = current.unconfirmedReplies[notificationId]
        if (pending != null && pending != reply) return
        request(session, submitting = true, onFailure = { value, error ->
            val failure = error as? AuthApiError
            val conflict = failure?.status == 409 && failure.code == "TRANSITION_NOT_ALLOWED"
            if (failure?.status in setOf(401, 403, 404) || conflict) value.withoutPrompt(notificationId, failure?.status)
            else value.copy(unconfirmedReplies = value.unconfirmedReplies + (notificationId to reply))
        }) {
            api.replyToOutreach(ownerId, notificationId, reply)
            applyTo(session) { value ->
                value.copy(
                    items = value.items.map { if (it.id == notificationId) it.copy(isRead = true, outreachReply = reply) else it },
                    unconfirmedReplies = value.unconfirmedReplies - notificationId,
                )
            }
        }
    }

    private fun InboxState.withoutPrompt(id: String, status: Int?) = copy(
        items = items.filterNot { it.id == id },
        unconfirmedReplies = unconfirmedReplies - id,
        issue = InboxIssue.Page(append = false, deniedStatus = status),
    )

    fun openCase(ownerId: String, notificationId: String) {
        val session = readySession(ownerId) ?: return
        if (state.value.cached) return
        val entry = state.value.items.firstOrNull { it.id == notificationId } ?: return
        if (entry.caseId == null && !entry.type.isEligibilityNotice) return
        request(session, notificationId, onFailure = { value, error ->
            val status = (error as? AuthApiError)?.status
            val inaccessible = status in setOf(401, 403, 404)
            val entries = if (inaccessible) value.items.mapNotNull {
                if (it.id == notificationId || (entry.caseId != null && it.caseId == entry.caseId)) {
                    if (it.type.isOutreach) null else it.copy(caseId = null, eligibilityCaseStatus = null)
                } else it
            } else value.items
            val updated = value.copy(items = entries, issue = InboxIssue.Case(notificationId, inaccessible))
            if (inaccessible && entry.type.isOutreach) updated.withoutPrompt(notificationId, status) else updated
        }) {
            val current = if (entry.type.isEligibilityNotice || entry.type.isOutreach) api.notification(ownerId, entry.id) else entry
            currentCoroutineContext().ensureActive()
            if (visibleSession !== session || currentOwner() != ownerId) return@request
            val target = caseTarget(ownerId, current)
            applyTo(session) { value ->
                value.copy(items = value.items.map { if (it.id == current.id) current else it }, openedCase = target)
            }
        }
    }

    fun openNotification(ownerId: String, id: String) {
        if (currentOwner() != ownerId) return
        onSessionChanged(ownerId)
        expiry?.cancel()
        operation?.cancel()
        val session = VisibleSession(ownerId)
        visibleSession = session
        mutableState.value = InboxState(ownerId)
        request(session, id, onFailure = { value, error ->
            value.copy(issue = InboxIssue.Link(id, (error as? AuthApiError)?.status in setOf(401, 403, 404)))
        }) {
            val entry = api.notification(ownerId, id)
            currentCoroutineContext().ensureActive()
            if (visibleSession !== session || currentOwner() != ownerId) return@request
            val target = caseTarget(ownerId, entry)
            applyTo(session) { it.copy(items = listOf(entry), loaded = true, openedCase = target, refreshedAt = now()) }
        }
    }

    private suspend fun caseTarget(ownerId: String, entry: InboxEntry): OpenedInboxCase? = entry.caseId?.let { caseId ->
        OpenedInboxCase(caseId, api.notificationCaseRoute(ownerId, caseId, entry.type), entry.type.isEligibilityNotice)
    }

    fun closeCase(ownerId: String) {
        val current = state.value
        if (visibleSession?.ownerId != ownerId || currentOwner() != ownerId || current.caseNotificationId == null) return
        if (current.working) operation?.cancel()
        mutableState.value = current.copy(caseNotificationId = null, openedCase = null, working = false)
        if (!current.loaded) load(ownerId)
    }

    private fun readySession(ownerId: String): VisibleSession? =
        visibleSession?.takeIf { it.ownerId == ownerId && currentOwner() == ownerId &&
            !state.value.working && state.value.openedCase == null }

    private fun request(
        session: VisibleSession,
        caseNotificationId: String? = null,
        submitting: Boolean = false,
        onFailure: suspend (InboxState, Exception) -> InboxState,
        action: suspend () -> Unit,
    ) {
        mutableState.value = state.value.copy(
            working = true, submitting = submitting, issue = null, caseNotificationId = caseNotificationId,
        )
        operation = scope.launch {
            try {
                action()
            } catch (cancelled: CancellationException) {
                throw cancelled
            } catch (error: Exception) {
                currentCoroutineContext().ensureActive()
                if (visibleSession !== session || currentOwner() != session.ownerId) return@launch
                val status = (error as? AuthApiError)?.status
                // Any denied inbox operation invalidates the owner's offline projection.
                if (status in setOf(401, 403, 404)) {
                    session.canReadDiskPreview = false
                    session.preview = null
                    accessCache { clear(session.ownerId) }
                }
                val failure = onFailure(state.value, error)
                applyTo(session) {
                    if (status == 401 || status == 403) InboxState(session.ownerId, issue = failure.issue) else failure
                }
            }
            applyTo(session) { value ->
                value.copy(
                    working = false, submitting = false,
                    caseNotificationId = caseNotificationId?.takeIf { value.openedCase != null },
                )
            }
        }
    }

    private suspend fun applyTo(session: VisibleSession, update: (InboxState) -> InboxState) {
        currentCoroutineContext().ensureActive()
        if (visibleSession === session && currentOwner() == session.ownerId) {
            mutableState.value = update(state.value)
        }
    }

    private class VisibleSession(val ownerId: String) {
        var canReadDiskPreview = true
        var preview: CachedInbox? = null
    }
}

private fun List<InboxEntry>.safePreviews(): List<InboxEntry> = filter { it.type.allowsOfflinePreview }.map {
    it.copy(caseId = null, reportId = null, reportReply = null, warning = null, eligibilityCaseStatus = null, outreachReply = null)
}
