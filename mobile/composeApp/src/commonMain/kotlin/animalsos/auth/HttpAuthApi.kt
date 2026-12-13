package animalsos.auth

import io.ktor.client.HttpClient
import io.ktor.client.HttpClientConfig
import io.ktor.client.plugins.HttpTimeout
import io.ktor.client.request.accept
import io.ktor.client.request.bearerAuth
import io.ktor.client.request.header
import io.ktor.client.request.request
import io.ktor.client.request.setBody
import io.ktor.client.statement.bodyAsText
import io.ktor.http.ContentType
import io.ktor.http.HttpHeaders
import io.ktor.http.HttpMethod
import io.ktor.http.contentType
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.booleanOrNull
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.contentOrNull
import kotlinx.serialization.json.jsonArray
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import kotlinx.serialization.json.longOrNull
import kotlinx.serialization.json.put
import kotlin.time.Instant
import kotlin.uuid.Uuid

internal expect fun platformAuthHttpClient(): HttpClient

internal fun HttpClientConfig<*>.configureAuthClient() {
    // Credentials and one-time codes must never follow redirects.
    followRedirects = false
    install(HttpTimeout) {
        requestTimeoutMillis = 30_000
        socketTimeoutMillis = 25_000
        connectTimeoutMillis = 5_000
    }
}

internal class HttpAuthApi(
    private val client: HttpClient,
    private val baseUrl: String,
) : AuthApi {
    override suspend fun documents(): DocumentVersions =
        request(HttpMethod.Get, "/config").let {
            DocumentVersions(it.text("terms_version"), it.text("privacy_version"))
        }

    override suspend fun acceptDocuments(accessToken: String, versions: DocumentVersions) {
        request(
            HttpMethod.Post, "/me/policy-acceptance",
            buildJsonObject {
                put("terms_version", versions.terms)
                put("privacy_version", versions.privacy)
            },
            accessToken = accessToken,
        )
    }

    override suspend fun requestCode(email: String, locale: String, deviceId: String): EmailChallenge =
        request(
            HttpMethod.Post,
            "/auth/email/challenge",
            buildJsonObject {
                put("email", email)
                put("locale", locale)
            },
            extraHeader = "X-Device-ID" to deviceId,
        ).toChallenge()

    override suspend fun verify(
        challengeId: String,
        code: String,
        versions: DocumentVersions,
        deviceId: String,
    ): TokenPair = request(
        HttpMethod.Post,
        "/auth/email/verify",
        buildJsonObject {
            put("challenge_id", challengeId)
            put("code", code)
            put("terms_version", versions.terms)
            put("privacy_version", versions.privacy)
            put("device_id", deviceId)
        },
    ).toTokenPair()

    override suspend fun refresh(refreshToken: String, key: String): TokenPair = request(
        HttpMethod.Post,
        "/auth/refresh",
        buildJsonObject { put("refresh_token", refreshToken) },
        extraHeader = "Idempotency-Key" to key,
    ).toTokenPair()

    override suspend fun me(accessToken: String): AccountProfile =
        request(HttpMethod.Get, "/me", accessToken = accessToken).toAccount()

    override suspend fun saveOnboarding(accessToken: String, key: String, onboarding: PilotOnboarding) {
        request(
            HttpMethod.Post,
            "/me/pilot-onboarding",
            buildJsonObject {
                put("usage_intent", onboarding.intent.wire)
                onboarding.regionId?.let { put("region_id", it) }
                onboarding.area?.let { area ->
                    put("area_center", buildJsonObject {
                        put("lat", area.center.lat)
                        put("lon", area.center.lon)
                    })
                    put("radius_m", area.radiusMeters)
                }
                onboarding.availability?.let { put("availability", it.wire) }
            },
            accessToken = accessToken,
            extraHeader = "Idempotency-Key" to key,
        )
    }

    override suspend fun updateDisplayName(accessToken: String, displayName: String): AccountProfile =
        request(
            HttpMethod.Patch,
            "/me",
            buildJsonObject { put("display_name", displayName) },
            accessToken = accessToken,
        ).toAccount()

    override suspend fun deletionChallenge(accessToken: String): EmailChallenge =
        request(HttpMethod.Post, "/me/deletion-request/challenge", accessToken = accessToken).toChallenge()

    override suspend fun confirmDeletion(accessToken: String, challengeId: String, code: String): DeletionReceipt {
        val receipt = request(
            HttpMethod.Post, "/me/deletion-request",
            buildJsonObject {
                put("challenge_id", challengeId)
                put("code", code)
                put("confirm", true)
            },
            accessToken = accessToken,
        )
        require(receipt.text("status") == "requested")
        return DeletionReceipt(
            Instant.parse(receipt.text("cleanup_due_at")),
            receipt.getValue("exception_codes").jsonArray.map { value ->
                when (value.jsonPrimitive.content) {
                    "mandatory_payment_records" -> RetentionException.MandatoryPaymentRecords
                    "lawful_preservation" -> RetentionException.LawfulPreservation
                    else -> error("Unknown retention exception")
                }
            }.toSet(),
        )
    }

    override suspend fun logout(accessToken: String, all: Boolean) {
        request(HttpMethod.Post, if (all) "/auth/logout-all" else "/auth/logout", accessToken = accessToken)
    }

    private suspend fun request(
        verb: HttpMethod,
        path: String,
        body: JsonObject? = null,
        accessToken: String? = null,
        extraHeader: Pair<String, String>? = null,
    ): JsonObject {
        val response = client.request("$baseUrl/api/v1$path") {
            method = verb
            accept(ContentType.Application.Json)
            header(HttpHeaders.CacheControl, "no-store")
            if (accessToken != null) bearerAuth(accessToken)
            if (extraHeader != null) header(extraHeader.first, extraHeader.second)
            if (body != null) {
                contentType(ContentType.Application.Json)
                setBody(body.toString())
            }
        }
        val status = response.status.value
        if (status == 204) return JsonObject(emptyMap())
        val payload = response.bodyAsText()
        if (status !in 200..299) {
            val error = runCatching { parseObject(payload)["error"]?.jsonObject }.getOrNull()
            val code = runCatching { error?.get("code")?.jsonPrimitive?.contentOrNull }.getOrNull()
            val retry = response.headers[HttpHeaders.RetryAfter]?.toLongOrNull()
                ?: runCatching { error?.get("retry_after_seconds")?.jsonPrimitive?.longOrNull }.getOrNull()
            throw AuthApiError(status, code, retry)
        }
        return parseObject(payload)
    }
}

internal fun parseObject(text: String): JsonObject = Json.parseToJsonElement(text).jsonObject

internal fun JsonObject.text(name: String): String =
    requireNotNull(getValue(name).jsonPrimitive.contentOrNull)

internal fun JsonObject.toTokenPair() = TokenPair(
    accessToken = text("access_token"),
    accessExpiresAt = Instant.parse(text("access_expires_at")),
    refreshToken = text("refresh_token"),
    refreshExpiresAt = Instant.parse(text("refresh_expires_at")),
)

private fun JsonObject.toChallenge() = EmailChallenge(
    Uuid.parse(text("challenge_id")).toString(),
    Instant.parse(text("expires_at")),
    Instant.parse(text("resend_after")),
)

private fun JsonObject.toAccount(): AccountProfile {
    if (text("status") != "active") throw AuthApiError(403, null, null)
    return AccountProfile(
        id = Uuid.parse(text("id")).toString(),
        displayName = getValue("display_name").jsonPrimitive.contentOrNull,
        locale = text("locale"),
        usageIntent = get("usage_intent")?.jsonPrimitive?.contentOrNull?.let { value ->
            UsageIntent.entries.single { it.wire == value }
        },
        hasResponderProfile = get("has_responder_profile")?.jsonPrimitive?.booleanOrNull,
    )
}
