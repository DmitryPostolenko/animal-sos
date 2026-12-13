package animalsos.cases

import animalsos.auth.AuthApiError
import animalsos.auth.configureAuthClient
import animalsos.cases.HttpFixtures.caseId
import animalsos.cases.HttpFixtures.draftId
import animalsos.cases.HttpFixtures.features
import animalsos.cases.HttpFixtures.otherOwner
import animalsos.cases.HttpFixtures.ownerId
import animalsos.cases.HttpFixtures.regionId
import animalsos.moderation.ComplaintReason
import animalsos.moderation.ComplaintSubject
import animalsos.moderation.ComplaintTarget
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
import kotlin.test.assertNull
import kotlinx.coroutines.test.runTest
import kotlinx.serialization.json.jsonPrimitive

class HttpModerationTest {
    @Test
    fun moderationUsesTheCurrentOwnerAndValidatesTheReceiptBeforeSuccess() = runTest {
        var requests = 0
        val engine = MockEngine { request ->
            requests++
            assertEquals("Bearer demo-case-access", request.headers[HttpHeaders.Authorization])
            assertEquals("no-store", request.headers[HttpHeaders.CacheControl])
            assertEquals(draftId, request.headers["Idempotency-Key"])
            assertEquals(HttpMethod.Post, request.method)
            val body = parseObject(request.body.toByteArray().decodeToString())
            when (request.url.encodedPath) {
                "/api/v1/reports" -> {
                    assertEquals(setOf("target_type", "target_id", "reason"), body.keys)
                    assertEquals(ComplaintTarget.entries[requests - 1].wire, body.getValue("target_type").jsonPrimitive.content)
                    assertEquals(caseId, body.getValue("target_id").jsonPrimitive.content)
                    assertEquals("incorrect_information", body.getValue("reason").jsonPrimitive.content)
                }
                "/api/v1/reports/$caseId/appeal" -> assertEquals(parseObject("""{"explanation":"DEMO appeal"}"""), body)
                else -> error("Unexpected moderation route")
            }
            val status = if (requests == 6) HttpStatusCode.OK else HttpStatusCode.Created
            val response = if (requests == 7) """{"id":"$caseId","status":"unknown"}""" else """{"id":"$caseId","status":"resolved"}"""
            respond(response, status)
        }
        HttpClient(engine) { configureAuthClient() }.use { client ->
            val api = features(client).complaints
            val appeal = ComplaintSubject.Appeal(caseId)
            assertFailsWith<AuthApiError> { api.submitComplaint(otherOwner, appeal, null, "DEMO appeal", draftId) }
            for (type in ComplaintTarget.entries) {
                api.submitComplaint(ownerId, ComplaintSubject.Target(type, caseId), ComplaintReason.Incorrect, null, draftId)
            }
            api.submitComplaint(ownerId, appeal, null, "DEMO appeal", draftId)
            repeat(2) { assertFailsWith<CaseResponseError> { api.submitComplaint(ownerId, appeal, null, "DEMO appeal", draftId) } }
            assertEquals(7, requests)
        }
    }

    @Test
    fun blockUsesOnlyTheTargetAndOwnerSessionAndUnblockRequiresNoContent() = runTest {
        var posts = 0
        var deletes = 0
        val engine = MockEngine { request ->
            assertEquals("Bearer demo-case-access", request.headers[HttpHeaders.Authorization])
            assertEquals("no-store", request.headers[HttpHeaders.CacheControl])
            assertNull(request.headers[HttpHeaders.IfMatch])
            assertEquals(emptySet(), request.url.parameters.names())
            when (request.method) {
                HttpMethod.Post -> {
                    assertEquals("/api/v1/blocks", request.url.encodedPath)
                    assertEquals(draftId, request.headers["Idempotency-Key"])
                    assertEquals(
                        parseObject("""{"blocked_user_id":"$otherOwner"}"""),
                        parseObject(request.body.toByteArray().decodeToString()),
                    )
                    when (++posts) {
                        1 -> respond("""{"blocked":true,"affected_cases":[{"id":"$caseId","status":"open"}]}""")
                        2 -> respond(
                            """{"error":{"code":"BLOCK_STATE_CHANGED"}}""",
                            HttpStatusCode.Conflict,
                        )
                        else -> respond("""{"blocked":true,"affected_cases":[{"id":"$caseId","status":"open","description":"DEMO private"}]}""")
                    }
                }
                HttpMethod.Delete -> {
                    assertEquals("/api/v1/blocks/$otherOwner", request.url.encodedPath)
                    assertEquals(regionId, request.headers["Idempotency-Key"])
                    assertEquals("", request.body.toByteArray().decodeToString())
                    respond("", if (++deletes == 1) HttpStatusCode.OK else HttpStatusCode.NoContent)
                }
                else -> error("Unexpected block method")
            }
        }
        HttpClient(engine) { configureAuthClient() }.use { client ->
            val api = features(client).blocks
            assertFailsWith<AuthApiError> { api.block(otherOwner, ownerId, draftId) }
            assertFailsWith<IllegalArgumentException> { api.block(ownerId, ownerId, draftId) }
            api.block(ownerId, otherOwner, draftId)
            val stale = assertFailsWith<AuthApiError> { api.block(ownerId, otherOwner, draftId) }
            assertEquals(409, stale.status)
            assertEquals("BLOCK_STATE_CHANGED", stale.code)
            assertFailsWith<CaseResponseError> { api.block(ownerId, otherOwner, draftId) }
            assertFailsWith<CaseResponseError> { api.unblock(ownerId, otherOwner, regionId) }
            api.unblock(ownerId, otherOwner, regionId)
            assertEquals(3, posts)
            assertEquals(2, deletes)
        }
    }
}
