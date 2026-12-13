package animalsos.cases

import animalsos.auth.configureAuthClient
import animalsos.cases.HttpFixtures.assignee
import animalsos.cases.HttpFixtures.caseId
import animalsos.cases.HttpFixtures.draftId
import animalsos.cases.HttpFixtures.features
import animalsos.cases.HttpFixtures.otherOwner
import animalsos.cases.HttpFixtures.ownerId
import animalsos.cases.HttpFixtures.regionId
import io.ktor.client.HttpClient
import io.ktor.client.engine.mock.MockEngine
import io.ktor.client.engine.mock.respond
import io.ktor.client.engine.mock.toByteArray
import io.ktor.http.HttpHeaders
import io.ktor.http.HttpMethod
import io.ktor.http.HttpStatusCode
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.async
import kotlinx.coroutines.test.runTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNull

class FeatureClientsTest {
    @Test
    fun concurrentChallengesAcrossInboxAndReporterEditShareOneRefreshAndPreserveTheCommand() = runTest {
        val edit = "/api/v1/cases/$caseId"
        val inbox = "/api/v1/notifications/$draftId/read"
        val refresh = "/api/v1/auth/refresh"
        val editing = CompletableDeferred<Unit>()
        val marking = CompletableDeferred<Unit>()
        val engine = MockEngine { request ->
            val path = request.url.encodedPath
            assertEquals("no-store", request.headers[HttpHeaders.CacheControl])
            if (path == refresh) {
                assertEquals(regionId, request.headers["Idempotency-Key"])
                assertNull(request.headers[HttpHeaders.Authorization])
                return@MockEngine respond("""{
                    "access_token":"demo-new","access_expires_at":"2026-11-26T12:00:00Z",
                    "refresh_token":"demo-rotated","refresh_expires_at":"2026-12-26T12:00:00Z"
                }""")
            }
            when (path) {
                edit -> {
                    assertEquals(HttpMethod.Patch, request.method)
                    assertEquals("\"4\"", request.headers[HttpHeaders.IfMatch])
                    assertEquals(draftId, request.headers["Idempotency-Key"])
                    editing.complete(Unit)
                    marking.await()
                }
                inbox -> {
                    assertEquals(HttpMethod.Post, request.method)
                    assertNull(request.headers["Idempotency-Key"])
                    assertNull(request.headers[HttpHeaders.IfMatch])
                    marking.complete(Unit)
                    editing.await()
                }
                else -> error("Unexpected endpoint")
            }
            when (request.headers[HttpHeaders.Authorization]) {
                "Bearer demo-case-access" -> respond("", HttpStatusCode.Unauthorized)
                "Bearer demo-new" -> if (path == inbox) respond("", HttpStatusCode.NoContent)
                    else respond(assignee(ownerId, otherOwner))
                else -> error("Unexpected authorization")
            }
        }
        HttpClient(engine) { configureAuthClient() }.use { client ->
            val clients = features(client) { regionId }
            val pending = async {
                clients.cases.editCase(ownerId, caseId, 4, draftId, ReporterEdit.Nearby(true))
            }
            clients.inbox.markNotificationRead(ownerId, draftId)
            assertEquals(draftId, pending.await().assignmentId)
        }
        val paths = engine.requestHistory.groupBy { it.url.encodedPath }
        assertEquals(mapOf(edit to 2, inbox to 2, refresh to 1), paths.mapValues { it.value.size })
        val bodies = paths.getValue(edit).map { it.body.toByteArray().decodeToString() }
        assertEquals(bodies.first(), bodies.last())
    }
}
