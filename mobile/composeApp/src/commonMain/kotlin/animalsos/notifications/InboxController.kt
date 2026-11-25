package animalsos.notifications

import animalsos.auth.AuthApiError
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch

internal data class InboxState(
    val ownerId: String? = null,
    val items: List<InboxEntry> = emptyList(),
    val nextCursor: String? = null,
    val loaded: Boolean = false,
    val working: Boolean = false,
    val issue: InboxIssue? = null,
    val openedCase: OpenedInboxCase? = null,
)

internal sealed interface InboxIssue {
    data class Link(val id: String, val inaccessible: Boolean) : InboxIssue
    data class Page(val append: Boolean) : InboxIssue
    data class Read(val id: String) : InboxIssue
    data class Case(val id: String, val inaccessible: Boolean) : InboxIssue
}

internal data class OpenedInboxCase(val id: String, val route: InboxCaseRoute, val allowEligible: Boolean)

// Actions and state updates run on the app's UI dispatcher.
internal class InboxController(
    private val api: InboxApi,
    private val scope: CoroutineScope,
    private val currentOwner: () -> String?,
) {
    private val mutableState = MutableStateFlow(InboxState())
    val state = mutableState.asStateFlow()
    private var visibleSession: VisibleSession? = null
    private var operation: Job? = null

    fun onSessionChanged(ownerId: String?) {
        val visibleOwner = visibleSession?.ownerId ?: return
        if (visibleOwner != ownerId) hide(visibleOwner)
    }

    fun show(ownerId: String) {
        if (currentOwner() != ownerId || visibleSession?.ownerId == ownerId) return
        onSessionChanged(ownerId)
        visibleSession = VisibleSession(ownerId)
        mutableState.value = InboxState(ownerId)
        load(ownerId)
    }

    fun hide(ownerId: String) {
        if (visibleSession?.ownerId != ownerId) return
        visibleSession = null
        operation?.cancel()
        operation = null
        mutableState.value = InboxState()
    }

    fun load(ownerId: String, append: Boolean = false) {
        val session = readySession(ownerId) ?: return
        val current = state.value
        val cursor = if (append) current.nextCursor ?: return else null
        if (!append) mutableState.value = InboxState(ownerId)
        request(session, onFailure = { value, _ -> value.copy(issue = InboxIssue.Page(append)) }) {
            val page = api.notifications(ownerId, cursor)
            applyTo(session) { value ->
                val previous = value.items.takeIf { append }.orEmpty()
                val entries = (previous + page.items).associateBy { it.id }.values.toList()
                value.copy(items = entries, nextCursor = page.nextCursor, loaded = true)
            }
        }
    }

    fun markRead(ownerId: String, notificationId: String) {
        val session = readySession(ownerId) ?: return
        if (state.value.items.none { it.id == notificationId && !it.isRead }) return
        request(session, onFailure = { value, _ -> value.copy(issue = InboxIssue.Read(notificationId)) }) {
            api.markNotificationRead(ownerId, notificationId)
            applyTo(session) { value ->
                value.copy(items = value.items.map { if (it.id == notificationId) it.copy(isRead = true) else it })
            }
        }
    }

    fun openCase(ownerId: String, notificationId: String) {
        val session = readySession(ownerId) ?: return
        val entry = state.value.items.firstOrNull { it.id == notificationId } ?: return
        val caseId = entry.caseId ?: return
        request(session, onFailure = { value, error ->
            val inaccessible = (error as? AuthApiError)?.status in setOf(401, 403, 404)
            value.copy(
                items = if (inaccessible) value.items.map { if (it.caseId == caseId) it.copy(caseId = null) else it } else value.items,
                issue = InboxIssue.Case(notificationId, inaccessible),
            )
        }) {
            val route = api.notificationCaseRoute(ownerId, caseId, entry.type)
            applyTo(session) { it.copy(openedCase = OpenedInboxCase(caseId, route, entry.type.isEligibilityNotice)) }
        }
    }

    fun openNotification(ownerId: String, id: String) {
        if (currentOwner() != ownerId) return
        operation?.cancel()
        val session = VisibleSession(ownerId)
        visibleSession = session
        mutableState.value = InboxState(ownerId)
        request(session, onFailure = { value, error ->
            value.copy(issue = InboxIssue.Link(id, (error as? AuthApiError)?.status in setOf(401, 403, 404)))
        }) {
            val entry = api.notification(ownerId, id)
            currentCoroutineContext().ensureActive()
            if (visibleSession !== session || currentOwner() != ownerId) return@request
            val target = entry.caseId?.let { caseId ->
                OpenedInboxCase(caseId, api.notificationCaseRoute(ownerId, caseId, entry.type), entry.type.isEligibilityNotice)
            }
            applyTo(session) { it.copy(items = listOf(entry), loaded = true, openedCase = target) }
        }
    }

    fun closeCase(ownerId: String) {
        if (visibleSession?.ownerId == ownerId && currentOwner() == ownerId) {
            mutableState.value = state.value.copy(openedCase = null)
        }
    }

    private fun readySession(ownerId: String): VisibleSession? =
        visibleSession?.takeIf { it.ownerId == ownerId && currentOwner() == ownerId &&
            !state.value.working && state.value.openedCase == null }

    private fun request(
        session: VisibleSession,
        onFailure: (InboxState, Exception) -> InboxState,
        action: suspend () -> Unit,
    ) {
        mutableState.value = state.value.copy(working = true, issue = null)
        operation = scope.launch {
            try {
                action()
            } catch (cancelled: CancellationException) {
                throw cancelled
            } catch (error: Exception) {
                applyTo(session) { onFailure(it, error) }
            }
            applyTo(session) { it.copy(working = false) }
        }
    }

    private suspend fun applyTo(session: VisibleSession, update: (InboxState) -> InboxState) {
        currentCoroutineContext().ensureActive()
        if (visibleSession === session && currentOwner() == session.ownerId) {
            mutableState.value = update(state.value)
        }
    }

    private class VisibleSession(val ownerId: String)
}
