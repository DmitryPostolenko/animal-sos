package animalsos.auth

import animalsos.policy.PolicyCatalog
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
import kotlin.uuid.Uuid

internal enum class AuthStage {
    Starting, Guest, Email, Code, ConfirmedCode, SignedIn, RestoreUnavailable, SigningOut, SignOutIncomplete, DeletionCleanup,
}

internal enum class AccountPage { Profile, Policies, PilotOnboarding, Account, Delete, DeletionCode, SubmittingDeletion }

internal enum class AuthNotice {
    InvalidInput, CodeInvalid, DocumentChanged, DocumentsUnavailable, RateLimited, Unavailable,
    StorageUnavailable, SessionEnded, SignOutUnconfirmed, DocumentsAccepted,
}

internal data class AuthUiState(
    val stage: AuthStage = AuthStage.Starting,
    val panelOpen: Boolean = false,
    val accountPage: AccountPage = AccountPage.Profile,
    val deletionChallenge: EmailChallenge? = null,
    val deletionReceipt: DeletionReceipt? = null,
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
    internal val policies: PolicyCatalog = PolicyCatalog.Development,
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
    private var pendingOnboarding: Pair<PilotOnboarding, String>? = null

    init {
        drafts.openUnverifiedGuest()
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
        if (deletionInProgress()) return
        when (state.value.stage) {
            AuthStage.Email, AuthStage.Code, AuthStage.ConfirmedCode -> {
                cancelOperation()
                challengeEmail = null
                mutableState.value = AuthUiState(stage = AuthStage.Guest)
            }
            else -> {
                cancelOperation()
                update { it.copy(panelOpen = false, accountPage = AccountPage.Profile, deletionChallenge = null, deletionReceipt = null) }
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
        if (state.value.stage == AuthStage.SignedIn && !deletionInProgress()) restore()
    }

    fun restore() = runOperation(onError = { error ->
        if (state.value.stage != AuthStage.SignedIn) {
            drafts.openUnverifiedGuest()
            update { it.copy(stage = AuthStage.RestoreUnavailable) }
        }
        showError(error)
    }) {
        if (deletionInProgress()) return@runOperation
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
            if (documents != policies.versions) {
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
        if (current.stage != AuthStage.Code || !accepted || documents != policies.versions ||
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

    fun openPolicies() {
        navigateAccount(AccountPage.Profile, AccountPage.Policies)
        reloadPolicies()
    }

    fun reloadPolicies() {
        val current = state.value
        if (current.stage != AuthStage.SignedIn || current.accountPage != AccountPage.Policies || current.busy) return
        update { it.copy(documents = null, consentRevision = it.consentRevision + 1) }
        runOperation {
            val published = api.documents()
            currentCoroutineContext().ensureActive()
            if (published == policies.versions) update { it.copy(documents = published) }
            else update { it.copy(notice = AuthNotice.DocumentsUnavailable) }
        }
    }

    fun acceptCurrentPolicies(accepted: Boolean) {
        val current = state.value
        val owner = current.profile?.id ?: return
        val documents = current.documents ?: return
        if (!accepted || documents != policies.versions || current.accountPage != AccountPage.Policies ||
            current.stage != AuthStage.SignedIn || current.busy
        ) return
        runOperation {
            try {
                sessions.authenticatedForOwner(owner) { token -> api.acceptDocuments(token, documents) }
            } catch (error: AuthApiError) {
                if (error.code != "DOCUMENT_VERSION_CONFLICT") throw error
                currentCoroutineContext().ensureActive()
                update { it.copy(documents = null, consentRevision = it.consentRevision + 1, notice = AuthNotice.DocumentsUnavailable) }
                return@runOperation
            }
            currentCoroutineContext().ensureActive()
            update { it.copy(accountPage = AccountPage.Profile, documents = null, notice = AuthNotice.DocumentsAccepted) }
            drafts.onDocumentsAccepted()
        }
    }

    fun openPilotOnboarding() = navigateAccount(AccountPage.Profile, AccountPage.PilotOnboarding)

    fun savePilotOnboarding(onboarding: PilotOnboarding, onSaved: () -> Unit) {
        val current = state.value
        val owner = current.profile?.id ?: return
        if (current.stage != AuthStage.SignedIn || current.accountPage != AccountPage.PilotOnboarding || current.busy) return
        val key = pendingOnboarding?.takeIf { it.first == onboarding }?.second ?: Uuid.random().toString()
        pendingOnboarding = onboarding to key
        runOperation {
            val profile = sessions.authenticatedForOwner(owner) { token ->
                api.saveOnboarding(token, key, onboarding)
                api.me(token).also { check(it.id == owner) }
            }
            currentCoroutineContext().ensureActive()
            pendingOnboarding = null
            signedIn(profile, closePanel = true, accountPage = AccountPage.Profile)
            onSaved()
        }
    }

    fun openAccount() = navigateAccount(AccountPage.Profile, AccountPage.Account)

    fun explainDeletion() = navigateAccount(AccountPage.Account, AccountPage.Delete)

    private fun navigateAccount(from: AccountPage, to: AccountPage) {
        val current = state.value
        if (current.stage == AuthStage.SignedIn && current.accountPage == from && !current.busy) {
            update { it.copy(accountPage = to, notice = null) }
        }
    }

    fun requestDeletionCode() {
        val current = state.value
        val owner = current.profile?.id ?: return
        if (current.stage != AuthStage.SignedIn ||
            current.accountPage !in setOf(AccountPage.Delete, AccountPage.DeletionCode) ||
            blockedUntil(current.retryAfter) || blockedUntil(current.deletionChallenge?.resendAfter)
        ) return
        runOperation {
            val challenge = sessions.authenticatedForOwner(owner, api::deletionChallenge)
            currentCoroutineContext().ensureActive()
            update { it.copy(accountPage = AccountPage.DeletionCode, deletionChallenge = challenge, retryAfter = null) }
        }
    }

    fun confirmDeletion(code: String) {
        val current = state.value
        val owner = current.profile?.id ?: return
        val challenge = current.deletionChallenge ?: return
        if (current.stage != AuthStage.SignedIn || current.accountPage != AccountPage.DeletionCode ||
            current.busy || blockedUntil(current.retryAfter)
        ) return
        if (now() >= challenge.expiresAt || code.length != 6 || code.any { it !in '0'..'9' }) {
            update { it.copy(notice = AuthNotice.CodeInvalid) }
            return
        }
        update { it.copy(accountPage = AccountPage.SubmittingDeletion) }
        runOperation(onError = { error ->
            if (state.value.stage == AuthStage.SignedIn) update { it.copy(accountPage = AccountPage.DeletionCode) }
            showError(error)
        }) {
            sessions.confirmDeletion(owner, challenge.id, code) { receipt ->
                mutableState.value = AuthUiState(
                    stage = AuthStage.DeletionCleanup, panelOpen = true, busy = true, deletionReceipt = receipt,
                )
                drafts.beginDeletedOwnerCleanup(owner)
            }
            finishDeletionCleanup()
        }
    }

    fun retryDeletionCleanup() {
        if (state.value.stage == AuthStage.DeletionCleanup) runOperation { finishDeletionCleanup() }
    }

    private suspend fun finishDeletionCleanup() {
        try {
            sessions.clearDeletedSession()
        } finally {
            drafts.finishDeletedOwnerCleanup()
        }
        update { it.copy(stage = AuthStage.Guest, notice = null) }
    }

    private fun deletionInProgress() = state.value.accountPage == AccountPage.SubmittingDeletion ||
        state.value.stage == AuthStage.DeletionCleanup

    fun signOut(all: Boolean) {
        if (deletionInProgress()) return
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
            if (documents == policies.versions) {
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
        val prompt = profile.usageIntent == null && profile.hasResponderProfile == false
        signedIn(profile, closePanel = !prompt, accountPage = AccountPage.PilotOnboarding.takeIf { prompt })
    }

    private fun signedIn(
        profile: AccountProfile,
        closePanel: Boolean = false,
        accountPage: AccountPage? = null,
    ) {
        drafts.changeOwner(profile.id)
        update {
            it.copy(
                stage = AuthStage.SignedIn,
                profile = profile,
                accountPage = accountPage ?: if (it.profile?.id == profile.id) it.accountPage else AccountPage.Profile,
                deletionChallenge = it.deletionChallenge.takeIf { _ -> it.profile?.id == profile.id },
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
        pendingOnboarding = null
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
