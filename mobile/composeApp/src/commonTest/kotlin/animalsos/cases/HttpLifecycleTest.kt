package animalsos.cases

import animalsos.auth.configureAuthClient
import animalsos.cases.HttpFixtures.assignee
import animalsos.cases.HttpFixtures.caseId
import animalsos.cases.HttpFixtures.draftId
import animalsos.cases.HttpFixtures.features
import animalsos.cases.HttpFixtures.observedAt
import animalsos.cases.HttpFixtures.ownerId
import animalsos.cases.HttpFixtures.participant
import animalsos.network.CaseResponseError
import animalsos.wire.parseObject
import io.ktor.client.HttpClient
import io.ktor.client.engine.mock.MockEngine
import io.ktor.client.engine.mock.respond
import io.ktor.client.engine.mock.toByteArray
import io.ktor.http.HttpHeaders
import io.ktor.http.HttpMethod
import io.ktor.http.HttpStatusCode
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertIs
import kotlin.test.assertNotNull
import kotlin.test.assertNull
import kotlin.test.assertTrue
import kotlinx.coroutines.test.runTest

class HttpLifecycleTest {
    @Test
    fun caseLifecycleUsesQuotedVersionAndValidatesClosureAndReviewProjection() = runTest {
        val closed = """{"id":"$caseId","status":"completed","closed_at":"$observedAt","outcome":"handed_over","cancel_reason":null}"""
        var completionCount = 0
        val engine = MockEngine { request ->
            assertEquals(HttpMethod.Post, request.method)
            assertEquals("Bearer demo-case-access", request.headers[HttpHeaders.Authorization])
            assertEquals("\"4\"", request.headers[HttpHeaders.IfMatch])
            assertEquals("no-store", request.headers[HttpHeaders.CacheControl])
            assertEquals(draftId, request.headers["Idempotency-Key"])
            val body = parseObject(request.body.toByteArray().decodeToString())
            when (request.url.encodedPath) {
                "/api/v1/cases/$caseId/progress" -> {
                    assertEquals(parseObject("""{"event":"departed"}"""), body)
                    respond(assignee().replace("\"status\":\"accepted\"", "\"status\":\"in_progress\""))
                }
                "/api/v1/cases/$caseId/complete" -> {
                    assertEquals(parseObject("""{"outcome":"handed_over","outcome_note":"DEMO handover"}"""), body)
                    respond(if (++completionCount == 1) closed else closed.dropLast(1) + ""","outcome_note":"DEMO private"}""")
                }
                "/api/v1/cases/$caseId/cancel" -> {
                    assertEquals(parseObject("""{"cancel_reason":"mistake"}"""), body)
                    respond(
                        """{"id":"$draftId","case_id":"$caseId","type":"cancel_requested","state":"queued","created_at":"$observedAt"}""",
                        HttpStatusCode.Accepted,
                    )
                }
                "/api/v1/cases/$caseId/reopen-request" -> {
                    assertEquals(parseObject("""{"reason":"help_still_needed","note":"DEMO handover"}"""), body)
                    respond(
                        """{"id":"$draftId","case_id":"$caseId","type":"reopen_requested","state":"queued","created_at":"$observedAt"}""",
                        HttpStatusCode.Accepted,
                    )
                }
                else -> error("Unexpected lifecycle route")
            }
        }
        HttpClient(engine) { configureAuthClient() }.use { client ->
            val clients = features(client)
            val progress = clients.assignments.mutate(ownerId, caseId, 4, draftId, CaseAction.Progress(CaseEventType.Departed), reporter = false)
            assertEquals(CaseStatus.InProgress, assertIs<CaseActionResult.Assigned>(progress).view.entry.status)
            assertNull(CaseActionNote.create(" \n "))
            val note = assertNotNull(CaseActionNote.create(" DEMO handover "))
            val action = CaseAction.Complete(CaseOutcome.HandedOver, note)
            val completed = clients.assignments.mutate(ownerId, caseId, 4, draftId, action, reporter = false)
            val closure = assertIs<CaseActionResult.Assigned>(completed).view
            assertEquals(CaseOutcome.HandedOver, closure.entry.closure?.outcome)
            assertNull(closure.participant)
            assertFailsWith<CaseResponseError> { clients.assignments.mutate(ownerId, caseId, 4, draftId, action, reporter = false) }
            val cancel = clients.cases.mutate(ownerId, caseId, 4, draftId, CaseAction.Cancel(CaseCancelReason.Mistake, null), reporter = true)
            assertEquals(CaseReviewType.Cancellation, assertIs<CaseActionResult.Review>(cancel).receipt.type)
            val reopen = CaseAction.RequestReopening(CaseReopenReason.HelpStillNeeded, note)
            val reopened = clients.cases.mutate(ownerId, caseId, 4, draftId, reopen, reporter = true)
            assertEquals(CaseReviewType.Reopening, assertIs<CaseActionResult.Review>(reopened).receipt.type)
        }
    }

    @Test
    fun safeTimelineRejectsParticipantFieldsAndAnonymousRequestsRejectPrivateViews() = runTest {
        var responses = 0
        val event = """{"id":"$draftId","created_at":"$observedAt","type":"completed"}"""
        val participantEvent = event.dropLast(1) + ""","actor_label":"DEMO actor","outcome":"handed_over","observation":null}"""
        val engine = MockEngine { request ->
            assertEquals("/api/v1/cases/$caseId/events", request.url.encodedPath)
            assertEquals("no-store", request.headers[HttpHeaders.CacheControl])
            val authenticated = ++responses == 4
            assertEquals(if (authenticated) "Bearer demo-case-access" else null, request.headers[HttpHeaders.Authorization])
            when (responses) {
                1 -> {
                    assertEquals("opaque cursor", request.url.parameters["cursor"])
                    respond("""{"view":"safe","items":[$event],"next_cursor":null}""")
                }
                2 -> respond("""{"view":"safe","items":[$participantEvent],"next_cursor":null}""")
                else -> respond("""{"view":"private","items":[$participantEvent],"next_cursor":null}""")
            }
        }
        HttpClient(engine) { configureAuthClient() }.use { client ->
            val api = features(client).cases
            val safe = api.events(caseId, null, "opaque cursor").items.single()
            assertNull(safe.actorLabel)
            assertNull(safe.outcome)
            assertFailsWith<CaseResponseError> { api.events(caseId, null) }
            assertFailsWith<CaseResponseError> { api.events(caseId, null) }
            val participant = api.events(caseId, ownerId)
            assertTrue(participant.privateView)
            assertEquals(CaseOutcome.HandedOver, participant.items.single().outcome)
        }
    }
}
