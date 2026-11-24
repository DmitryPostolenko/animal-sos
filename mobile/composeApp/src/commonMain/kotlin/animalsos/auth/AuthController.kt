package animalsos.auth

import animalsos.report.DraftController
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch
import kotlin.time.Clock
import kotlin.time.Duration.Companion.seconds
import kotlin.time.Instant

internal enum class AuthStage {
    Starting, Guest, Email, Code, ConfirmedCode, SignedIn, RestoreUnavailable, SigningOut, SignOutIncomplete,
}

internal enum class AuthNotice {
    InvalidInput, CodeInvalid, DocumentChanged, DocumentsUnavailable, RateLimited, Unavailable,
    StorageUnavailable, SessionEnded, SignOutUnconfirmed,
}

internal data class AuthUiState(
    val stage: AuthStage = AuthStage.Starting,
    val panelOpen: Boolean = false,
    val busy: Boolean = false,
    val challenge: EmailChallenge? = null,
    val documents: DocumentVersions? = null,
    val consentRevision: Int = 0,
    val profile: AccountProfile? = null,
    val retryAfter: Instant? = null,
    val notice: AuthNotice? = null,
)

internal class AuthController(
    private val api: AuthApi,
    private val sessions: SessionRepository,
    private val drafts: DraftController,
    private val scope: CoroutineScope,
    private val locale: String,
    installationId: () -> String,
    private val now: () -> Instant = { Clock.System.now() },
) {
    private val mutableState = MutableStateFlow(AuthUiState())
    val state = mutableState.asStateFlow()
    private val deviceId by lazy(installationId)
    private var operation: Job? = null
    private var operationVersion = 0L
    private var challengeEmail: String? = null
    private var verifiedTokens: TokenPair? = null
    private var signOutAll = false

    init {
        restore()
    }

    fun openPanel() {
        val current = state.value
        mutableState.value = if (current.stage == AuthStage.Guest) {
            AuthUiState(stage = AuthStage.Email, panelOpen = true)
        } else {
            current.copy(panelOpen = true)
        }
    }

    fun closePanel() {
        when (state.value.stage) {
            AuthStage.Email, AuthStage.Code, AuthStage.ConfirmedCode -> {
                cancelOperation()
                challengeEmail = null
                mutableState.value = AuthUiState(stage = AuthStage.Guest)
            }
            else -> {
                cancelOperation()
                update { it.copy(panelOpen = false) }
            }
        }
    }

    fun onSessionEnded(previousOwnerId: String) {
        if (state.value.profile?.id != previousOwnerId || state.value.stage != AuthStage.SignedIn) return
        cancelOperation()
        drafts.changeOwner(null)
        mutableState.value = AuthUiState(stage = AuthStage.Guest, notice = AuthNotice.SessionEnded)
    }

    fun onForeground() {
        if (state.value.stage == AuthStage.SignedIn) restore()
    }

    fun restore() = runOperation(onError = { error ->
        if (state.value.stage != AuthStage.SignedIn) {
            update { it.copy(stage = AuthStage.RestoreUnavailable) }
        }
        showError(error)
    }) {
        val profile = sessions.restore()
        currentCoroutineContext().ensureActive()
        if (profile != null) {
            signedIn(profile)
        } else {
            val ended = state.value.stage != AuthStage.Starting
            drafts.changeOwner(null)
            mutableState.value = AuthUiState(
                stage = AuthStage.Guest,
                notice = AuthNotice.SessionEnded.takeIf { ended },
            )
        }
    }

    fun requestCode(email: String) {
        val current = state.value
        if (current.stage != AuthStage.Email || blockedUntil(current.retryAfter)) return
        val address = email.trim()
        if (address.isEmpty() || address.length > 254 || '@' !in address) {
            update { it.copy(notice = AuthNotice.InvalidInput) }
            return
        }
        runOperation {
            val documents = api.documents()
            if (!documents.isLocalDemo) {
                update { it.copy(notice = AuthNotice.DocumentsUnavailable) }
                return@runOperation
            }
            requestCode(address, documents)
        }
    }

    fun resendCode() {
        val current = state.value
        val challenge = current.challenge ?: return
        val email = challengeEmail ?: return
        val documents = current.documents ?: return
        if (current.stage != AuthStage.Code || blockedUntil(challenge.resendAfter) ||
            blockedUntil(current.retryAfter)
        ) return
        runOperation { requestCode(email, documents) }
    }

    fun verify(code: String, accepted: Boolean) {
        val current = state.value
        val challenge = current.challenge ?: return
        val documents = current.documents ?: return
        if (current.stage != AuthStage.Code || !accepted || !documents.isLocalDemo ||
            blockedUntil(current.retryAfter)
        ) return
        if (now() >= challenge.expiresAt) {
            update { it.copy(notice = AuthNotice.CodeInvalid) }
            return
        }
        if (code.length != 6 || code.any { it !in '0'..'9' }) {
            update { it.copy(notice = AuthNotice.InvalidInput) }
            return
        }
        runOperation {
            val tokens = try {
                api.verify(challenge.id, code, documents, deviceId)
            } catch (error: AuthApiError) {
                if (error.code != "DOCUMENT_VERSION_CONFLICT") throw error
                currentCoroutineContext().ensureActive()
                update { it.copy(documents = null, consentRevision = it.consentRevision + 1) }
                loadDocuments()
                return@runOperation
            }
            currentCoroutineContext().ensureActive()
            verifiedTokens = tokens
            challengeEmail = null
            update { it.copy(stage = AuthStage.ConfirmedCode, challenge = null, documents = null) }
            confirmSignIn(tokens)
        }
    }

    fun reloadDocuments() {
        if (state.value.stage == AuthStage.Code && state.value.documents == null) runOperation { loadDocuments() }
    }

    fun finishSignIn() {
        val tokens = verifiedTokens ?: return
        runOperation { confirmSignIn(tokens) }
    }

    fun updateDisplayName(name: String) {
        if (state.value.stage != AuthStage.SignedIn) return
        runOperation {
            val profile = sessions.updateDisplayName(name.trim())
            currentCoroutineContext().ensureActive()
            if (profile != null) {
                signedIn(profile)
            } else {
                drafts.changeOwner(null)
                mutableState.value = AuthUiState(stage = AuthStage.Guest, notice = AuthNotice.SessionEnded)
            }
        }
    }

    fun signOut(all: Boolean) {
        cancelOperation()
        signOutAll = all
        drafts.changeOwner(null)
        mutableState.value = AuthUiState(stage = AuthStage.SigningOut)
        runOperation(onError = { error ->
            update { it.copy(stage = AuthStage.SignOutIncomplete, panelOpen = true) }
            showError(error)
        }) {
            val revoked = sessions.signOut(all)
            currentCoroutineContext().ensureActive()
            mutableState.value = AuthUiState(
                stage = AuthStage.Guest,
                notice = AuthNotice.SignOutUnconfirmed.takeUnless { revoked },
            )
        }
    }

    fun retrySignOut() = signOut(signOutAll)

    private suspend fun requestCode(email: String, documents: DocumentVersions) {
        val challenge = api.requestCode(email, locale, deviceId)
        currentCoroutineContext().ensureActive()
        challengeEmail = email
        update { it.copy(stage = AuthStage.Code, challenge = challenge, documents = documents, retryAfter = null) }
    }

    private suspend fun loadDocuments() {
        val documents = api.documents()
        currentCoroutineContext().ensureActive()
        update {
            if (documents.isLocalDemo) {
                it.copy(documents = documents, notice = AuthNotice.DocumentChanged)
            } else {
                it.copy(documents = null, notice = AuthNotice.DocumentsUnavailable)
            }
        }
    }

    private suspend fun confirmSignIn(tokens: TokenPair) {
        val profile = try {
            sessions.confirmSignIn(tokens)
        } catch (error: AuthApiError) {
            if (error.status != 401 && error.status != 403) throw error
            currentCoroutineContext().ensureActive()
            verifiedTokens = null
            update { it.copy(stage = AuthStage.Email, notice = AuthNotice.SessionEnded) }
            return
        }
        verifiedTokens = null
        signedIn(profile, closePanel = true)
    }

    private fun signedIn(profile: AccountProfile, closePanel: Boolean = false) {
        drafts.changeOwner(profile.id)
        update {
            it.copy(
                stage = AuthStage.SignedIn,
                profile = profile,
                panelOpen = it.panelOpen && !closePanel,
                retryAfter = null,
                notice = null,
            )
        }
    }

    private fun blockedUntil(deadline: Instant?): Boolean = deadline != null && now() < deadline

    private fun runOperation(
        onError: (Exception) -> Unit = ::showError,
        action: suspend () -> Unit,
    ) {
        if (state.value.busy) return
        val version = ++operationVersion
        update { it.copy(busy = true, notice = null) }
        operation = scope.launch {
            try {
                action()
            } catch (cancelled: CancellationException) {
                throw cancelled
            } catch (error: Exception) {
                currentCoroutineContext().ensureActive()
                onError(error)
            } finally {
                if (version == operationVersion) update { it.copy(busy = false) }
            }
        }
    }

    private fun cancelOperation() {
        operationVersion++
        operation?.cancel()
        operation = null
        verifiedTokens = null
        update { it.copy(busy = false) }
    }

    private fun showError(error: Exception) {
        val apiError = error as? AuthApiError
        val notice = when {
            error is SessionStorageError -> AuthNotice.StorageUnavailable
            apiError?.code == "AUTH_CHALLENGE_INVALID" -> AuthNotice.CodeInvalid
            apiError?.status == 400 -> AuthNotice.InvalidInput
            apiError?.status == 429 -> AuthNotice.RateLimited
            else -> AuthNotice.Unavailable
        }
        val retry = apiError?.retryAfterSeconds?.coerceIn(1, 3600)?.let { now() + it.seconds }
        update { it.copy(notice = notice, retryAfter = retry ?: it.retryAfter) }
    }

    private inline fun update(transform: (AuthUiState) -> AuthUiState) {
        mutableState.value = transform(state.value)
    }
}
