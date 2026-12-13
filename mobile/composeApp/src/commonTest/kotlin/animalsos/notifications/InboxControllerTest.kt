package animalsos.notifications

import animalsos.auth.AuthApiError
import animalsos.cases.CaseStatus
import animalsos.cache.CachedInbox
import animalsos.cache.InboxCacheTtl
import animalsos.cache.InboxPreviewCache
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.test.advanceTimeBy
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import kotlinx.coroutines.withContext
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNull
import kotlin.test.assertTrue
import kotlin.time.Duration.Companion.milliseconds
import kotlin.time.Duration.Companion.seconds
import kotlin.time.Instant

@OptIn(ExperimentalCoroutinesApi::class)
class InboxControllerTest {
    @Test
    fun recreationUsesOnlyTheNoticeAndRechecksAccessWithoutAcknowledgingIt() = runTest {
        val notice = entry("00000000-0000-4000-8000-000000000001")
        var owner = "first"
        var lookups = 0
        var grants = 0
        val api = object : StubInboxApi() {
            override suspend fun notifications(ownerId: String, cursor: String?) = InboxPage(listOf(notice), null)
            override suspend fun notification(ownerId: String, notificationId: String): InboxEntry {
                assertEquals(notice.id, notificationId)
                lookups++
                return notice
            }
            override suspend fun notificationCaseRoute(ownerId: String, caseId: String, type: NotificationType) =
                when (++grants) {
                    1 -> InboxCaseRoute.Reporter
                    2 -> InboxCaseRoute.Responder
                    else -> throw AuthApiError(403, null, null)
                }
        }
        val inbox = InboxController(api, backgroundScope) { owner }
        inbox.show(owner, "malformed")
        runCurrent()
        inbox.openCase(owner, notice.id)
        runCurrent()
        assertEquals(InboxCaseRoute.Reporter, inbox.state.value.openedCase?.route)
        val saved = inbox.savedNotificationId(owner)
        assertEquals(notice.id, saved)
        assertNull(inbox.savedNotificationId("second"))
        inbox.hide(owner)
        inbox.show(owner, saved)
        assertNull(inbox.state.value.openedCase)
        assertEquals(saved, inbox.savedNotificationId(owner))
        inbox.hide(owner)
        inbox.show(owner, saved)
        runCurrent()
        assertEquals(InboxCaseRoute.Responder, inbox.state.value.openedCase?.route)
        assertFalse(inbox.state.value.items.single().isRead)
        inbox.hide(owner)
        inbox.show(owner, saved)
        runCurrent()
        assertEquals(InboxIssue.Link(notice.id, inaccessible = true), inbox.state.value.issue)
        assertNull(inbox.state.value.openedCase)
        assertNull(inbox.savedNotificationId(owner))
        owner = "second"
        inbox.onSessionChanged(owner)
        inbox.show("first", saved)
        runCurrent()
        assertEquals(InboxState(), inbox.state.value)
        assertEquals(2, lookups)
        assertEquals(3, grants)
    }

    @Test
    fun newerPushWinsAndBackDiscardsEvenAnInterruptedLookup() = runTest {
        val saved = "00000000-0000-4000-8000-000000000001"
        val newer = "00000000-0000-4000-8000-000000000002"
        val release = CompletableDeferred<Unit>()
        val calls = mutableListOf<String>()
        val api = object : StubInboxApi() {
            override suspend fun notifications(ownerId: String, cursor: String?) = InboxPage(listOf(entry(saved)), null)
            override suspend fun notification(ownerId: String, notificationId: String): InboxEntry {
                calls += notificationId
                if (notificationId == saved) withContext(NonCancellable) { release.await() }
                return entry(notificationId)
            }
            override suspend fun notificationCaseRoute(ownerId: String, caseId: String, type: NotificationType) =
                InboxCaseRoute.Reporter
        }
        val inbox = InboxController(api, backgroundScope) { "owner" }
        inbox.openNotification("owner", newer)
        inbox.show("owner", saved)
        runCurrent()
        assertEquals(listOf(newer), calls)
        assertEquals(newer, inbox.savedNotificationId("owner"))
        inbox.closeCase("owner")
        assertNull(inbox.savedNotificationId("owner"))
        assertNull(inbox.state.value.openedCase)
        inbox.hide("owner")
        inbox.show("owner", saved)
        runCurrent()
        assertEquals(listOf(newer, saved), calls)
        inbox.closeCase("owner")
        release.complete(Unit)
        runCurrent()
        assertNull(inbox.savedNotificationId("owner"))
        assertNull(inbox.state.value.openedCase)
        assertTrue(inbox.state.value.loaded)
        assertFalse(inbox.state.value.working)
    }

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
    fun staleEligibilityShowsLatestStatusWithoutRoutingOrMarkingRead() = runTest {
        val queued = entry("notice").copy(type = NotificationType.EligibleCaseOpened)
        var latest = queued.copy(caseId = null, eligibilityCaseStatus = CaseStatus.Accepted)
        var lookups = 0
        val api = object : StubInboxApi() {
            override suspend fun notifications(ownerId: String, cursor: String?) = InboxPage(listOf(queued), null)
            override suspend fun notification(ownerId: String, notificationId: String): InboxEntry {
                assertEquals(queued.id, notificationId)
                lookups++
                return latest
            }
        }
        val inbox = InboxController(api, backgroundScope) { "owner" }
        inbox.show("owner")
        runCurrent()
        inbox.openCase("owner", queued.id)
        runCurrent()
        assertEquals(latest, inbox.state.value.items.single())
        assertNull(inbox.state.value.openedCase)

        latest = latest.copy(eligibilityCaseStatus = CaseStatus.Completed)
        inbox.openNotification("owner", queued.id)
        runCurrent()
        assertEquals(latest, inbox.state.value.items.single())
        assertNull(inbox.state.value.openedCase)
        assertFalse(inbox.state.value.items.single().isRead)
        assertEquals(2, lookups)
    }

    @Test
    fun offlinePaginationKeepsSafePreviewsAndRetryRevalidatesTheList() = runTest {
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
        val time = Instant.parse("2026-11-25T10:00:00Z")
        val inbox = InboxController(api, backgroundScope, now = { time + testScheduler.currentTime.milliseconds }) { "owner" }
        inbox.show("owner")
        runCurrent()
        assertEquals(listOf(first), inbox.state.value.items)
        assertEquals(time, inbox.state.value.refreshedAt)
        advanceTimeBy(30_000)

        inbox.load("owner", append = true)
        runCurrent()
        assertEquals(InboxIssue.Page(append = false), inbox.state.value.issue)
        assertEquals(listOf(first.copy(caseId = null)), inbox.state.value.items)
        assertTrue(inbox.state.value.cached)
        assertEquals(time, inbox.state.value.refreshedAt)
        assertNull(inbox.state.value.nextCursor)

        inbox.load("owner", append = true)
        runCurrent()
        assertEquals(listOf(first.copy(caseId = null), next), inbox.state.value.items)
        assertEquals(time + 30.seconds, inbox.state.value.refreshedAt)
        assertNull(inbox.state.value.nextCursor)

        inbox.load("owner")
        runCurrent()
        assertEquals(listOf(latest), inbox.state.value.items)
        assertEquals(listOf(null, "next-page", null, null), calls)
    }

    @Test
    fun restoredOfflinePreviewHasNoRoutesOrMutationsAndExpiresBeforeRevocation() = runTest {
        val time = Instant.parse("2026-11-25T10:00:00Z")
        val old = entry("notice").copy(reportId = "report", reportReply = ReportReply.ActionTaken)
        var disk: CachedInbox? = CachedInbox(listOf(old), time - InboxCacheTtl + 1.seconds)
        val cache = object : InboxPreviewCache {
            override suspend fun read(ownerId: String) = disk
            override suspend fun write(ownerId: String, items: List<InboxEntry>, storedAt: Instant) { disk = CachedInbox(items, storedAt) }
            override suspend fun clear(ownerId: String) { disk = null }
        }
        var denied = false
        var calls = 0
        val api = object : StubInboxApi() {
            override suspend fun notifications(ownerId: String, cursor: String?): InboxPage {
                calls++
                if (denied) throw AuthApiError(403, null, null)
                error("Offline")
            }
        }
        val inbox = InboxController(api, backgroundScope, cache, now = { time + testScheduler.currentTime.milliseconds }) { "owner" }
        inbox.show("owner")
        runCurrent()
        val state = inbox.state.value
        assertTrue(state.cached)
        assertEquals(time - InboxCacheTtl + 1.seconds, state.refreshedAt)
        assertEquals(old.copy(caseId = null, reportId = null, reportReply = null), state.items.single())
        inbox.openCase("owner", old.id)
        inbox.markRead("owner", old.id)
        runCurrent()
        assertEquals(state, inbox.state.value)
        advanceTimeBy(1_000)
        runCurrent()
        assertTrue(inbox.state.value.items.isEmpty())
        assertNull(inbox.state.value.refreshedAt)
        denied = true
        inbox.load("owner")
        runCurrent()
        assertNull(disk)
        assertEquals(403, (inbox.state.value.issue as InboxIssue.Page).deniedStatus)
        denied = false
        inbox.load("owner")
        runCurrent()
        assertTrue(inbox.state.value.items.isEmpty())
        assertFalse(inbox.state.value.cached)
        assertEquals(3, calls)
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
        assertTrue(inbox.state.value.markingRead)
        assertNull(inbox.savedNotificationId("owner"))
        runCurrent()
        assertFalse(inbox.state.value.markingRead)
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
