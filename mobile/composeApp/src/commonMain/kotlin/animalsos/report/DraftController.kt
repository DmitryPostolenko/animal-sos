package animalsos.report

import animalsos.drafts.Draft
import animalsos.drafts.DraftRepository
import animalsos.drafts.withoutLocationError
import animalsos.location.GeoPoint
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch

enum class DraftSaveStatus {
    Loading,
    Saving,
    Saved,
    Error,
}

enum class DraftErrorOperation {
    Open,
    Save,
    Delete,
}

data class DraftUiState(
    val draft: Draft? = null,
    val saveStatus: DraftSaveStatus = DraftSaveStatus.Loading,
    val observationInFuture: Boolean = false,
    val errorOperation: DraftErrorOperation? = null,
)

// Call actions on the same UI dispatcher as scope.
class DraftController(
    private val repository: DraftRepository,
    scope: CoroutineScope,
    openOnStart: Boolean = true,
) {
    private val mutableState = MutableStateFlow(DraftUiState())
    val state: StateFlow<DraftUiState> = mutableState.asStateFlow()

    // Ownership changes and deletion are ordered with in-flight storage I/O.
    // Superseded edits are skipped before they reach the repository.
    private val operations = Channel<suspend () -> Unit>(Channel.UNLIMITED)
    private var version = 0L
    private var ownerVersion = 0L
    private var ownerId: String? = null
    private var pendingTransfer: Draft? = null
    private var pendingDeletion = false

    init {
        scope.launch {
            for (operation in operations) operation()
        }
        if (openOnStart) changeOwner(null)
    }

    internal fun changeOwner(nextOwnerId: String?) {
        if (ownerVersion != 0L && ownerId == nextOwnerId) return
        val current = state.value
        val guest = current.draft?.takeIf { it.ownerId == null && !repository.isExpired(it) }
        pendingTransfer = guest?.takeIf {
            nextOwnerId != null &&
                (current.saveStatus == DraftSaveStatus.Saving || current.errorOperation == DraftErrorOperation.Save)
        }
        ownerId = nextOwnerId
        val nextVersion = ++ownerVersion
        version++
        mutableState.value = DraftUiState()
        operations.trySend { loadDraft(nextVersion) }
    }

    fun editDescription(text: String) = edit { it.copy(description = text) }

    fun editObservation(observedAtEpochMillis: Long) {
        val current = state.value
        if (current.draft == null) return
        val inFuture = repository.isObservationInFuture(observedAtEpochMillis)
        mutableState.value = current.copy(observationInFuture = inFuture)
        if (!inFuture) edit { it.copy(observedAtEpochMillis = observedAtEpochMillis) }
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

    fun confirmPoint() {
        val current = state.value
        val draft = current.draft ?: return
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
        val draft = state.value.draft ?: return
        expireIfNeeded(draft)
    }

    fun deleteDraft(expectedRequestId: String? = state.value.draft?.clientRequestId) {
        val current = state.value
        val currentId = current.draft?.clientRequestId ?: return
        if (currentId == expectedRequestId) deleteDraft(current)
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
        deleteDraft(DraftUiState())
        return true
    }

    private fun deleteDraft(recoveryState: DraftUiState) {
        pendingDeletion = true
        version++
        mutableState.value = DraftUiState()
        val currentOwner = ownerVersion
        operations.trySend {
            val deleted = storageResult { finishDeletion() }.isSuccess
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
                )
            }
        }
    }

    private fun edit(change: (Draft) -> Draft) {
        val current = state.value
        val draft = current.draft ?: return
        if (expireIfNeeded(draft)) return
        val edited = change(draft)
        if (edited == draft) return
        if (edited.withoutLocationError() == draft.withoutLocationError()) {
            mutableState.value = current.copy(draft = edited)
        } else {
            saveDraft(repository.markEdited(edited))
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
            val result = storageResult { repository.save(draft) }
            if (savingVersion == version) {
                mutableState.value = state.value.copy(
                    saveStatus = if (result.isSuccess) DraftSaveStatus.Saved else DraftSaveStatus.Error,
                    errorOperation = if (result.isSuccess) null else DraftErrorOperation.Save,
                )
            }
        }
    }

    private suspend fun loadDraft(expectedOwnerVersion: Long) {
        if (expectedOwnerVersion != ownerVersion) return
        val targetOwner = ownerId
        val transfer = pendingTransfer
        val result = storageResult {
            if (pendingDeletion) finishDeletion()
            if (transfer != null && !repository.isExpired(transfer)) {
                repository.save(transfer)
            }
            if (expectedOwnerVersion == ownerVersion) pendingTransfer = null
            repository.open(targetOwner)
        }
        if (expectedOwnerVersion != ownerVersion) return
        mutableState.value = result.fold(
            onSuccess = {
                DraftUiState(
                    draft = it,
                    saveStatus = DraftSaveStatus.Saved,
                    observationInFuture = repository.isObservationInFuture(it.observedAtEpochMillis),
                )
            },
            onFailure = {
                DraftUiState(saveStatus = DraftSaveStatus.Error, errorOperation = DraftErrorOperation.Open)
            },
        )
    }

    private suspend fun finishDeletion() {
        repository.delete()
        pendingDeletion = false
    }

    private suspend fun <T> storageResult(operation: suspend () -> T): Result<T> = try {
        Result.success(operation())
    } catch (error: CancellationException) {
        throw error
    } catch (error: Exception) {
        Result.failure(error)
    }
}
