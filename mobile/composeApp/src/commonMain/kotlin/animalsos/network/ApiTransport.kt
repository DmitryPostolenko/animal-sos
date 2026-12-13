package animalsos.network

import animalsos.auth.AuthApiError
import animalsos.auth.TokenProvider
import animalsos.wire.nullableString
import animalsos.wire.parseObject
import animalsos.wire.primitive
import io.ktor.client.HttpClient
import io.ktor.client.plugins.timeout
import io.ktor.client.request.accept
import io.ktor.client.request.bearerAuth
import io.ktor.client.request.header
import io.ktor.client.request.parameter
import io.ktor.client.request.request
import io.ktor.client.request.setBody
import io.ktor.client.statement.HttpResponse
import io.ktor.client.statement.bodyAsText
import io.ktor.http.ContentType
import io.ktor.http.HttpHeaders
import io.ktor.http.HttpMethod
import io.ktor.http.HttpStatusCode
import io.ktor.http.contentType
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.longOrNull

internal class CaseResponseError : Exception()

internal class ApiTransport(
    private val client: HttpClient,
    private val baseUrl: String,
    private val tokens: TokenProvider,
) {
    suspend fun <T : Any> authenticatedForOwner(ownerId: String, request: suspend (String) -> T): T =
        tokens.authenticatedForOwner(ownerId, request)

    fun url(path: String): String = "$baseUrl/api/v1$path"

    suspend fun <T> request(
        path: String,
        query: Map<String, String?> = emptyMap(),
        method: HttpMethod = HttpMethod.Get,
        expectedStatus: HttpStatusCode = HttpStatusCode.OK,
        body: JsonObject? = null,
        token: String? = null,
        idempotencyKey: String? = null,
        version: Long? = null,
        requestHeaders: Map<String, String> = emptyMap(),
        timeoutMillis: Long? = null,
        decode: (JsonObject) -> T,
    ): T {
        val response = requestResponse(path, query, method, expectedStatus, body, token, idempotencyKey, version,
            requestHeaders = requestHeaders, timeoutMillis = timeoutMillis,
        )
        return decode(response, decode)
    }

    suspend fun <T> decode(response: HttpResponse, parse: (JsonObject) -> T): T {
        val payload = response.bodyAsText()
        return try {
            parse(parseObject(payload))
        } catch (_: Exception) {
            throw CaseResponseError()
        }
    }

    suspend fun requestResponse(
        path: String,
        query: Map<String, String?> = emptyMap(),
        method: HttpMethod,
        expectedStatus: HttpStatusCode,
        body: JsonObject? = null,
        token: String? = null,
        idempotencyKey: String? = null,
        version: Long? = null,
        alternateStatus: HttpStatusCode? = null,
        requestHeaders: Map<String, String> = emptyMap(),
        timeoutMillis: Long? = null,
    ): HttpResponse {
        val response = client.request(url(path)) {
            this.method = method
            if (timeoutMillis != null) timeout {
                requestTimeoutMillis = timeoutMillis
                socketTimeoutMillis = timeoutMillis
            }
            accept(ContentType.Application.Json)
            header(HttpHeaders.CacheControl, "no-store")
            query.forEach { (name, value) -> parameter(name, value) }
            token?.let { bearerAuth(it) }
            idempotencyKey?.let { header("Idempotency-Key", it) }
            version?.let { header(HttpHeaders.IfMatch, "\"$it\"") }
            requestHeaders.forEach { (name, value) -> header(name, value) }
            if (body != null) {
                contentType(ContentType.Application.Json)
                setBody(body.toString())
            }
        }
        val status = response.status.value
        if (status != expectedStatus.value && status != alternateStatus?.value) {
            if (status in 200..299) throw CaseResponseError()
            val payload = response.bodyAsText()
            val error = runCatching { parseObject(payload).getValue("error").jsonObject }.getOrNull()
            val code = runCatching { error?.nullableString("code") }.getOrNull()
                ?.takeIf(errorCodePattern::matches)
            val retry = response.headers[HttpHeaders.RetryAfter]?.toLongOrNull()?.takeIf { it > 0 }
                ?: runCatching { error?.primitive("retry_after_seconds")?.longOrNull }.getOrNull()?.takeIf { it > 0 }
            throw AuthApiError(status, code, retry)
        }
        return response
    }
}

private val errorCodePattern = Regex("[A-Z][A-Z0-9_]{0,63}")
