package animalsos.cases

import animalsos.auth.AuthApiError
import animalsos.auth.configureAuthClient
import animalsos.cases.HttpFixtures.assignee
import animalsos.cases.HttpFixtures.caseId
import animalsos.cases.HttpFixtures.draft
import animalsos.cases.HttpFixtures.draftId
import animalsos.cases.HttpFixtures.features
import animalsos.cases.HttpFixtures.observedAt
import animalsos.cases.HttpFixtures.otherOwner
import animalsos.cases.HttpFixtures.ownerId
import animalsos.cases.HttpFixtures.participant
import animalsos.cases.HttpFixtures.regionId
import animalsos.cases.HttpFixtures.summary
import animalsos.drafts.DraftAnimal
import animalsos.drafts.DraftSituation
import animalsos.location.GeoPoint
import animalsos.network.CaseResponseError
import io.ktor.client.HttpClient
import io.ktor.client.engine.mock.MockEngine
import io.ktor.client.engine.mock.respond
import io.ktor.http.HttpHeaders
import io.ktor.http.HttpMethod
import io.ktor.http.HttpStatusCode
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertFalse
import kotlin.test.assertNull
import kotlin.test.assertTrue
import kotlin.time.Instant
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.test.runTest

class HttpCaseReadTest {
    @Test
    fun publicRequestsUseAnonymousSafeProjectionsAndEncodedViewport() = runTest {
        var detailRequests = 0
        val engine = MockEngine { request ->
            assertNull(request.headers[HttpHeaders.Authorization])
            assertEquals("no-store", request.headers[HttpHeaders.CacheControl])
            when (request.url.encodedPath) {
                "/api/v1/cases" -> {
                    if (request.url.parameters.names().isEmpty()) return@MockEngine respond("""{"items":[],"next_cursor":null}""")
                    assertEquals(setOf("bbox", "cursor", "animal_type", "status", "situation"), request.url.parameters.names())
                    assertEquals("dog", request.url.parameters["animal_type"])
                    assertEquals("open", request.url.parameters["status"])
                    assertEquals("injured", request.url.parameters["situation"])
                    assertEquals("22.0,11.0,22.5,11.5", request.url.parameters["bbox"])
                    assertEquals("opaque cursor/+?", request.url.parameters["cursor"])
                    respond("""{"items":[${summary()}],"next_cursor":"another_cursor"}""")
                }
                "/api/v1/cases/$caseId" -> {
                    detailRequests++
                    assertEquals(emptySet(), request.url.parameters.names())
                    if (detailRequests == 1) respond(summary(point = "null")) else respond(participant())
                }
                else -> error("Unexpected case API route")
            }
        }
        HttpClient(engine) { configureAuthClient() }.use { client ->
            val api = features(client).cases
            assertTrue(api.nearby().items.isEmpty())
            val page = api.nearby(
                CaseViewport(22.0, 11.0, 22.5, 11.5), "opaque cursor/+?",
                NearbyFilters(DraftAnimal.Dog, CaseStatus.Open, DraftSituation.Injured),
            )
            assertEquals(GeoPoint(11.2, 22.3), page.items.single().approximatePoint)
            assertEquals("another_cursor", page.nextCursor)
            val detail = api.detail(caseId)
            assertNull(detail.summary.approximatePoint)
            assertNull(detail.description)
            assertNull(detail.exactPoint)
            assertNull(detail.version)
            assertNull(detail.regionId)
            assertNull(detail.responseState)
            assertFailsWith<CaseResponseError> { api.detail(caseId) }
        }
    }

    @Test
    fun candidateSearchUsesOnlyAnApproximateAnonymousPointAndSafeRows() = runTest {
        var requests = 0
        val engine = MockEngine { request ->
            requests++
            assertEquals("/api/v1/cases/possible-duplicates", request.url.encodedPath)
            assertEquals(HttpMethod.Get, request.method)
            assertNull(request.headers[HttpHeaders.Authorization])
            assertEquals("no-store", request.headers[HttpHeaders.CacheControl])
            assertEquals("dog", request.url.parameters["animal_type"])
            assertEquals("22.346,11.234", request.url.parameters["near"])
            assertEquals("opaque next", request.url.parameters["cursor"])
            val result = if (requests == 1) summary() else participant()
            respond("""{"items":[$result],"next_cursor":null}""")
        }
        HttpClient(engine) { configureAuthClient() }.use { client ->
            val api = features(client).cases
            val exactPoint = GeoPoint(11.2345, 22.3456)
            val page = api.possibleDuplicates(DraftAnimal.Dog, exactPoint, "opaque next")
            assertEquals(caseId, page.items.single().id)
            assertFailsWith<CaseResponseError> {
                api.possibleDuplicates(DraftAnimal.Dog, exactPoint, "opaque next")
            }
        }
    }

    @Test
    fun reportedViewsRequireTheCurrentOwnerAndMatchingParticipantRows() = runTest {
        var requests = 0
        val engine = MockEngine { request ->
            requests++
            assertEquals("Bearer demo-case-access", request.headers[HttpHeaders.Authorization])
            assertEquals("no-store", request.headers[HttpHeaders.CacheControl])
            when (request.url.encodedPath) {
                "/api/v1/me/cases" -> {
                    assertEquals("reported", request.url.parameters["scope"])
                    assertEquals("current_page", request.url.parameters["cursor"])
                    val reporter = if (requests == 1) ownerId else otherOwner
                    respond("""{"scope":"reported","items":[${participant(reporter)}],"next_cursor":null}""")
                }
                "/api/v1/cases/$caseId" -> {
                    if (requests == 3) respond(participant()) else respond(participant(id = draftId))
                }
                else -> error("Unexpected case API route")
            }
        }
        HttpClient(engine) { configureAuthClient() }.use { client ->
            val api = features(client).cases
            val denied = assertFailsWith<AuthApiError> { api.reported(otherOwner) }
            assertEquals(401, denied.status)
            assertEquals(0, requests)

            val row = api.reported(ownerId, "current_page").items.single()
            assertEquals(caseId, row.summary.id)
            assertNull(row.coordinationReview)
            assertFailsWith<CaseResponseError> { api.reported(ownerId, "current_page") }
            assertEquals("DEMO landmark", api.detail(caseId, ownerId).privateLandmark)
            assertFailsWith<CaseResponseError> { api.detail(caseId, ownerId) }
            assertFailsWith<IllegalArgumentException> { api.detail("../cases?owner=$otherOwner") }
            assertEquals(4, requests)
        }
    }

    @Test
    fun restrictedPublicationAndOwnerListShowReviewInsteadOfMatchingWithoutChangingResponseState() = runTest {
        val report = participant().replace("injured", "suspected_cruelty").dropLast(1) +
            ""","coordination_review":"restricted_review"}"""
        val engine = MockEngine { request ->
            assertEquals("Bearer demo-case-access", request.headers[HttpHeaders.Authorization])
            when (request.url.encodedPath) {
                "/api/v1/cases" -> {
                    assertEquals(HttpMethod.Post, request.method)
                    respond(report, HttpStatusCode.Created)
                }
                "/api/v1/me/cases" -> respond("""{"scope":"reported","items":[$report],"next_cursor":null}""")
                "/api/v1/cases/$caseId" -> respond(report)
                "/api/v1/cases/$caseId/events" -> respond("""{"view":"private","items":[],"next_cursor":null}""")
                else -> error("Unexpected case API route")
            }
        }
        HttpClient(engine) { configureAuthClient() }.use { client ->
            val api = features(client).cases
            val published = api.publish(draft().copy(situation = DraftSituation.SuspectedCruelty))
            val browser = CaseBrowserController(api, backgroundScope)
            browser.onSessionChanged(ownerId)
            browser.rememberPublishedCase(ownerId, published)
            assertTrue(browser.ownerTimeline.first { it.loaded || it.failed }.loaded)
            assertEquals(published, browser.ownerCase.value?.value)
            assertEquals(CoordinationReview.RestrictedReview, published.coordinationReview)
            assertEquals(CaseResponseState.NotEvaluated, published.responseState)
            assertNull(published.matchingState)
            assertNull(published.copy(responseState = CaseResponseState.WaitingForAcceptance).contactRegionId)
            browser.loadReported(ownerId)
            val reported = browser.reported.first { it.loaded || it.failed }.items.single()
            assertEquals(ReportedCase(published.summary, published.coordinationReview), reported)
            browser.loadOwnerCase(ownerId, reported.summary.id, refresh = true)
            assertEquals(published, browser.ownerCase.first { it?.working == false }?.value)
            assertTrue(browser.ownerTimeline.first { it.loaded || it.failed }.loaded)
            assertEquals(published, browser.ownerCase.value?.value)
        }
    }

    @Test
    fun holdKeepsAssignmentButPausesContactUntilTheServerClearsIt() = runTest {
        val assigned = assignee(reporter = ownerId, responder = otherOwner)
        val hold = assigned.dropLast(1) + ""","coordination_review":"assignment_hold"}"""
        var current = hold
        val engine = MockEngine { request ->
            when (request.url.encodedPath) {
                "/api/v1/me/cases" -> respond("""{"scope":"reported","items":[$current],"next_cursor":null}""")
                "/api/v1/cases/$caseId" -> respond(current)
                else -> error("Unexpected case API route")
            }
        }
        HttpClient(engine) { configureAuthClient() }.use { client ->
            val clients = features(client)
            val chat = CaseChatTarget(ownerId, caseId, reporter = true)
            val share = ReporterEdit.SharePhone(draftId, "+1234")
            val detail = clients.cases.detail(caseId, ownerId)
            val reported = clients.cases.reported(ownerId).items.single()
            assertEquals(CoordinationReview.AssignmentHold, reported.coordinationReview)
            assertEquals(CoordinationReview.AssignmentHold, detail.coordinationReview)
            assertEquals(CaseResponseState.Assigned, detail.responseState)
            assertEquals(draftId, detail.assignmentId)
            assertEquals(otherOwner, detail.assignedResponderId)
            assertEquals(CaseChatAccess(draftId, assignmentOnHold = true), clients.chat.chatAccess(chat))
            assertFalse(share.allowed(detail))
            assertTrue(ReporterEdit.ClearPhone.allowed(detail.copy(hasReporterPhone = true)))

            current = assigned
            val restored = clients.cases.detail(caseId, ownerId)
            assertNull(restored.coordinationReview)
            assertEquals(CaseChatAccess(draftId), clients.chat.chatAccess(chat))
            assertTrue(share.allowed(restored))
            current = assigned.dropLast(1) + ""","coordination_review":"unexpected"}"""
            assertFailsWith<CaseResponseError> { clients.cases.detail(caseId, ownerId) }
            current = summary().dropLast(1) + ""","coordination_review":"assignment_hold"}"""
            assertFailsWith<CaseResponseError> { clients.cases.detail(caseId) }
        }
    }

    @Test
    fun reporterDetailPreservesOpenResponseStatesAndRejectsUnknownState() = runTest {
        val states = listOf(CaseResponseState.NoCandidates, CaseResponseState.WaitingForAcceptance)
        val replies = (states.map { it.wire } + "unknown").iterator()
        val engine = MockEngine { request ->
            assertEquals("/api/v1/cases/$caseId", request.url.encodedPath)
            respond(participant().replace("not_evaluated", replies.next()))
        }
        HttpClient(engine) { configureAuthClient() }.use { client ->
            val api = features(client).cases
            for (state in states) {
                val detail = api.detail(caseId, ownerId)
                assertEquals(CaseStatus.Open, detail.summary.status)
                assertEquals(state, detail.responseState)
                assertEquals(regionId, detail.regionId)
                assertEquals(regionId, detail.contactRegionId)
            }
            assertFailsWith<CaseResponseError> { api.detail(caseId, ownerId) }
        }
    }

    @Test
    fun reporterDetailKeepsPrivateOutcomeNoteOnlyWhileCompleted() = runTest {
        val note = "DEMO transfer to local clinic"
        val completed = participant()
            .replace("\"status\":\"open\"", "\"status\":\"completed\"")
            .replace("\"response_state\":\"not_evaluated\"", "\"response_state\":\"closed\"")
            .dropLast(1) + """,
                "closed_at":"$observedAt","outcome":"handed_over","cancel_reason":null,"outcome_note":"$note"}"""
        var reads = 0
        val engine = MockEngine { request ->
            assertEquals("/api/v1/cases/$caseId", request.url.encodedPath)
            assertEquals(if (reads == 0) null else "Bearer demo-case-access", request.headers[HttpHeaders.Authorization])
            respond(if (++reads <= 2) completed else participant())
        }
        HttpClient(engine) { configureAuthClient() }.use { client ->
            val api = features(client).cases
            assertFailsWith<CaseResponseError> { api.detail(caseId, ownerId = null) }
            val detail = api.detail(caseId, ownerId)
            assertEquals(CaseOutcome.HandedOver, detail.closure?.outcome)
            assertEquals(CaseResponseState.Closed, detail.responseState)
            assertNull(detail.contactRegionId)
            assertEquals(note, detail.outcomeNote)
            assertEquals("CaseDetail", detail.toString())
            assertNull(api.detail(caseId, ownerId).outcomeNote)
        }
    }

    @Test
    fun publicConfigurationAndDirectoryRetainReadOnlyAndExpiredContactHours() = runTest {
        val expiry = "2026-11-24T12:01:00Z"
        var contactsRead = 0
        val engine = MockEngine { request ->
            assertNull(request.headers[HttpHeaders.Authorization])
            when (request.url.encodedPath) {
                "/api/v1/config" -> respond(
                    """{"flags":{"reports_enabled":false},"ugc_rules_version":"demo-ugc-v1"}""",
                )
                "/api/v1/regions" -> {
                    assertEquals("next_regions", request.url.parameters["cursor"])
                    respond(
                        """{"items":[{"id":"$regionId","name":"DEMO region","enabled":false,"timezone":"Etc/UTC"}],"next_cursor":null}""",
                    )
                }
                "/api/v1/regional-contacts" -> {
                    assertEquals(regionId, request.url.parameters["region_id"])
                    val page = ++contactsRead
                    val listedRegion = if (page == 3) otherOwner else regionId
                    val verification = if (page == 1) "expired" else "current"
                    respond(
                        """{"items":[{
                            "id":"$caseId","region_id":"$listedRegion","name":"DEMO public contact",
                            "category":"${if (page == 1) "wildlife" else "operator"}",
                            "organization_name":null,"phone":null,"url":"https://example.invalid",
                            "hours":[{"day_of_week":1,"opens_at":"09:00","closes_at":"17:00"}],
                            "verification_status":"$verification","expires_at":"$expiry"
                        }],"next_cursor":null}""",
                    )
                }
                else -> error("Unexpected case API route")
            }
        }
        HttpClient(engine) { configureAuthClient() }.use { client ->
            val api = features(client).cases
            assertEquals(CaseConfiguration(false, "demo-ugc-v1"), api.configuration())
            assertFalse(api.regions("next_regions").items.single().enabled)
            val contact = api.contacts(regionId).items.single()
            assertTrue(contact.isExpired)
            assertFalse(contact.isOperator)
            assertFalse(contact.isCurrentAt(Instant.parse(observedAt)))
            assertEquals(listOf(OperatingHoursInterval(1, "09:00", "17:00")), contact.hours)
            val current = api.contacts(regionId).items.single()
            assertTrue(current.isOperator)
            assertTrue(current.isCurrentAt(Instant.parse(observedAt)))
            assertFalse(current.isCurrentAt(Instant.parse(expiry)))
            assertFailsWith<CaseResponseError> { api.contacts(regionId) }
        }
    }
}
