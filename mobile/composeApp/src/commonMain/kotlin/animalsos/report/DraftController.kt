package animalsos.report

import animalsos.auth.AuthApiError
import animalsos.cases.CaseApi
import animalsos.cases.CaseConfiguration
import animalsos.cases.CaseDetail
import animalsos.drafts.Draft
import animalsos.drafts.DraftAnimal
import animalsos.drafts.DraftChoice
import animalsos.drafts.DraftObservation
import animalsos.drafts.DraftRepository
import animalsos.drafts.DraftSituation
import animalsos.drafts.DraftSlot
import animalsos.drafts.DraftState
import animalsos.drafts.DraftTarget
import animalsos.drafts.DraftUrgency
import animalsos.drafts.withoutLocationError
import animalsos.location.GeoPoint
import animalsos.location.LocationResult
import animalsos.policy.PolicyCatalog
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.CoroutineStart
import kotlinx.coroutines.Job
import kotlinx.coroutines.async
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.completeWith
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch

enum class DraftSaveStatus {
    Loading,
    NewGuest,
    Saving,
    Saved,
    Error,
}

enum class DraftErrorOperation {
    Open,
    Save,
    Delete,
}

internal enum class DraftPublicationError(val rejectedWithoutPublishing: Boolean = false) {
    Unavailable,
    OutsideCoverage(rejectedWithoutPublishing = true),
    Validation(rejectedWithoutPublishing = true),
    ReadOnly(rejectedWithoutPublishing = true),
    PolicyChanged(rejectedWithoutPublishing = true),
    RateLimited(rejectedWithoutPublishing = true),
    SessionEnded,
    Conflict,
}

internal data class DraftPublication(
    val configuration: CaseConfiguration? = null,
    val loadingConfiguration: Boolean = false,
    val error: DraftPublicationError? = null,
    val versionsMatch: Boolean = false,
) {
    val canAcceptRules: Boolean
        get() = configuration?.reportsEnabled == true &&
            versionsMatch && !loadingConfiguration
}

internal data class DraftUiState(
    val draft: Draft? = null,
    val slot: DraftSlot = DraftSlot.Primary,
    val choice: DraftChoice? = null,
    val saveStatus: DraftSaveStatus = DraftSaveStatus.Loading,
    val observationInFuture: Boolean = false,
    val errorOperation: DraftErrorOperation? = null,
    val publication: DraftPublication = DraftPublication(),
    val publishedCase: CaseDetail? = null,
    val archive: Draft? = null,
    val archiveDeleteFailed: Boolean = false,
) {
    val canPublish: Boolean
        get() {
            val current = draft ?: return false
            if (current.ownerId == null || current.ugcRulesVersion == null) return false
            return when (current.state) {
                DraftState.Draft -> saveStatus == DraftSaveStatus.Saved &&
                    current.location.isConfirmed && !current.requiresReview && !observationInFuture &&
                    publication.canAcceptRules && current.ugcRulesVersion == publication.configuration?.ugcRulesVersion
                DraftState.Submitting, DraftState.Conflict -> false
                DraftState.RetryNeeded -> true
            }
        }
}

// Call actions on the same UI dispatcher as scope.
class DraftController internal constructor(
    private val repository: DraftRepository,
    private val scope: CoroutineScope,
    private val caseApi: CaseApi?,
    openOnStart: Boolean = true,
    internal val policies: PolicyCatalog = PolicyCatalog.Development,
    private val geocodingApi: DraftGeocodingApi? = null,
    private val geocodingLocale: String = "en",
) {
    constructor(
        repository: DraftRepository,
        scope: CoroutineScope,
        openOnStart: Boolean = true,
    ) : this(repository, scope, caseApi = null, openOnStart = openOnStart)

    private val mutableState = MutableStateFlow(DraftUiState())
    internal val state: StateFlow<DraftUiState> = mutableState.asStateFlow()

    // Ownership changes and deletion are ordered with in-flight storage I/O.
    // Superseded edits are skipped before they reach the repository.
    private val operations = Channel<suspend () -> Unit>(Channel.UNLIMITED)
    private var version = 0L
    private var ownerVersion = 0L
    private var ownerId: String? = null
    private var lastVerifiedOwner: String? = null
    private var pendingOwnerCleanup = false
    private var target = DraftTarget.Primary
    private var pendingTransfer: Draft? = null
    private val pendingDeletions = mutableSetOf<DraftSlot>()
    private data class ArchiveKey(val owner: String, val requestId: String) {
        fun matches(draft: Draft?) = draft?.ownerId == owner && draft.clientRequestId == requestId
    }
    private var expiredArchive: ArchiveKey? = null
    private var draftMove: Job? = null
    private var publicationJob: Job? = null
    private var configurationJob: Job? = null

    init {
        scope.launch {
            for (operation in operations) operation()
        }
        if (openOnStart) changeOwner(null)
    }

    internal fun changeOwner(nextOwnerId: String?) {
        if (ownerVersion != 0L && target != DraftTarget.Unverified && ownerId == nextOwnerId) return
        // A failed or superseded sign-out must still clear private rows before the same owner can return.
        if (nextOwnerId == null || (lastVerifiedOwner != null && lastVerifiedOwner != nextOwnerId)) {
            pendingOwnerCleanup = true
        }
        lastVerifiedOwner = nextOwnerId
        val nextVersion = resetOwner(nextOwnerId)
        operations.trySend { loadDraft(nextVersion) }
    }

    internal fun openUnverifiedGuest() {
        if (target == DraftTarget.Unverified) return
        val nextVersion = resetOwner(null, DraftTarget.Unverified)
        operations.trySend { loadDraft(nextVersion) }
    }

    internal fun chooseDraft(requestId: String, choice: DraftChoice, renderedOwnerId: String?) {
        val current = state.value
        val draft = current.draft ?: return
        // Two sessions can see the same unowned guest and the same choice.
        if (renderedOwnerId != ownerId || (choice == DraftChoice.AttachGuest && renderedOwnerId == null) ||
            current.choice != choice || draft.clientRequestId != requestId || target == DraftTarget.Unverified ||
            current.saveStatus != DraftSaveStatus.Saved || draft.state == DraftState.Submitting ||
            current.publishedCase != null || expireIfNeeded(draft)
        ) return
        val next = if (choice == DraftChoice.OpenGuest) DraftTarget.OfflineGuest else DraftTarget.Primary
        val nextVersion = resetOwner(ownerId, next)
        operations.trySend { loadDraft(nextVersion, requestId.takeIf { choice == DraftChoice.AttachGuest }) }
    }

    internal fun archiveConflict(requestId: String, renderedOwnerId: String) {
        val current = state.value
        val draft = current.draft ?: return
        if (ownerId != renderedOwnerId || draft.ownerId != renderedOwnerId || draft.clientRequestId != requestId ||
            draft.state != DraftState.Conflict || current.slot != DraftSlot.Primary ||
            current.saveStatus != DraftSaveStatus.Saved || current.archive != null || expireIfNeeded(draft)
        ) return
        val nextVersion = resetOwner(renderedOwnerId)
        operations.trySend { loadDraft(nextVersion, archiveRequestId = requestId) }
    }

    internal fun deleteArchive(requestId: String, renderedOwnerId: String) {
        val key = ArchiveKey(renderedOwnerId, requestId)
        if (ownerId != renderedOwnerId || !key.matches(state.value.archive)) return
        hideExpiredArchive()
        enqueueArchiveDeletion(key)
    }

    private fun hideExpiredArchive() {
        val current = state.value
        val archived = current.archive ?: return
        val owner = archived.ownerId ?: return
        if (owner == ownerId && repository.isExpired(archived)) {
            expiredArchive = ArchiveKey(owner, archived.clientRequestId)
            mutableState.value = current.copy(archive = null, archiveDeleteFailed = false)
        }
    }

    private fun enqueueArchiveDeletion(key: ArchiveKey) {
        val expectedOwner = ownerVersion
        operations.trySend {
            if (ownerVersion != expectedOwner || ownerId != key.owner ||
                (expiredArchive != key && !key.matches(state.value.archive))
            ) return@trySend
            val deleted = operationResult { repository.deleteArchive(key.requestId, key.owner) }
            if (ownerVersion != expectedOwner) return@trySend
            if (deleted.isSuccess && expiredArchive == key) expiredArchive = null
            val latest = state.value
            if (key.matches(latest.archive)) {
                mutableState.value = latest.copy(
                    archive = latest.archive.takeIf { deleted.isFailure },
                    archiveDeleteFailed = deleted.isFailure,
                )
                hideExpiredArchive()
            }
        }
    }

    internal fun beginDeletedOwnerCleanup(owner: String) {
        check(ownerId == owner)
        lastVerifiedOwner = null
        resetOwner(null)
        pendingDeletions += DraftSlot.Primary
        pendingDeletions += DraftSlot.Archive
    }

    internal suspend fun finishDeletedOwnerCleanup() {
        val completed = CompletableDeferred<Unit>()
        val expectedOwner = ownerVersion
        operations.send {
            val result = operationResult {
                finishDeletion()
                loadDraft(expectedOwner)
            }
            completed.completeWith(result)
        }
        completed.await()
    }

    private fun resetOwner(nextOwnerId: String?, nextTarget: DraftTarget = DraftTarget.Primary): Long {
        draftMove?.cancel()
        publicationJob?.cancel()
        configurationJob?.cancel()
        val current = state.value
        val guest = current.draft?.takeIf { it.ownerId == null && !repository.isExpired(it) }
        if (current.draft != null) {
            pendingTransfer = guest?.takeIf {
                (nextOwnerId != null || current.slot == DraftSlot.OfflineGuest) &&
                    (current.saveStatus == DraftSaveStatus.Saving || current.errorOperation == DraftErrorOperation.Save)
            }
        }
        if (ownerId != nextOwnerId) expiredArchive = null
        target = nextTarget
        ownerId = nextOwnerId
        val nextVersion = ++ownerVersion
        version++
        mutableState.value = DraftUiState()
        return nextVersion
    }

    fun editDescription(text: String) = edit { it.copy(description = text) }

    fun editAnimalType(animalType: DraftAnimal) = edit { it.copy(animalType = animalType) }

    fun editSituation(situation: DraftSituation) = edit { it.copy(situation = situation) }

    fun editUrgency(urgency: DraftUrgency) = edit { it.copy(urgency = urgency) }

    fun editObservationFlag(observation: DraftObservation, selected: Boolean) = edit {
        val observations = if (selected) it.observations + observation else it.observations - observation
        it.copy(observations = observations)
    }

    fun editPrivateLandmark(text: String) = edit { it.copy(privateLandmark = text) }

    fun editReporterIsNearby(nearby: Boolean) = edit { it.copy(reporterIsNearby = nearby) }

    fun editObservation(observedAtEpochMillis: Long) {
        val current = state.value
        val draft = current.draft ?: return
        if (draft.state != DraftState.Draft || expireIfNeeded(draft)) return
        val inFuture = repository.isObservationInFuture(observedAtEpochMillis)
        mutableState.value = current.copy(observationInFuture = inFuture)
        if (!inFuture) edit {
            it.copy(observedAtEpochMillis = observedAtEpochMillis, observationIsDefault = false)
        }
    }

    fun editLatitude(text: String) = edit { draft ->
        if (text == draft.location.latitudeText) draft
        else draft.copy(location = draft.location.editLatitude(text))
    }

    fun editLongitude(text: String) = edit { draft ->
        if (text == draft.location.longitudeText) draft
        else draft.copy(location = draft.location.editLongitude(text))
    }

    fun selectPoint(point: GeoPoint) = edit { it.copy(location = it.location.select(point)) }

    fun selectDeviceLocation(fix: LocationResult.Found) = edit { it.copy(location = it.location.select(fix)) }

    internal fun createGeocoding(
        draft: Draft, slot: DraftSlot, config: GeocodingConfig, lookupScope: CoroutineScope,
    ): DraftGeocoding? {
        val api = geocodingApi ?: return null
        val owner = draft.ownerId ?: return null
        val expectedOwnerVersion = ownerVersion
        return DraftGeocoding(api, owner, geocodingLocale, config, lookupScope) {
            val now = state.value
            val current = now.draft
            ownerVersion == expectedOwnerVersion && owner == ownerId && now.slot == slot &&
                current != null && current.ownerId == owner && current.clientRequestId == draft.clientRequestId &&
                current.state == DraftState.Draft && now.publishedCase == null &&
                !repository.isExpired(current) && now.publication.configuration?.geocoding == config
        }
    }

    internal fun selectAddress(point: GeoPoint) = edit { it.copy(location = it.location.selectAddress(point)) }

    internal fun acceptPrivateAddress(geocoding: DraftGeocoding) {
        val draft = state.value.draft ?: return
        if (draft.privateLandmark.isNotBlank()) return
        val label = geocoding.takeReverseLabel(draft.location.confirmedPoint) ?: return
        edit { it.copy(privateLandmark = label) }
    }

    internal fun lookupConfirmedAddress(geocoding: DraftGeocoding) {
        // Confirmation remains a local action; only the separate lookup button calls this.
        val point = state.value.draft?.location?.confirmedPoint ?: return
        geocoding.lookupAddress(point) { state.value.draft?.location?.confirmedPoint == point }
    }

    fun confirmPoint() {
        val current = state.value
        val draft = current.draft ?: return
        if (draft.state != DraftState.Draft || expireIfNeeded(draft)) return
        if (current.observationInFuture || repository.isObservationInFuture(draft.observedAtEpochMillis)) {
            mutableState.value = current.copy(observationInFuture = true)
            return
        }
        edit {
            val location = it.location.confirm()
            it.copy(location = location, requiresReview = it.requiresReview && !location.isConfirmed)
        }
    }

    fun onForeground() {
        hideExpiredArchive()
        expiredArchive?.let(::enqueueArchiveDeletion)
        val draft = state.value.draft ?: return
        expireIfNeeded(draft)
    }

    fun deleteDraft(
        expectedRequestId: String? = state.value.draft?.clientRequestId,
        expectedSlot: DraftSlot = state.value.slot,
    ) {
        val current = state.value
        val draft = current.draft ?: return
        if (current.slot == expectedSlot && draft.state == DraftState.Draft && draft.clientRequestId == expectedRequestId) {
            deleteDraft(current)
        }
    }

    internal fun acceptRules(accepted: Boolean) {
        val current = state.value
        if (current.draft?.ownerId == null || (accepted && !current.publication.canAcceptRules)) return
        val acceptedVersion = current.publication.configuration?.ugcRulesVersion.takeIf { accepted }
        edit(reportInput = false) { it.copy(ugcRulesVersion = acceptedVersion) }
    }

    internal fun onDocumentsAccepted() {
        val current = state.value
        if (current.publication.error == DraftPublicationError.PolicyChanged) {
            mutableState.value = current.copy(publication = current.publication.copy(error = null))
        }
        loadPublicationConfiguration()
    }

    internal fun loadPublicationConfiguration() {
        val api = caseApi ?: return
        val current = state.value
        if (ownerId == null || current.draft?.ownerId != ownerId || current.publication.loadingConfiguration) return
        val expectedOwner = ownerVersion
        mutableState.value = current.copy(publication = current.publication.copy(loadingConfiguration = true))
        configurationJob = scope.launch {
            val result = operationResult { api.configuration() }
            if (expectedOwner != ownerVersion) return@launch
            val latest = state.value
            val config = result.getOrNull()
            mutableState.value = latest.copy(
                publication = latest.publication.copy(
                    configuration = config,
                    versionsMatch = config != null && config.ugcRulesVersion == policies.rulesVersion &&
                        (policies.isDevelopment || config.documents == policies.versions),
                    loadingConfiguration = false,
                    error = latest.publication.error.takeUnless { error ->
                        config != null && latest.draft?.state == DraftState.Draft && (
                            error == DraftPublicationError.Unavailable ||
                                (error == DraftPublicationError.ReadOnly && config.reportsEnabled)
                            )
                    } ?: DraftPublicationError.Unavailable.takeIf { result.isFailure },
                ),
            )
        }
    }

    internal fun publishDraft() {
        val api = caseApi ?: return
        val current = state.value
        val draft = current.draft ?: return
        if (!current.canPublish || expireIfNeeded(draft)) return
        if (draft.state == DraftState.Draft && repository.isObservationInFuture(draft.observedAtEpochMillis)) {
            mutableState.value = current.copy(observationInFuture = true)
            return
        }
        val expectedOwner = ownerVersion
        val submitting = draft.copy(state = DraftState.Submitting)
        val frozen = if (draft.state == DraftState.Draft) repository.markEdited(submitting) else submitting
        val savingVersion = ++version
        mutableState.value = current.copy(
            draft = frozen,
            saveStatus = DraftSaveStatus.Saving,
            errorOperation = null,
            publication = current.publication.copy(error = null),
        )
        operations.trySend {
            if (savingVersion != version) return@trySend
            val saved = operationResult { repository.save(frozen) }
            if (savingVersion != version) return@trySend
            if (saved.isFailure) {
                mutableState.value = state.value.copy(
                    draft = draft,
                    saveStatus = DraftSaveStatus.Error,
                    errorOperation = DraftErrorOperation.Save,
                )
                return@trySend
            }
            mutableState.value = state.value.copy(saveStatus = DraftSaveStatus.Saved)
            publicationJob = scope.launch {
                if (!isCurrentSubmission(expectedOwner, frozen)) return@launch
                val result = operationResult { api.publish(saved.getOrThrow()) }
                if (!isCurrentSubmission(expectedOwner, frozen)) return@launch
                result.fold(
                    onSuccess = { confirmed ->
                        deleteDraft(DraftUiState(publishedCase = confirmed))
                    },
                    onFailure = { finishPublicationFailure(frozen, publicationError(it)) },
                )
            }
        }
    }

    internal fun clearPublishedCase() {
        mutableState.value = state.value.copy(publishedCase = null)
    }

    fun retry() {
        val current = state.value
        when (current.errorOperation) {
            DraftErrorOperation.Open -> {
                mutableState.value = DraftUiState()
                val currentOwner = ownerVersion
                operations.trySend { loadDraft(currentOwner) }
            }
            DraftErrorOperation.Save -> {
                val draft = current.draft ?: return
                if (!expireIfNeeded(draft)) saveDraft(draft)
            }
            DraftErrorOperation.Delete -> deleteDraft(current)
            null -> Unit
        }
    }

    private fun expireIfNeeded(draft: Draft): Boolean {
        if (!repository.isExpired(draft)) return false
        publicationJob?.cancel()
        deleteDraft(DraftUiState())
        return true
    }

    private fun deleteDraft(recoveryState: DraftUiState) {
        if (pendingDeletions.isEmpty()) pendingDeletions += state.value.slot
        version++
        mutableState.value = DraftUiState(
            publication = state.value.publication,
            publishedCase = recoveryState.publishedCase,
        )
        val currentOwner = ownerVersion
        operations.trySend {
            val deleted = operationResult { finishDeletion() }.isSuccess
            if (currentOwner != ownerVersion) return@trySend
            if (deleted) {
                loadDraft(currentOwner)
            } else {
                val recovery = if (recoveryState.draft?.let(repository::isExpired) == true) {
                    DraftUiState()
                } else {
                    recoveryState
                }
                mutableState.value = recovery.copy(
                    saveStatus = DraftSaveStatus.Error,
                    errorOperation = DraftErrorOperation.Delete,
                    publication = state.value.publication,
                    publishedCase = state.value.publishedCase,
                )
            }
        }
    }

    private fun edit(reportInput: Boolean = true, change: (Draft) -> Draft) {
        val current = state.value
        val draft = current.draft ?: return
        if (expireIfNeeded(draft)) return
        if (draft.state != DraftState.Draft) return
        val edited = change(draft)
        if (edited == draft) return
        if (edited.withoutLocationError() == draft.withoutLocationError()) {
            mutableState.value = current.copy(draft = edited)
        } else {
            saveDraft(repository.markEdited(edited, reportInput))
        }
    }

    private fun saveDraft(draft: Draft) {
        val savingVersion = ++version
        mutableState.value = state.value.copy(
            draft = draft,
            saveStatus = DraftSaveStatus.Saving,
            errorOperation = null,
        )
        operations.trySend {
            if (savingVersion != version) return@trySend
            val result = operationResult { repository.save(draft) }
            if (savingVersion == version) {
                mutableState.value = state.value.copy(
                    saveStatus = if (result.isSuccess) DraftSaveStatus.Saved else DraftSaveStatus.Error,
                    errorOperation = if (result.isSuccess) null else DraftErrorOperation.Save,
                )
            }
        }
    }

    private suspend fun loadDraft(
        expectedOwnerVersion: Long,
        attachGuestId: String? = null,
        archiveRequestId: String? = null,
    ) {
        if (expectedOwnerVersion != ownerVersion) return
        val targetOwner = ownerId
        val requested = target
        val transfer = pendingTransfer
        fun stillCurrent() = expectedOwnerVersion == ownerVersion && requested == target && targetOwner == ownerId
        val result = operationResult {
            finishDeletion()
            check(stillCurrent())
            // A previous expiry may still occupy the single archive slot after an I/O failure.
            expiredArchive?.let { key ->
                check(key.owner == targetOwner)
                repository.deleteArchive(key.requestId, key.owner)
                check(stillCurrent())
                expiredArchive = null
            }
            val saveGuest = transfer?.takeUnless(repository::isExpired)
            if (requested != DraftTarget.Unverified && (pendingOwnerCleanup || saveGuest != null)) {
                repository.purgePreviousOwner(if (pendingOwnerCleanup) null else targetOwner)
                check(stillCurrent())
                pendingOwnerCleanup = false
            }
            if (saveGuest != null) repository.save(saveGuest)
            check(stillCurrent())
            if (pendingTransfer === transfer) pendingTransfer = null
            if (attachGuestId != null || archiveRequestId != null) coroutineScope {
                val task = async(start = CoroutineStart.LAZY) {
                    check(stillCurrent())
                    val verified = checkNotNull(targetOwner)
                    if (archiveRequestId != null) repository.archiveConflict(archiveRequestId, verified)
                    else repository.attachGuest(checkNotNull(attachGuestId), verified)
                }
                draftMove = task
                try {
                    task.await()
                } finally {
                    draftMove = null
                }
            }
            check(stillCurrent())
            val selection = repository.openEditor(targetOwner, requested)
            check(stillCurrent())
            val opened = selection.draft
            if (caseApi != null && opened.state == DraftState.RetryNeeded && opened.ugcRulesVersion == null) {
                // Older builds had no publication operation or accepted rules version.
                selection.copy(draft = repository.save(opened.copy(state = DraftState.Draft)))
            } else {
                selection
            }
        }
        if (expectedOwnerVersion != ownerVersion) return
        val current = state.value
        mutableState.value = result.fold(
            onSuccess = {
                DraftUiState(
                    draft = it.draft,
                    slot = it.slot,
                    choice = it.choice,
                    saveStatus = if (it.newGuest) DraftSaveStatus.NewGuest else DraftSaveStatus.Saved,
                    archive = it.archive,
                    observationInFuture = !it.draft.observationIsDefault &&
                        repository.isObservationInFuture(it.draft.observedAtEpochMillis),
                    publication = if (it.draft.state == DraftState.Conflict) {
                        current.publication.copy(error = DraftPublicationError.Conflict)
                    } else {
                        current.publication
                    },
                    publishedCase = current.publishedCase,
                )
            },
            onFailure = {
                current.copy(saveStatus = DraftSaveStatus.Error, errorOperation = DraftErrorOperation.Open)
            },
        )
        if (result.isSuccess && current.publication.configuration == null) loadPublicationConfiguration()
    }

    private fun isCurrentSubmission(expectedOwner: Long, frozen: Draft): Boolean {
        val current = state.value.draft
        return expectedOwner == ownerVersion && current?.state == DraftState.Submitting &&
            current.clientRequestId == frozen.clientRequestId && current.ownerId == frozen.ownerId
    }

    private fun finishPublicationFailure(frozen: Draft, error: DraftPublicationError) {
        val current = state.value
        val draft = if (error == DraftPublicationError.Conflict) {
            frozen.copy(state = DraftState.Conflict)
        } else if (error.rejectedWithoutPublishing) {
            frozen.copy(
                state = DraftState.Draft,
                ugcRulesVersion = frozen.ugcRulesVersion.takeUnless { error == DraftPublicationError.PolicyChanged },
            )
        } else {
            frozen.copy(state = DraftState.RetryNeeded)
        }
        mutableState.value = current.copy(publication = current.publication.copy(error = error))
        saveDraft(draft)
        if (error == DraftPublicationError.PolicyChanged || error == DraftPublicationError.ReadOnly) {
            loadPublicationConfiguration()
        }
    }

    private suspend fun finishDeletion() {
        for (slot in pendingDeletions.toList()) {
            repository.delete(slot)
            pendingDeletions.remove(slot)
        }
    }

    private suspend fun <T> operationResult(operation: suspend () -> T): Result<T> = try {
        Result.success(operation())
    } catch (error: CancellationException) {
        currentCoroutineContext().ensureActive()
        Result.failure(error)
    } catch (error: Exception) {
        Result.failure(error)
    }
}

private fun publicationError(error: Throwable): DraftPublicationError {
    if (error !is AuthApiError) return DraftPublicationError.Unavailable
    return when (error.status to error.code) {
        400 to "OUTSIDE_SERVICE_AREA" -> DraftPublicationError.OutsideCoverage
        400 to "VALIDATION_FAILED" -> DraftPublicationError.Validation
        403 to "SERVICE_READ_ONLY" -> DraftPublicationError.ReadOnly
        409 to "DOCUMENT_VERSION_CONFLICT" -> DraftPublicationError.PolicyChanged
        409 to "IDEMPOTENCY_KEY_REUSED", 409 to "CLIENT_REQUEST_ID_REUSED" -> DraftPublicationError.Conflict
        429 to "RATE_LIMITED" -> DraftPublicationError.RateLimited
        else -> if (error.status == 401) DraftPublicationError.SessionEnded else DraftPublicationError.Unavailable
    }
}
