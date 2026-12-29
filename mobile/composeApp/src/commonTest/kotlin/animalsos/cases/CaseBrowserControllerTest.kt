package animalsos.cases

import animalsos.auth.AuthApiError
import animalsos.cache.CachedNearby
import animalsos.cache.PublicCaseCache
import animalsos.cache.PublicCaseCacheTtl
import animalsos.drafts.DraftAnimal
import animalsos.drafts.DraftSituation
import animalsos.location.GeoPoint
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.launch
import kotlinx.coroutines.test.advanceTimeBy
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import kotlinx.coroutines.withContext
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNotNull
import kotlin.test.assertNull
import kotlin.test.assertTrue
import kotlin.time.Duration.Companion.milliseconds
import kotlin.time.Duration.Companion.seconds
import kotlin.time.Instant

@OptIn(ExperimentalCoroutinesApi::class)
class CaseBrowserControllerTest {
    @Test
    fun editsAreBoundToTheVisibleVersionAndRetryTheSameMoveAfterALostReply() = runTest {
        val initial = syntheticCase("moving")
        val point = GeoPoint(0.5, 0.5)
        var shown = initial.copy(version = 1L, reporterIsNearby = true)
        val calls = mutableListOf<Pair<Long, String>>()
        val api = object : StubCaseApi() {
            override suspend fun detail(caseId: String, ownerId: String?) = shown
            override suspend fun editCase(
                ownerId: String, caseId: String, version: Long, key: String, edit: ReporterEdit,
            ): CaseDetail {
                calls += version to key
                if (calls.size == 1) {
                    shown = shown.copy(exactPoint = (edit as ReporterEdit.Move).point, version = 2)
                    error("DEMO lost response")
                }
                if (calls.size == 2) assertEquals(point, (edit as ReporterEdit.Move).point)
                if (calls.size == 3) {
                    shown = shown.copy(version = 3, assignmentId = "replacement")
                    throw AuthApiError(409, "VERSION_CONFLICT", null)
                }
                return shown
            }
        }
        var keys = 0
        val controller = CaseBrowserController(api, backgroundScope) { (++keys).toString() }
        controller.onSessionChanged("owner")
        controller.loadOwnerCase("owner", "moving")
        runCurrent()
        fun submit(edit: ReporterEdit, version: Long = 1) {
            controller.editOwnerCase("owner", "moving", version, edit)
        }
        controller.editOwnerCase("other", "moving", 1, ReporterEdit.Nearby(false))
        submit(ReporterEdit.SharePhone("incorrect", "+1234"))
        submit(ReporterEdit.Nearby(false), 9)
        submit(ReporterEdit.Move(point))
        submit(ReporterEdit.Nearby(false))
        runCurrent()
        val pending = assertNotNull(controller.ownerCase.value)
        assertTrue(pending.canRetry)
        assertEquals(point, pending.value?.exactPoint)
        controller.retryOwnerAction("owner")
        runCurrent()
        assertEquals(listOf(1L to "1", 1L to "1"), calls)
        shown = shown.copy(summary = shown.summary.copy(status = CaseStatus.Accepted), assignmentId = "first")
        controller.loadOwnerCase("owner", "moving", refresh = true)
        runCurrent()
        submit(ReporterEdit.SharePhone("other", "+1234"), 2)
        submit(ReporterEdit.SharePhone("first", "+1234"), 2)
        runCurrent()
        val conflict = assertNotNull(controller.ownerCase.value)
        assertEquals(animalsos.responder.ResponderIssue.Conflict, conflict.issue)
        assertFalse(conflict.canRetry)
        assertEquals("replacement", conflict.value?.assignmentId)
        submit(ReporterEdit.SharePhone("first", "+1234"), 3)
        submit(ReporterEdit.Nearby(false), 2)
        controller.retryOwnerAction("owner")
        runCurrent()
        assertEquals(3, calls.size)
    }

    @Test
    fun holdAfterALostPhoneShareReplyAllowsRevocationButNoNewShareOrReplay() = runTest {
        val open = syntheticCase("case")
        var current = open.copy(
            summary = open.summary.copy(status = CaseStatus.Accepted), version = 1L, assignmentId = "responder",
        )
        val edits = mutableListOf<ReporterEdit>()
        val api = object : StubCaseApi() {
            override suspend fun detail(caseId: String, ownerId: String?) = current
            override suspend fun editCase(
                ownerId: String, caseId: String, version: Long, key: String, edit: ReporterEdit,
            ): CaseDetail {
                edits += edit
                if (edit is ReporterEdit.SharePhone) {
                    current = current.copy(version = 3L, hasReporterPhone = true, coordinationReview = CoordinationReview.AssignmentHold)
                    error("DEMO lost response")
                }
                return current.copy(hasReporterPhone = false)
            }
        }
        val controller = CaseBrowserController(api, backgroundScope)
        controller.onSessionChanged("owner")
        controller.loadOwnerCase("owner", "case")
        runCurrent()
        val share = ReporterEdit.SharePhone("responder", "+1234")
        controller.editOwnerCase("owner", "case", 1L, share)
        runCurrent()
        val held = assertNotNull(controller.ownerCase.value)
        assertTrue(held.value?.assignmentOnHold == true)
        assertFalse(held.canRetry)
        assertFalse(held.recovering)
        controller.retryOwnerAction("owner")
        controller.editOwnerCase("owner", "case", 3L, share)
        controller.editOwnerCase("owner", "case", 3L, ReporterEdit.ClearPhone)
        runCurrent()
        assertEquals(listOf(share, ReporterEdit.ClearPhone), edits)
    }

    @Test
    fun ownerChangeClearsPublishedDetailAndDiscardsOutstandingPrivateReads() = runTest {
        val oldCase = syntheticCase("first-case")
        val newCase = syntheticCase("second-case")
        val oldListResult = CompletableDeferred<ReportedCasesPage>()
        val oldDetailResult = CompletableDeferred<CaseDetail>()
        val api = object : StubCaseApi() {
            override suspend fun reported(ownerId: String, cursor: String?): ReportedCasesPage =
                if (ownerId == "first") withContext(NonCancellable) { oldListResult.await() }
                else ReportedCasesPage(listOf(ReportedCase(newCase.summary, null)), null)

            override suspend fun detail(caseId: String, ownerId: String?): CaseDetail =
                if (ownerId == "first") withContext(NonCancellable) { oldDetailResult.await() }
                else newCase
        }
        val controller = CaseBrowserController(api, backgroundScope)
        controller.onSessionChanged("first")
        controller.rememberPublishedCase("first", oldCase)
        assertEquals(oldCase, controller.ownerCase.value?.value)
        controller.loadReported("first")
        controller.loadOwnerCase("first", oldCase.summary.id, refresh = true)
        runCurrent()
        assertTrue(controller.reported.value.loading)

        controller.onSessionChanged("second")
        assertNull(controller.ownerCase.value)
        assertTrue(controller.reported.value.items.isEmpty())
        controller.rememberPublishedCase("first", oldCase)
        assertNull(controller.ownerCase.value)

        controller.loadReported("second")
        controller.loadOwnerCase("second", newCase.summary.id)
        runCurrent()
        val oldEntry = ReportedCase(oldCase.summary, CoordinationReview.RestrictedReview)
        oldListResult.complete(ReportedCasesPage(listOf(oldEntry), null))
        oldDetailResult.complete(oldCase)
        runCurrent()

        assertEquals("second", controller.reported.value.contextId)
        assertEquals(listOf(ReportedCase(newCase.summary, null)), controller.reported.value.items)
        assertEquals("second", controller.ownerCase.value?.ownerId)
        assertEquals(newCase, controller.ownerCase.value?.value)
    }

    @Test
    fun reporterContactsUseTheCaseRegionAndCanRetryAndPageWithoutChangingTheDirectory() = runTest {
        var current = syntheticCase("case").copy(regionId = "case-region", responseState = CaseResponseState.NoCandidates)
        val first = syntheticContact("first")
        val second = syntheticContact("second")
        val requests = mutableListOf<Pair<String, String?>>()
        var offline = true
        val api = object : StubCaseApi() {
            override suspend fun detail(caseId: String, ownerId: String?): CaseDetail = current

            override suspend fun contacts(regionId: String, cursor: String?): ContactsPage {
                requests += regionId to cursor
                if (regionId == "directory-region") return ContactsPage(emptyList(), null)
                if (offline) error("Offline")
                return if (cursor == null) ContactsPage(listOf(first), "next") else ContactsPage(listOf(second), null)
            }
        }
        val controller = CaseBrowserController(api, backgroundScope)
        controller.onSessionChanged("owner")
        controller.loadContacts("directory-region")
        controller.loadOwnerCase("owner", "case")
        runCurrent()
        assertTrue(controller.ownerContacts.value.failed)
        assertFalse(controller.ownerContacts.value.loaded)
        assertTrue(controller.ownerContacts.value.items.isEmpty())
        assertEquals(CaseResponseState.NoCandidates, controller.ownerCase.value?.value?.responseState)

        offline = false
        controller.loadOwnerContacts("owner", "case")
        runCurrent()
        assertEquals(listOf(first), controller.ownerContacts.value.items)
        controller.loadOwnerContacts("owner", "case", append = true)
        runCurrent()
        assertEquals(listOf(first, second), controller.ownerContacts.value.items)
        assertEquals(
            listOf("directory-region" to null, "case-region" to null, "case-region" to null, "case-region" to "next"),
            requests,
        )
        assertEquals("directory-region", controller.contacts.value.contextId)
        assertTrue(controller.contacts.value.items.isEmpty())

        current = current.copy(
            summary = current.summary.copy(status = CaseStatus.Accepted),
            responseState = CaseResponseState.Assigned,
        )
        controller.onForeground()
        runCurrent()
        assertTrue(controller.ownerContacts.value.items.isEmpty())
        assertNull(controller.ownerContacts.value.contextId)
        assertEquals(4, requests.size)
    }

    @Test
    fun reporterContactsIgnorePreviousOwnerRequestsEvenWhenTheDirectoryReadCompletesLate() = runTest {
        val old = syntheticCase("old-case").copy(regionId = "old-region", responseState = CaseResponseState.NoCandidates)
        val new = syntheticCase("new-case").copy(
            regionId = "new-region",
            responseState = CaseResponseState.WaitingForAcceptance,
        )
        val oldResult = CompletableDeferred<ContactsPage>()
        val currentContact = syntheticContact("current")
        val requests = mutableListOf<String>()
        val api = object : StubCaseApi() {
            override suspend fun detail(caseId: String, ownerId: String?): CaseDetail =
                if (ownerId == "first") old else new

            override suspend fun contacts(regionId: String, cursor: String?): ContactsPage {
                requests += regionId
                return if (regionId == "old-region") withContext(NonCancellable) { oldResult.await() }
                else ContactsPage(listOf(currentContact), null)
            }
        }
        val controller = CaseBrowserController(api, backgroundScope)
        controller.onSessionChanged("first")
        controller.loadOwnerCase("first", "old-case")
        runCurrent()
        assertTrue(controller.ownerContacts.value.loading)

        controller.onSessionChanged("second")
        assertNull(controller.ownerContacts.value.contextId)
        controller.loadOwnerCase("second", "new-case")
        runCurrent()
        oldResult.complete(ContactsPage(listOf(syntheticContact("stale")), null))
        controller.loadOwnerContacts("first", "old-case")
        controller.loadOwnerContacts("second", "old-case")
        runCurrent()
        assertEquals(listOf("old-region", "new-region"), requests)
        assertEquals("new-case", controller.ownerContacts.value.contextId)
        assertEquals(listOf(currentContact), controller.ownerContacts.value.items)

        controller.clearOwnerCase("second", "new-case")
        assertNull(controller.ownerContacts.value.contextId)
        assertTrue(controller.ownerContacts.value.items.isEmpty())
    }

    @Test
    fun publicSelectionUsesGuestDetailEvenForSignedInOwner() = runTest {
        val selected = syntheticCase("public-case")
        val api = object : StubCaseApi() {
            override suspend fun nearby(viewport: CaseViewport?, cursor: String?, filters: NearbyFilters) =
                CasesPage(listOf(selected.summary), null)

            override suspend fun detail(caseId: String, ownerId: String?): CaseDetail {
                assertEquals(selected.summary.id, caseId)
                assertNull(ownerId)
                return selected
            }
        }
        val controller = CaseBrowserController(api, backgroundScope)
        controller.onSessionChanged("owner")
        controller.loadNearby()
        runCurrent()
        controller.loadPublicCase(selected.summary.id)
        runCurrent()

        assertEquals(selected.summary, controller.publicCase.value?.value)
        assertNull(controller.ownerCase.value)
    }

    @Test
    fun pairChangeClearsReporterAssignmentAndReadsCurrentCaseBeforeShowingItAgain() = runTest {
        val open = syntheticCase("case")
        val assigned = open.copy(
            summary = open.summary.copy(status = CaseStatus.Accepted),
            assignmentId = "assignment",
            assignedResponderId = "other-user",
        )
        var current = assigned
        var reads = 0
        val api = object : StubCaseApi() {
            override suspend fun detail(caseId: String, ownerId: String?): CaseDetail {
                reads++
                return current
            }

            override suspend fun reported(ownerId: String, cursor: String?): ReportedCasesPage =
                ReportedCasesPage(listOf(ReportedCase(current.summary, current.coordinationReview)), null)
        }
        val controller = CaseBrowserController(api, backgroundScope)
        controller.onSessionChanged("owner")
        controller.loadOwnerCase("owner", open.summary.id)
        controller.loadReported("owner")
        runCurrent()
        assertEquals("other-user", controller.blockCounterpart("owner", open.summary.id))
        assertNull(controller.blockCounterpart("other-owner", open.summary.id))
        assertNull(controller.blockCounterpart("owner", "other-case"))

        controller.onBlockChanging("owner", true)
        assertNull(controller.ownerCase.value?.value)
        assertTrue(controller.reported.value.items.isEmpty())
        assertNull(controller.blockCounterpart("owner", open.summary.id))
        controller.onForeground()
        runCurrent()
        assertEquals(1, reads)

        current = open
        controller.onBlockChanging("owner", false)
        runCurrent()
        assertEquals(open, controller.ownerCase.value?.value)
        assertEquals(CaseStatus.Open, controller.reported.value.items.single().summary.status)
        assertNull(controller.blockCounterpart("owner", open.summary.id))
    }

    @Test
    fun assignedReporterCanRequestCancellationButCannotCompleteAndReplaysAfterRefresh() = runTest {
        val initial = syntheticCase("assigned-case")
        val detail = initial.copy(summary = initial.summary.copy(status = CaseStatus.Accepted), version = 7)
        val calls = mutableListOf<String>()
        val note = assertNotNull(CaseActionNote.create(" DEMO reason "))
        val receipt = CaseReviewReceipt("review", CaseReviewType.Cancellation, detail.summary.updatedAt)
        val api = object : StubCaseApi() {
            override suspend fun detail(caseId: String, ownerId: String?): CaseDetail {
                calls += "read:$caseId"
                return detail
            }

            override suspend fun mutate(
                ownerId: String, caseId: String, version: Long, key: String, action: CaseAction, reporter: Boolean,
            ): CaseActionResult {
                assertTrue(reporter)
                assertEquals(CaseAction.Cancel(CaseCancelReason.Mistake, note), action)
                calls += "cancel:$caseId:$version:$key"
                if (calls.size == 2) error("Lost receipt")
                return CaseActionResult.Review(receipt)
            }
        }
        val controller = CaseBrowserController(api, backgroundScope) { "cancel-key" }
        controller.onSessionChanged("owner")
        controller.loadOwnerCase("owner", detail.summary.id)
        runCurrent()
        controller.actOnOwnerCase("owner", CaseAction.Complete(CaseOutcome.NotFound, note))
        assertEquals(listOf("read:assigned-case"), calls)

        controller.actOnOwnerCase("owner", CaseAction.Cancel(CaseCancelReason.Mistake, note))
        assertNull(controller.ownerCase.value?.value)
        runCurrent()
        assertTrue(assertNotNull(controller.ownerCase.value).canRetry)
        controller.retryOwnerAction("owner")
        runCurrent()
        assertEquals(
            listOf("read:assigned-case", "cancel:assigned-case:7:cancel-key", "read:assigned-case",
                "cancel:assigned-case:7:cancel-key", "read:assigned-case"),
            calls,
        )
        val current = assertNotNull(controller.ownerCase.value)
        assertEquals(receipt, current.receipt)
        assertEquals(CaseStatus.Accepted, current.value?.summary?.status)
        assertFalse(current.canRetry)
    }

    @Test
    fun listAndDetailPollOnlyWhileVisibleAndRecoverWithoutClosingSelection() = runTest {
        val item = syntheticCase("public")
        val foreground = MutableStateFlow(false)
        var listReads = 0
        var detailReads = 0
        var offline = false
        val api = object : StubCaseApi() {
            override suspend fun nearby(viewport: CaseViewport?, cursor: String?, filters: NearbyFilters): CasesPage {
                listReads++
                if (offline) error("Offline")
                return CasesPage(listOf(item.summary), null)
            }

            override suspend fun detail(caseId: String, ownerId: String?): CaseDetail {
                detailReads++
                if (offline) error("Offline")
                return item
            }
        }
        val controller = CaseBrowserController(api, backgroundScope, listInterval = 3.seconds, detailInterval = 1.seconds)
        val list = backgroundScope.launch { controller.watchNearby(foreground) }
        runCurrent()
        assertEquals(0, listReads)
        foreground.value = true
        runCurrent()
        controller.selectPublicCase("public")
        val detail = backgroundScope.launch { controller.watchPublicCase("public", foreground) }
        runCurrent()
        offline = true
        advanceTimeBy(3_000)
        runCurrent()
        assertEquals(3, detailReads)
        assertEquals(2, listReads)
        assertTrue(controller.nearby.value.cached)
        assertTrue(assertNotNull(controller.publicCase.value).cached)
        foreground.value = false
        runCurrent()
        advanceTimeBy(30_000)
        assertEquals(3, detailReads)
        assertEquals(2, listReads)
        offline = false
        foreground.value = true
        runCurrent()
        assertEquals(4, detailReads)
        assertEquals(3, listReads)
        assertEquals("public", controller.publicCase.value?.id)
        assertFalse(assertNotNull(controller.publicCase.value).cached)
        list.cancel()
        detail.cancel()
        runCurrent()
        advanceTimeBy(30_000)
        assertEquals(4, detailReads)
        assertEquals(3, listReads)
    }

    @Test
    fun newSearchAndResetDiscardLatePagesAndClearTheOldSelection() = runTest {
        val areaA = CaseViewport(1.0, 1.0, 2.0, 2.0)
        val areaB = CaseViewport(2.0, 2.0, 3.0, 3.0)
        val broad = syntheticCase("broad").summary
        val local = syntheticCase("local").summary
        val oldSearch = CompletableDeferred<CasesPage>()
        val oldAppend = CompletableDeferred<CasesPage>()
        val requests = mutableListOf<Pair<CaseViewport?, String?>>()
        val api = object : StubCaseApi() {
            override suspend fun nearby(viewport: CaseViewport?, cursor: String?, filters: NearbyFilters): CasesPage {
                requests += viewport to cursor
                return when {
                    viewport == null -> CasesPage(listOf(broad), "broad-cursor")
                    viewport == areaA -> withContext(NonCancellable) { oldSearch.await() }
                    cursor == null -> CasesPage(listOf(local), "area-b-cursor")
                    else -> withContext(NonCancellable) { oldAppend.await() }
                }
            }
        }
        val controller = CaseBrowserController(api, backgroundScope)
        controller.loadNearby()
        runCurrent()
        controller.selectPublicCase(broad.id)
        controller.searchNearby(areaA)
        assertTrue(controller.nearby.value.items.isEmpty())
        assertNull(controller.publicCase.value)
        runCurrent()
        controller.searchNearby(areaB)
        runCurrent()
        controller.selectPublicCase(local.id)
        controller.loadNearby(append = true)
        runCurrent()
        oldSearch.complete(CasesPage(listOf(syntheticCase("stale-search").summary), "stale-cursor"))
        runCurrent()
        assertEquals(listOf(local), controller.nearby.value.items)
        assertEquals(local.id, controller.publicCase.value?.id)

        controller.searchNearby(null)
        assertNull(controller.publicCase.value)
        runCurrent()
        oldAppend.complete(CasesPage(listOf(syntheticCase("stale-append").summary), null))
        runCurrent()
        assertNull(controller.nearbyViewport.value)
        assertEquals(listOf(broad), controller.nearby.value.items)
        assertEquals("broad-cursor", controller.nearby.value.nextCursor)
        assertEquals(listOf(null to null, areaA to null, areaB to null, areaB to "area-b-cursor", null to null), requests)
    }

    @Test
    fun retryAndForegroundRefreshUseTheAppliedAreaAndTheServersCurrentCursors() = runTest {
        val area = CaseViewport(1.0, 1.0, 2.0, 2.0)
        val foreground = MutableStateFlow(false)
        val requests = mutableListOf<Pair<CaseViewport?, String?>>()
        var revision = 1
        val api = object : StubCaseApi() {
            override suspend fun nearby(viewport: CaseViewport?, cursor: String?, filters: NearbyFilters): CasesPage {
                requests += viewport to cursor
                return if (cursor == null) {
                    CasesPage(listOf(syntheticCase("first-$revision").summary), "next-$revision")
                } else {
                    if (revision == 1) error("Offline")
                    assertEquals("next-$revision", cursor)
                    CasesPage(listOf(syntheticCase("second-$revision").summary), null)
                }
            }
        }
        val controller = CaseBrowserController(api, backgroundScope)
        backgroundScope.launch { controller.watchNearby(foreground) }
        controller.onSessionChanged("first-owner")
        controller.searchNearby(area)
        runCurrent()
        controller.loadNearby(append = true)
        runCurrent()
        assertTrue(controller.nearby.value.failed)
        assertTrue(controller.nearby.value.retryAppend)
        assertEquals(listOf("first-1"), controller.nearby.value.items.map { it.id })

        revision = 2
        controller.loadNearby(append = controller.nearby.value.retryAppend)
        runCurrent()
        assertFalse(controller.nearby.value.cached)
        assertEquals(listOf("first-2", "second-2"), controller.nearby.value.items.map { it.id })

        controller.onSessionChanged("second-owner")
        revision = 3
        foreground.value = true
        runCurrent()
        assertEquals(area, controller.nearbyViewport.value)
        assertEquals(listOf("first-3", "second-3"), controller.nearby.value.items.map { it.id })
        revision = 4
        controller.onForeground()
        runCurrent()
        assertEquals(listOf("first-4", "second-4"), controller.nearby.value.items.map { it.id })
        assertTrue(requests.all { it.first == area })
        assertEquals(listOf(null, "next-1", null, "next-2", null, "next-3", null, "next-4"), requests.map { it.second })
    }

    @Test
    fun scopedResultsAndFailuresLeaveTheUnfilteredDiskPreviewForReset() = runTest {
        val area = CaseViewport(1.0, 1.0, 2.0, 2.0)
        val broad = syntheticCase("stored-broad").summary
        val local = syntheticCase("local").summary
        val fresh = syntheticCase("fresh-broad").summary
        val time = Instant.parse("2026-11-25T01:00:00Z")
        var disk: CachedNearby? = CachedNearby(listOf(broad), time)
        var reads = 0
        var writes = 0
        val cache = object : PublicCaseCache {
            override suspend fun readNearby(): CachedNearby? {
                reads++
                return disk
            }
            override suspend fun writeNearby(items: List<CaseSummary>, storedAt: Instant) {
                writes++
                disk = CachedNearby(items, storedAt)
            }
            override suspend fun clearNearby() { disk = null }
        }
        var failure: Exception? = IllegalStateException("Offline")
        val api = object : StubCaseApi() {
            override suspend fun nearby(viewport: CaseViewport?, cursor: String?, filters: NearbyFilters): CasesPage {
                failure?.let { throw it }
                return CasesPage(listOf(if (viewport == null) fresh else local), null)
            }
        }
        val controller = CaseBrowserController(api, backgroundScope, cache, now = { time })
        controller.searchNearby(area)
        runCurrent()
        assertTrue(controller.nearby.value.failed)
        assertTrue(controller.nearby.value.items.isEmpty())
        assertFalse(controller.nearby.value.cached)
        failure = null
        controller.loadNearby()
        runCurrent()
        assertEquals(listOf(local), controller.nearby.value.items)
        failure = AuthApiError(409, "ZOOM_IN_REQUIRED", null)
        controller.loadNearby()
        runCurrent()
        assertTrue(controller.nearby.value.zoomInRequired)
        assertTrue(controller.nearby.value.items.isEmpty())
        failure = AuthApiError(409, "OTHER_CONFLICT", null)
        controller.loadNearby()
        runCurrent()
        assertFalse(controller.nearby.value.zoomInRequired)
        assertEquals(0, reads)
        assertEquals(0, writes)
        assertEquals(listOf(broad), disk?.items)

        failure = IllegalStateException("Offline")
        controller.searchNearby(null)
        runCurrent()
        assertTrue(controller.nearby.value.cached)
        assertEquals(1, reads)
        assertEquals(listOf(broad), controller.nearby.value.items)
        failure = null
        controller.loadNearby()
        runCurrent()
        assertFalse(controller.nearby.value.failed)
        assertFalse(controller.nearby.value.cached)
        assertEquals(listOf(fresh), controller.nearby.value.items)
        assertEquals(listOf(fresh), disk?.items)
        assertEquals(1, writes)
    }

    @Test
    fun diskPreviewExpiresOnScreenAndAuthorizationDenialErasesIt() = runTest {
        val item = syntheticCase("public").summary
        val time = Instant.parse("2026-11-25T01:00:00Z")
        var disk: CachedNearby? = CachedNearby(listOf(item), time - PublicCaseCacheTtl + 1.seconds)
        val cache = object : PublicCaseCache {
            override suspend fun readNearby() = disk
            override suspend fun writeNearby(items: List<CaseSummary>, storedAt: Instant) { disk = CachedNearby(items, storedAt) }
            override suspend fun clearNearby() { disk = null }
        }
        var denied = false
        val api = object : StubCaseApi() {
            override suspend fun nearby(viewport: CaseViewport?, cursor: String?, filters: NearbyFilters): CasesPage {
                if (denied) throw AuthApiError(403, null, null)
                error("Offline")
            }
        }
        val controller = CaseBrowserController(api, backgroundScope, cache, now = { time + testScheduler.currentTime.milliseconds })
        controller.loadNearby()
        runCurrent()
        assertTrue(controller.nearby.value.cached)
        assertEquals(listOf(item), controller.nearby.value.items)
        advanceTimeBy(1_000)
        runCurrent()
        assertTrue(controller.nearby.value.items.isEmpty())
        denied = true
        controller.loadNearby()
        runCurrent()
        assertFalse(controller.nearby.value.cached)
        assertNull(disk)
    }

    @Test
    fun privateDetailLeavesNoLocationOrMutationOnNetworkFailureOrAccessLoss() = runTest {
        val item = syntheticCase("private").copy(version = 3)
        var reads = 0
        var writes = 0
        val note = assertNotNull(CaseActionNote.create("DEMO"))
        val api = object : StubCaseApi() {
            override suspend fun detail(caseId: String, ownerId: String?): CaseDetail = when (++reads) {
                1 -> item
                2 -> error("Offline")
                else -> throw AuthApiError(403, null, null)
            }

            override suspend fun mutate(
                ownerId: String, caseId: String, version: Long, key: String, action: CaseAction, reporter: Boolean,
            ): CaseActionResult {
                writes++
                error("Unexpected write")
            }
        }
        val controller = CaseBrowserController(api, backgroundScope, detailInterval = 1.seconds)
        controller.onSessionChanged("owner")
        backgroundScope.launch { controller.watchOwnerCase("owner", "private", MutableStateFlow(true)) }
        runCurrent()
        assertNotNull(controller.ownerCase.value?.value?.exactPoint)
        advanceTimeBy(1_000)
        runCurrent()
        assertNull(controller.ownerCase.value?.value)
        controller.actOnOwnerCase("owner", CaseAction.Cancel(CaseCancelReason.Mistake, note))
        advanceTimeBy(2_000)
        runCurrent()
        assertEquals(animalsos.responder.ResponderIssue.Forbidden, controller.ownerCase.value?.issue)
        assertNull(controller.ownerCase.value?.value)
        assertEquals(0, writes)
    }

    private fun syntheticContact(id: String): RegionalContact = RegionalContact(
        id = id,
        name = "DEMO contact",
        organizationName = null,
        phone = null,
        url = "https://example.invalid",
        hours = emptyList(),
        isExpired = false,
        expiresAt = Instant.parse("2026-11-30T12:00:00Z"),
    )

    private fun syntheticCase(id: String): CaseDetail {
        val observedAt = Instant.parse("2026-01-01T12:00:00Z")
        return CaseDetail(
            summary = CaseSummary(
                id, DraftAnimal.Dog, DraftSituation.Injured, CaseStatus.Open, observedAt, observedAt,
                approximatePoint = GeoPoint(1.0, 1.0), district = null,
            ),
            description = "DEMO private details",
            exactPoint = GeoPoint(1.1, 1.1),
        )
    }

}
