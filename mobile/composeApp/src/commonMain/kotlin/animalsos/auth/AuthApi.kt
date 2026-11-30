package animalsos.auth

import animalsos.responder.ResponderArea
import animalsos.responder.ResponderAvailability
import kotlin.time.Instant

interface SecureSessionStore {
    @Throws(Exception::class)
    fun read(): String?
    @Throws(Exception::class)
    fun write(value: String)
    @Throws(Exception::class)
    fun clear()
}

internal data class DocumentVersions(val terms: String, val privacy: String) {
    val isLocalDemo: Boolean
        get() = terms == "demo-terms-v1" && privacy == "demo-privacy-v1"
}

internal data class EmailChallenge(
    val id: String,
    val expiresAt: Instant,
    val resendAfter: Instant,
)

internal enum class RetentionException { MandatoryPaymentRecords, LawfulPreservation }

internal data class DeletionReceipt(val cleanupDueAt: Instant, val exceptions: Set<RetentionException>)

internal class TokenPair(
    val accessToken: String,
    val accessExpiresAt: Instant,
    val refreshToken: String,
    val refreshExpiresAt: Instant,
)

internal enum class UsageIntent(val wire: String) {
    RequestHelp("request_help"),
    OfferHelp("offer_help"),
    Both("both"),
}

internal data class PilotOnboarding(
    val intent: UsageIntent,
    val regionId: String? = null,
    val area: ResponderArea? = null,
    val availability: ResponderAvailability? = null,
) {
    override fun toString(): String = "PilotOnboarding"
}

internal data class AccountProfile(
    val id: String,
    val displayName: String?,
    val locale: String,
    val usageIntent: UsageIntent? = null,
    val hasResponderProfile: Boolean? = null,
)

internal class AuthApiError(
    val status: Int,
    val code: String?,
    val retryAfterSeconds: Long?,
) : Exception()

internal interface AuthApi {
    suspend fun documents(): DocumentVersions
    suspend fun acceptDocuments(accessToken: String, versions: DocumentVersions)
    suspend fun requestCode(email: String, locale: String, deviceId: String): EmailChallenge
    suspend fun verify(challengeId: String, code: String, versions: DocumentVersions, deviceId: String): TokenPair
    suspend fun refresh(refreshToken: String, key: String): TokenPair
    suspend fun me(accessToken: String): AccountProfile
    suspend fun saveOnboarding(accessToken: String, key: String, onboarding: PilotOnboarding)
    suspend fun updateDisplayName(accessToken: String, displayName: String): AccountProfile
    suspend fun deletionChallenge(accessToken: String): EmailChallenge
    suspend fun confirmDeletion(accessToken: String, challengeId: String, code: String): DeletionReceipt
    suspend fun logout(accessToken: String, all: Boolean)
}
