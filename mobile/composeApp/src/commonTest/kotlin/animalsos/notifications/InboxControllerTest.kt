package animalsos.notifications

import animalsos.auth.AuthApiError
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import kotlinx.coroutines.withContext
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNull
import kotlin.test.assertTrue
import kotlin.time.Instant

@OptIn(ExperimentalCoroutinesApi::class)
class InboxControllerTest {
    @Test
    fun pushTapResolvesThePersistedNoticeThenFetchesFreshScopeAndNeverMarksRead() = runTest {
        val notice = entry("notice")
        var revoked = false
        val calls = mutableListOf<String>()
        val api = object : StubInboxApi() {
            override suspend fun notifications(ownerId: String, cursor: String?) = error("Unexpected page")
            override suspend fun notification(ownerId: String, notificationId: String): InboxEntry {
                calls += "notice:$ownerId:$notificationId"
                if (revoked) throw AuthApiError(404, null, null)
                return notice
            }
            override suspend fun notificationCaseRoute(ownerId: String, caseId: String, type: NotificationType): InboxCaseRoute {
                calls += "case:$ownerId:$caseId"
                return InboxCaseRoute.Reporter
            }
        }
        val inbox = InboxController(api, backgroundScope) { "owner" }
        inbox.openNotification("owner", notice.id)
        runCurrent()
        assertEquals(listOf("notice:owner:notice", "case:owner:case"), calls)
        assertEquals(OpenedInboxCase("case", InboxCaseRoute.Reporter, false), inbox.state.value.openedCase)
        assertFalse(inbox.state.value.items.single().isRead)

        revoked = true
        inbox.openNotification("owner", notice.id)
        runCurrent()
        assertEquals(InboxIssue.Link("notice", true), inbox.state.value.issue)
        assertNull(inbox.state.value.openedCase)
        assertTrue(inbox.state.value.items.isEmpty())
        assertEquals(3, calls.size)
    }

    @Test
    fun paginationRetryRetainsTheExistingPageAndRefreshReplacesIt() = runTest {
        val calls = mutableListOf<String?>()
        val first = entry("first")
        val next = entry("next")
        val latest = entry("latest")
        val api = object : StubInboxApi() {
            override suspend fun notifications(ownerId: String, cursor: String?): InboxPage {
                calls += cursor
                return when (calls.size) {
                    1 -> InboxPage(listOf(first, first), "next-page")
                    2 -> error("Offline")
                    3 -> InboxPage(listOf(first.copy(caseId = null), next), null)
                    else -> InboxPage(listOf(latest), null)
                }
            }
        }
        val inbox = InboxController(api, backgroundScope) { "owner" }
        inbox.show("owner")
        runCurrent()
        assertEquals(listOf(first), inbox.state.value.items)

        inbox.load("owner", append = true)
        runCurrent()
        assertEquals(InboxIssue.Page(append = true), inbox.state.value.issue)
        assertEquals(listOf(first), inbox.state.value.items)
        assertEquals("next-page", inbox.state.value.nextCursor)

        inbox.load("owner", append = true)
        runCurrent()
        assertEquals(listOf(first.copy(caseId = null), next), inbox.state.value.items)
        assertNull(inbox.state.value.nextCursor)

        inbox.load("owner")
        runCurrent()
        assertEquals(listOf(latest), inbox.state.value.items)
        assertEquals(listOf(null, "next-page", "next-page", null), calls)
    }

    @Test
    fun markingReadRequiresConfirmationAndCanBeRetriedWithoutOpeningACase() = runTest {
        var calls = 0
        val notice = entry("notice").copy(caseId = null)
        val api = object : StubInboxApi() {
            override suspend fun notifications(ownerId: String, cursor: String?) = InboxPage(listOf(notice), null)
            override suspend fun markNotificationRead(ownerId: String, notificationId: String) {
                assertEquals(notice.id, notificationId)
                if (++calls == 1) error("Lost response")
            }
        }
        val inbox = InboxController(api, backgroundScope) { "owner" }
        inbox.show("owner")
        runCurrent()
        assertFalse(inbox.state.value.items.single().isRead)
        inbox.openCase("owner", notice.id)
        inbox.markRead("owner", notice.id)
        runCurrent()
        assertFalse(inbox.state.value.items.single().isRead)
        assertEquals(InboxIssue.Read(notice.id), inbox.state.value.issue)
        inbox.markRead("owner", notice.id)
        runCurrent()
        assertTrue(inbox.state.value.items.single().isRead)
        assertNull(inbox.state.value.issue)
        assertNull(inbox.state.value.openedCase)
        assertEquals(2, calls)
    }

    @Test
    fun openingUsesFreshAuthorizationEveryTimeAndRevokedLinksDisappear() = runTest {
        val notice = entry("notice")
        var calls = 0
        val api = object : StubInboxApi() {
            override suspend fun notifications(ownerId: String, cursor: String?) = InboxPage(listOf(notice), null)
            override suspend fun notificationCaseRoute(ownerId: String, caseId: String, type: NotificationType): InboxCaseRoute {
                assertEquals("owner", ownerId)
                assertEquals(notice.caseId, caseId)
                assertEquals(notice.type, type)
                if (++calls == 2) throw AuthApiError(404, null, null)
                return InboxCaseRoute.Reporter
            }
        }
        val inbox = InboxController(api, backgroundScope) { "owner" }
        inbox.show("owner")
        runCurrent()
        inbox.openCase("owner", notice.id)
        runCurrent()
        assertEquals(OpenedInboxCase("case", InboxCaseRoute.Reporter, false), inbox.state.value.openedCase)
        assertFalse(inbox.state.value.items.single().isRead)

        inbox.closeCase("owner")
        inbox.openCase("owner", notice.id)
        runCurrent()
        assertEquals(InboxIssue.Case(notice.id, inaccessible = true), inbox.state.value.issue)
        assertNull(inbox.state.value.items.single().caseId)
        assertNull(inbox.state.value.openedCase)
        assertEquals(2, calls)
    }

    @Test
    fun ownerSwitchCancelsPendingWorkAndRejectsLateResponses() = runTest {
        var owner: String? = "first"
        val started = CompletableDeferred<Unit>()
        val release = CompletableDeferred<Unit>()
        val returned = CompletableDeferred<Unit>()
        val api = object : StubInboxApi() {
            override suspend fun notifications(ownerId: String, cursor: String?): InboxPage {
                if (ownerId == "first") {
                    withContext(NonCancellable) {
                        started.complete(Unit)
                        release.await()
                    }
                    returned.complete(Unit)
                }
                return InboxPage(listOf(entry(ownerId)), null)
            }
        }
        val inbox = InboxController(api, backgroundScope) { owner }
        inbox.show("first")
        runCurrent()
        assertTrue(started.isCompleted)

        owner = null
        inbox.onSessionChanged(null)
        assertEquals(InboxState(), inbox.state.value)
        owner = "second"
        inbox.onSessionChanged("second")
        inbox.show("second")
        runCurrent()

        release.complete(Unit)
        runCurrent()
        assertTrue(returned.isCompleted)
        assertEquals("second", inbox.state.value.ownerId)
        assertEquals(listOf(entry("second")), inbox.state.value.items)
        inbox.hide("second")
        assertEquals(InboxState(), inbox.state.value)
    }
}

private fun entry(id: String) = InboxEntry(
    id, NotificationType.CaseStatusChanged, "case", null,
    Instant.parse("2026-11-24T12:00:00Z"), isRead = false, reportReply = null,
)

private abstract class StubInboxApi : InboxApi {
    override suspend fun notification(ownerId: String, notificationId: String): InboxEntry = error("Unexpected lookup")
    override suspend fun markNotificationRead(ownerId: String, notificationId: String): Unit =
        error("Unexpected acknowledgement")
    override suspend fun notificationCaseRoute(ownerId: String, caseId: String, type: NotificationType): InboxCaseRoute =
        error("Unexpected case request")
}
