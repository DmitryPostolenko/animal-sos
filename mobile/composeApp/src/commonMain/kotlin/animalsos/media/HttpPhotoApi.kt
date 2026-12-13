package animalsos.media

import animalsos.auth.AuthApiError
import animalsos.cases.CaseConfiguration
import animalsos.network.ApiTransport
import animalsos.cases.caseUuid
import animalsos.wire.parseObject
import animalsos.wire.primitive
import animalsos.wire.string
import io.ktor.client.HttpClient
import io.ktor.client.HttpClientConfig
import io.ktor.client.plugins.HttpTimeout
import io.ktor.client.request.bearerAuth
import io.ktor.client.request.header
import io.ktor.client.request.prepareGet
import io.ktor.client.request.preparePut
import io.ktor.client.request.setBody
import io.ktor.client.statement.bodyAsChannel
import io.ktor.client.statement.bodyAsText
import io.ktor.http.ContentType
import io.ktor.http.HttpHeaders
import io.ktor.http.HttpMethod
import io.ktor.http.HttpStatusCode
import io.ktor.http.URLProtocol
import io.ktor.http.Url
import io.ktor.http.content.ByteArrayContent
import io.ktor.http.contentLength
import io.ktor.http.contentType
import io.ktor.http.fromHttpToGmtDate
import io.ktor.utils.io.readRemaining
import kotlin.time.Clock
import kotlin.time.Duration
import kotlin.time.Duration.Companion.seconds
import kotlin.time.Instant
import kotlin.time.TimeSource
import kotlinx.io.readByteArray
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.int
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.put

internal expect fun platformMediaHttpClient(): HttpClient

internal fun HttpClientConfig<*>.configureMediaClient() {
    followRedirects = false
    install(HttpTimeout) {
        requestTimeoutMillis = 50_000
        socketTimeoutMillis = 45_000
        connectTimeoutMillis = 5_000
    }
}

internal class HttpPhotoApi(
    private val transport: ApiTransport,
    private val configuration: suspend () -> CaseConfiguration,
    private val objects: HttpClient,
    private val now: () -> Instant = { Clock.System.now() },
) : PhotoApi {
    override suspend fun uploadEnabled() = configuration().let { it.reportsEnabled && it.mediaUploadEnabled }

    override suspend fun reserve(owner: String, caseId: String, key: String, type: String, size: Int, sensitivity: Sensitivity): UploadTicket {
        require(type in photoTypes && size in 1..MaxPhotoBytes)
        return transport.authenticatedForOwner(caseUuid(owner)) { token ->
            transport.request("/cases/${caseUuid(caseId)}/uploads", method = HttpMethod.Post,
                expectedStatus = HttpStatusCode.Created, token = token, idempotencyKey = caseUuid(key),
                body = buildJsonObject {
                    put("content_type", type)
                    put("byte_size", size)
                    put("sensitivity", sensitivity.wire)
                }) {
                val headers = it.getValue("required_headers").jsonObject
                require(headers.keys == setOf(HttpHeaders.ContentType, HttpHeaders.ContentLength))
                require(headers.string(HttpHeaders.ContentType) == type && headers.string(HttpHeaders.ContentLength) == size.toString())
                require(it.primitive("max_bytes").int in size..MaxPhotoBytes)
                UploadTicket(caseUuid(it.string("id")), signedUrl(it.string("put_url")), Instant.parse(it.string("expires_at")))
            }
        }
    }

    override suspend fun put(ticket: UploadTicket, bytes: ByteArray, type: String) {
        require(bytes.size in 1..MaxPhotoBytes && type in photoTypes)
        if (now() >= ticket.expires) throw AuthApiError(409, "UPLOAD_EXPIRED", null)
        objects.preparePut(signedUrl(ticket.url)) {
            // ByteArrayContent supplies the exact signed Content-Type and Content-Length.
            setBody(ByteArrayContent(bytes, ContentType.parse(type)))
        }.execute { require(it.status.value in 200..299) }
    }

    override suspend fun complete(owner: String, ticketId: String, key: String) {
        transport.authenticatedForOwner(caseUuid(owner)) { token ->
            transport.request<Unit>("/uploads/${caseUuid(ticketId)}/complete", method = HttpMethod.Post,
                expectedStatus = HttpStatusCode.Accepted, token = token, idempotencyKey = caseUuid(key),
                timeoutMillis = 65_000) { it.toPhoto() }
        }
    }

    override suspend fun open(owner: String, photo: Photo, acknowledged: Boolean): OpenedPhoto {
        val id = caseUuid(photo.id)
        require(photo.ready && (!photo.warning || acknowledged))
        // The session can change after the last byte but before ownership passes to the viewer.
        var pending: ByteArray? = null
        try {
            return transport.authenticatedForOwner(caseUuid(owner)) { token ->
                download(id, token, acknowledged) { pending = it }
            }.also { pending = null }
        } finally {
            pending?.fill(0)
        }
    }

    private suspend fun download(id: String, token: String, acknowledged: Boolean, acquired: (ByteArray) -> Unit): OpenedPhoto {
        val started = TimeSource.Monotonic.markNow()
        val response = transport.requestResponse("/media/$id/access", method = HttpMethod.Post, token = token,
            expectedStatus = HttpStatusCode.OK,
            body = buildJsonObject { put("acknowledge_warning", acknowledged); put("rendition", "processed") })
        val grant = parseObject(response.bodyAsText())
        val expires = Instant.parse(grant.string("expires_at"))
        val deadline = started + photoGrantLifetime(expires, response.headers[HttpHeaders.Date], now())
        require(deadline.hasNotPassedNow())
        val type = grant.string("content_type").also { require(it in photoTypes) }
        val stream = grant.string("kind") == "authorized_stream"
        val url = if (stream) {
            require(grant.string("stream_path") == "/api/v1/media/$id/stream")
            transport.url("/media/$id/stream")
        } else {
            require(grant.string("kind") == "signed_get")
            signedUrl(grant.string("get_url"))
        }
        return objects.prepareGet(url) {
            header(HttpHeaders.CacheControl, "no-store")
            if (stream) bearerAuth(token)
        }.execute { response ->
            if (stream && response.status.value in setOf(401, 403, 404)) throw AuthApiError(response.status.value, null, null)
            require(response.status == HttpStatusCode.OK && response.contentType()?.withoutParameters()?.toString() == type)
            val declared = response.contentLength()
            require(declared == null || declared in 1L..MaxRenditionBytes.toLong())
            val bytes = response.bodyAsChannel().readRemaining(MaxRenditionBytes + 1L).readByteArray()
            acquired(bytes)
            if (bytes.size !in 1..MaxRenditionBytes || (declared != null && declared != bytes.size.toLong()) || deadline.hasPassedNow()) {
                error("Invalid photo rendition")
            }
            OpenedPhoto(bytes, deadline)
        }
    }

    override suspend fun remove(owner: String, photoId: String) {
        transport.authenticatedForOwner(caseUuid(owner)) { token ->
            transport.requestResponse("/media/${caseUuid(photoId)}", method = HttpMethod.Delete, expectedStatus = HttpStatusCode.NoContent, token = token)
        }
    }
}

internal fun photoGrantLifetime(expires: Instant, serverDate: String?, deviceNow: Instant): Duration {
    val reference = serverDate?.let { Instant.fromEpochMilliseconds(it.fromHttpToGmtDate().timestamp) } ?: deviceNow
    val ttl = expires - reference
    require(ttl.isPositive() && ttl <= 60.seconds)
    // HTTP Date truncates subsecond precision. Use the earliest safe deadline.
    val remaining = if (serverDate == null) ttl else ttl - 1.seconds
    require(remaining.isPositive())
    return remaining
}

internal fun signedUrl(raw: String): String {
    require(raw.startsWith("https://") && raw.none { it.isWhitespace() || it.isISOControl() || it == '\\' || it == '#' })
    val authority = raw.substringAfter("https://").takeWhile { it != '/' && it != '?' }
    require(authority.isNotEmpty() && '@' !in authority && '%' !in authority)
    val url = Url(raw)
    require(url.protocol == URLProtocol.HTTPS && url.host.isNotBlank() && url.user == null && url.password == null)
    return raw
}
