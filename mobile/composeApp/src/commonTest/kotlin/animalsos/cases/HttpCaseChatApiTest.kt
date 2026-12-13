package animalsos.cases

import animalsos.auth.AuthApiError
import animalsos.auth.configureAuthClient
import animalsos.cases.HttpFixtures.assignee
import animalsos.cases.HttpFixtures.caseId
import animalsos.cases.HttpFixtures.draftId
import animalsos.cases.HttpFixtures.features
import animalsos.cases.HttpFixtures.observedAt
import animalsos.cases.HttpFixtures.otherOwner
import animalsos.cases.HttpFixtures.ownerId
import animalsos.cases.HttpFixtures.regionId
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
import kotlinx.coroutines.test.runTest

class HttpCaseChatApiTest {
    @Test
    fun chatUsesOwnerSessionIndependentCursorsAndAssignmentBoundSend() = runTest {
        val payload = """{"id":"$regionId","sender_id":"$ownerId","assignment_id":"$draftId",
            "plain_text":"DEMO message","sent_at":"$observedAt"}"""
        var requests = 0
        val engine = MockEngine { request ->
            assertEquals("Bearer demo-case-access", request.headers[HttpHeaders.Authorization])
            assertEquals("no-store", request.headers[HttpHeaders.CacheControl])
            when (++requests) {
                1 -> {
                    assertEquals("/api/v1/cases/$caseId", request.url.encodedPath)
                    respond(assignee(reporter = ownerId, responder = otherOwner))
                }
                2, 3 -> {
                    assertEquals("/api/v1/cases/$caseId/messages", request.url.encodedPath)
                    assertEquals(HttpMethod.Get, request.method)
                    val direction = if (requests == 2) "cursor" else "after_cursor"
                    assertEquals(setOf("limit", direction), request.url.parameters.names())
                    assertEquals("opaque/+?", request.url.parameters[direction])
                    respond("""{"items":[$payload],"next_cursor":null,"after_cursor":"watermark"}""")
                }
                else -> {
                    assertEquals("/api/v1/cases/$caseId/messages", request.url.encodedPath)
                    assertEquals(HttpMethod.Post, request.method)
                    assertEquals(regionId, request.headers["Idempotency-Key"])
                    assertEquals(
                        parseObject("""{"client_message_id":"$otherOwner","assignment_id":"$draftId","plain_text":"DEMO message"}"""),
                        parseObject(request.body.toByteArray().decodeToString()),
                    )
                    respond(payload, HttpStatusCode.Created)
                }
            }
        }
        HttpClient(engine) { configureAuthClient() }.use { client ->
            val api = features(client).chat
            val reporter = CaseChatTarget(ownerId, caseId, reporter = true)
            assertEquals(CaseChatAccess(draftId), api.chatAccess(reporter))
            assertEquals("watermark", api.messages(reporter, cursor = "opaque/+?").afterCursor)
            val recent = api.messages(reporter, afterCursor = "opaque/+?").items.single()
            assertEquals(draftId, recent.assignmentId)
            assertEquals(recent, api.sendMessage(reporter, CaseMessageCommand(draftId, otherOwner, regionId, "DEMO message")))
            assertFailsWith<AuthApiError> { api.messages(reporter.copy(ownerId = otherOwner)) }
            assertEquals(4, requests)
        }
    }
}
