package animalsos.auth

import animalsos.wire.parseObject
import io.ktor.client.HttpClient
import io.ktor.client.engine.mock.MockEngine
import io.ktor.client.engine.mock.respond
import io.ktor.client.engine.mock.toByteArray
import io.ktor.http.HttpHeaders
import io.ktor.http.HttpMethod
import io.ktor.http.HttpStatusCode
import io.ktor.http.headersOf
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertNull
import kotlin.time.Instant
import kotlinx.coroutines.test.runTest

class HttpAuthApiTest {
    @Test
    fun mobileWireKeepsTokensInTheirDefinedLocationsAndUsesEditableFieldsOnly() = runTest {
        val requestPaths = mutableListOf<String>()
        val engine = MockEngine { request ->
            val path = request.url.encodedPath
            requestPaths += path
            assertEquals(emptySet(), request.url.parameters.names())
            val body = parseObject(request.body.toByteArray().decodeToString())
            when (path) {
                "/api/v1/auth/refresh" -> {
                    assertEquals(HttpMethod.Post, request.method)
                    assertNull(request.headers[HttpHeaders.Authorization])
                    assertEquals("demo-refresh-key-0001", request.headers["Idempotency-Key"])
                    assertEquals(setOf("refresh_token"), body.keys)
                    assertEquals("demo-refresh", body.text("refresh_token"))
                    respond(
                        """{"access_token":"demo-next-access","access_expires_at":"2026-11-07T08:15:00Z","refresh_token":"demo-next-refresh","refresh_expires_at":"2026-12-07T08:00:00Z"}""",
                    )
                }
                "/api/v1/me" -> {
                    assertEquals(HttpMethod.Patch, request.method)
                    assertEquals("Bearer demo-next-access", request.headers[HttpHeaders.Authorization])
                    assertEquals(setOf("display_name"), body.keys)
                    respond(
                        """{"id":"6bb8a7c7-63bc-408f-893e-9900e78c359a","display_name":"Demo Reporter","locale":"en","status":"active","roles":["user"]}""",
                    )
                }
                else -> error("Unexpected auth API route")
            }
        }
        HttpClient(engine) { configureAuthClient() }.use { client ->
            val api = HttpAuthApi(client, "http://localhost:18080")
            val tokens = api.refresh("demo-refresh", "demo-refresh-key-0001")
            assertEquals("Demo Reporter", api.updateDisplayName(tokens.accessToken, "Demo Reporter").displayName)
        }
        assertEquals(listOf("/api/v1/auth/refresh", "/api/v1/me"), requestPaths)
    }

    @Test
    fun deletionUsesOnlyTheCurrentBearerAndPurposeBoundProof() = runTest {
        val id = "c9916ed4-a5ae-43cd-a5aa-81725c30c2af"
        val deadline = "2026-12-07T08:00:00Z"
        val paths = mutableListOf<String>()
        val engine = MockEngine { request ->
            assertEquals(HttpMethod.Post, request.method)
            assertEquals("Bearer demo-access", request.headers[HttpHeaders.Authorization])
            assertEquals("no-store", request.headers[HttpHeaders.CacheControl])
            assertEquals(emptySet(), request.url.parameters.names())
            val path = request.url.encodedPath
            paths += path
            val bytes = request.body.toByteArray()
            when (path) {
                "/api/v1/me/deletion-request/challenge" -> {
                    assertEquals(0, bytes.size)
                    respond(
                        """{"challenge_id":"$id","expires_at":"2026-11-07T08:10:00Z","resend_after":"2026-11-07T08:01:00Z"}""",
                        HttpStatusCode.Accepted,
                    )
                }
                "/api/v1/me/deletion-request" -> {
                    val proof = parseObject(bytes.decodeToString())
                    assertEquals(setOf("challenge_id", "code", "confirm"), proof.keys)
                    assertEquals(id, proof.text("challenge_id"))
                    assertEquals("123456", proof.text("code"))
                    assertEquals("true", proof.getValue("confirm").toString())
                    respond(
                        """{"id":"$id","status":"requested","requested_at":"2026-11-07T08:00:00Z","cleanup_due_at":"$deadline","exception_codes":["lawful_preservation"]}""",
                        HttpStatusCode.Accepted,
                    )
                }
                else -> error("Unexpected deletion route")
            }
        }
        HttpClient(engine) { configureAuthClient() }.use { client ->
            val api = HttpAuthApi(client, "http://localhost:18080")
            val challenge = api.deletionChallenge("demo-access")
            val receipt = api.confirmDeletion("demo-access", challenge.id, "123456")
            assertEquals(Instant.parse(deadline), receipt.cleanupDueAt)
            assertEquals(setOf(RetentionException.LawfulPreservation), receipt.exceptions)
        }
        assertEquals(listOf("/api/v1/me/deletion-request/challenge", "/api/v1/me/deletion-request"), paths)
    }

    @Test
    fun redirectIsNotFollowedAndRateLimitUsesServerDelay() = runTest {
        var count = 0
        val engine = MockEngine {
            count++
            if (count == 1) {
                respond("", HttpStatusCode.TemporaryRedirect, headersOf(HttpHeaders.Location, "https://example.invalid"))
            } else {
                respond(
                    """{"error":{"code":"RATE_LIMITED","retry_after_seconds":10}}""",
                    HttpStatusCode.TooManyRequests,
                    headersOf(HttpHeaders.RetryAfter, "60"),
                )
            }
        }
        HttpClient(engine) { configureAuthClient() }.use { client ->
            val api = HttpAuthApi(client, "http://localhost:18080")
            val redirect = assertFailsWith<AuthApiError> { api.documents() }
            assertEquals(307, redirect.status)
            assertEquals(1, count)
            val limit = assertFailsWith<AuthApiError> { api.documents() }
            assertEquals(429, limit.status)
            assertEquals(60L, limit.retryAfterSeconds)
        }
    }
}
