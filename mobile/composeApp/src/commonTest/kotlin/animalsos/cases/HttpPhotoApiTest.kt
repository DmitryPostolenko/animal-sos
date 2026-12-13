package animalsos.cases

import animalsos.auth.configureAuthClient
import animalsos.cases.HttpFixtures.caseId
import animalsos.cases.HttpFixtures.draftId
import animalsos.cases.HttpFixtures.features
import animalsos.cases.HttpFixtures.observedAt
import animalsos.cases.HttpFixtures.otherOwner
import animalsos.cases.HttpFixtures.ownerId
import animalsos.cases.HttpFixtures.participant
import animalsos.cases.HttpFixtures.regionId
import animalsos.media.Photo
import animalsos.media.PhotoState
import animalsos.media.Sensitivity
import animalsos.media.configureMediaClient
import animalsos.network.CaseResponseError
import animalsos.notifications.InboxCaseRoute
import animalsos.notifications.NotificationType
import animalsos.wire.parseObject
import io.ktor.client.HttpClient
import io.ktor.client.engine.mock.MockEngine
import io.ktor.client.engine.mock.respond
import io.ktor.client.engine.mock.toByteArray
import io.ktor.client.plugins.HttpTimeoutCapability
import io.ktor.http.HttpHeaders
import io.ktor.http.HttpMethod
import io.ktor.http.HttpStatusCode
import io.ktor.http.headersOf
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertNotNull
import kotlin.test.assertNull
import kotlin.test.assertTrue
import kotlin.time.Instant
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.async
import kotlinx.coroutines.cancelAndJoin
import kotlinx.coroutines.test.runTest

class HttpPhotoApiTest {
    @Test
    fun pausedPhotoDownloadAllowsAnIndependentCaseReadAndCanBeCancelled() = runTest {
        val entered = CompletableDeferred<Unit>()
        val cancelled = CompletableDeferred<Unit>()
        val apiEngine = MockEngine { request ->
            when (request.url.encodedPath) {
                "/api/v1/media/$draftId/access" -> respond("""{
                    "kind":"authorized_stream","stream_path":"/api/v1/media/$draftId/stream",
                    "expires_at":"2026-11-24T12:01:00Z","content_type":"image/jpeg"}""")
                "/api/v1/cases/$caseId" -> respond(participant())
                else -> error("Unexpected route")
            }
        }
        val objectEngine = MockEngine {
            entered.complete(Unit)
            try {
                kotlinx.coroutines.awaitCancellation()
            } finally {
                cancelled.complete(Unit)
            }
        }
        HttpClient(apiEngine) { configureAuthClient() }.use { client ->
            HttpClient(objectEngine) { configureMediaClient() }.use { objects ->
                val clients = features(client)
                val photos = clients.photos(objects) { Instant.parse(observedAt) }
                val download = async {
                    photos.open(ownerId, Photo(draftId, warning = true, state = PhotoState.Ready), true)
                }
                entered.await()
                try {
                    val route = clients.inbox.notificationCaseRoute(ownerId, caseId, NotificationType.CaseStatusChanged)
                    assertEquals(InboxCaseRoute.Reporter, route)
                    assertTrue(download.isActive)
                } finally {
                    download.cancelAndJoin()
                }
                cancelled.await()
            }
        }
    }

    @Test
    fun photoAccessFetchesOnlyTheGrantedObjectOrExactAuthenticatedStream() = runTest {
        val photo = Photo(draftId, warning = true, state = PhotoState.Ready)
        var kind = "signed_get"
        var streamPath = "/api/v1/media/$draftId/stream"
        var expires = "2026-11-24T12:01:00Z"
        var gets = 0
        var returnRedirect = false
        val engine = MockEngine { request ->
            assertEquals("/api/v1/media/$draftId/access", request.url.encodedPath)
            assertEquals("Bearer demo-case-access", request.headers[HttpHeaders.Authorization])
            assertEquals(parseObject("""{"acknowledge_warning":true,"rendition":"processed"}"""),
                parseObject(request.body.toByteArray().decodeToString()))
            val location = if (kind == "signed_get") """"get_url":"https://objects.example.invalid/processed"""" else """"stream_path":"$streamPath""""
            respond("""{"kind":"$kind",$location,"expires_at":"$expires","content_type":"image/jpeg"}""")
        }
        val data = MockEngine { request ->
            gets++
            assertEquals(50_000L, request.getCapabilityOrNull(HttpTimeoutCapability)?.requestTimeoutMillis)
            if (kind == "signed_get") {
                assertEquals("objects.example.invalid", request.url.host)
                assertNull(request.headers[HttpHeaders.Authorization])
            } else {
                assertEquals("localhost", request.url.host)
                assertEquals(streamPath, request.url.encodedPath)
                assertEquals("Bearer demo-case-access", request.headers[HttpHeaders.Authorization])
            }
            if (returnRedirect) respond("", HttpStatusCode.Found, headersOf(HttpHeaders.Location, "https://other.example.invalid/forbidden"))
            else respond(byteArrayOf(1, 2), HttpStatusCode.OK, headersOf(HttpHeaders.ContentType, "image/jpeg"))
        }
        HttpClient(engine) { configureAuthClient() }.use { client ->
            HttpClient(data) { configureMediaClient() }.use { objects ->
                val api = features(client).photos(objects) { Instant.parse(observedAt) }
                assertEquals(2, api.open(ownerId, photo, true).bytes.size)
                kind = "authorized_stream"
                assertEquals(2, api.open(ownerId, photo, true).bytes.size)
                streamPath = "/api/v1/admin/media/$draftId/stream"
                assertFailsWith<IllegalArgumentException> { api.open(ownerId, photo, true) }
                assertEquals(2, gets)
                kind = "signed_get"
                expires = "2026-11-24T12:02:00Z"
                assertFailsWith<IllegalArgumentException> { api.open(ownerId, photo, true) }
                assertEquals(2, gets)
                expires = "2026-11-24T12:01:00Z"
                returnRedirect = true
                assertFailsWith<IllegalArgumentException> { api.open(ownerId, photo, true) }
                assertEquals(3, gets)
            }
        }
    }

    @Test
    fun privateUploadUsesTheReservedMimeLengthAndNoProductTokenAtStorage() = runTest {
        val bytes = byteArrayOf(4, 3, 2, 1)
        var requiredLength = "4"
        val calls = mutableListOf<String>()
        val apiEngine = MockEngine { request ->
            val path = request.url.encodedPath
            calls += path
            assertEquals("Bearer demo-case-access", request.headers[HttpHeaders.Authorization])
            when (path) {
                "/api/v1/cases/$caseId/uploads" -> {
                    assertEquals(30_000L, request.getCapabilityOrNull(HttpTimeoutCapability)?.requestTimeoutMillis)
                    assertEquals(regionId, request.headers["Idempotency-Key"])
                    assertEquals(parseObject("""{"content_type":"image/png","byte_size":4,"sensitivity":"sensitive"}"""),
                        parseObject(request.body.toByteArray().decodeToString()))
                    respond("""{"id":"$draftId","put_url":"https://objects.example.invalid/reservation",
                        "required_headers":{"Content-Type":"image/png","Content-Length":"$requiredLength"},
                        "max_bytes":10485760,"expires_at":"2026-11-24T12:05:00Z"}""", HttpStatusCode.Created)
                }
                "/api/v1/uploads/$draftId/complete" -> {
                    val timeouts = assertNotNull(request.getCapabilityOrNull(HttpTimeoutCapability))
                    assertEquals(65_000L, timeouts.requestTimeoutMillis)
                    assertEquals(65_000L, timeouts.socketTimeoutMillis)
                    assertEquals(otherOwner, request.headers["Idempotency-Key"])
                    respond("""{"id":"$caseId","processing_state":"queued","moderation_state":"pending","sensitivity":"sensitive"}""", HttpStatusCode.Accepted)
                }
                "/api/v1/media/$caseId" -> {
                    assertEquals(HttpMethod.Delete, request.method)
                    respond("", HttpStatusCode.NoContent)
                }
                else -> error("Unexpected route")
            }
        }
        val storageEngine = MockEngine { request ->
            assertEquals(50_000L, request.getCapabilityOrNull(HttpTimeoutCapability)?.requestTimeoutMillis)
            assertNull(request.headers[HttpHeaders.Authorization])
            assertEquals(HttpMethod.Put, request.method)
            assertEquals("image/png", request.body.contentType.toString())
            assertEquals(4L, request.body.contentLength)
            assertTrue(request.body.toByteArray().contentEquals(bytes))
            respond("", HttpStatusCode.NoContent)
        }
        HttpClient(apiEngine) { configureAuthClient() }.use { client ->
            HttpClient(storageEngine) { configureMediaClient() }.use { objects ->
                val api = features(client).photos(objects) { Instant.parse(observedAt) }
                val ticket = api.reserve(ownerId, caseId, regionId, "image/png", bytes.size, Sensitivity.Sensitive)
                api.put(ticket, bytes, "image/png")
                api.complete(ownerId, ticket.id, otherOwner)
                api.remove(ownerId, caseId)
                requiredLength = "9"
                assertFailsWith<CaseResponseError> { api.reserve(ownerId, caseId, regionId, "image/png", bytes.size, Sensitivity.Sensitive) }
                assertEquals(4, calls.size)
            }
        }
    }
}
