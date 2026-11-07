package animalsos.auth

import io.ktor.client.HttpClient
import io.ktor.client.engine.mock.MockEngine
import io.ktor.client.engine.mock.respond
import io.ktor.client.engine.mock.toByteArray
import io.ktor.http.HttpHeaders
import io.ktor.http.HttpMethod
import io.ktor.http.HttpStatusCode
import io.ktor.http.headersOf
import kotlinx.coroutines.test.runTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertNull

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
