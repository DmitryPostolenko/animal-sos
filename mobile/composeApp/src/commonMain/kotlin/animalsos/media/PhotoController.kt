package animalsos.media

import animalsos.auth.AuthApiError
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.delay
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch
import kotlin.uuid.Uuid

internal enum class UploadStep { Idle, Choosing, Selected, Sending, Retry }

internal data class PhotoUiState(
    val enabled: Boolean = false,
    val upload: UploadStep = UploadStep.Idle,
    val failure: Boolean = false,
    val quotaReached: Boolean = false,
    val sensitivity: Sensitivity = Sensitivity.Unknown,
    val opening: String? = null,
    val visible: OpenedPhoto? = null,
    val removing: Boolean = false,
)

private class Selection(val bytes: ByteArray, val type: String, var reserveKey: String, var completeKey: String) {
    var ticket: UploadTicket? = null
    var uploaded = false
}

// All platform callbacks and actions are delivered on the presentation dispatcher.
internal class PhotoController(
    private val api: PhotoApi,
    private val picker: PhotoPicker?,
    private val owner: String,
    private val caseId: String,
    private val reporter: Boolean,
    private val scope: CoroutineScope,
    private val currentOwner: () -> String?,
    private val foreground: () -> Boolean,
    private val refresh: () -> Unit,
    private val newId: () -> String = { Uuid.random().toString() },
) {
    private val mutable = MutableStateFlow(PhotoUiState())
    val state = mutable.asStateFlow()
    private var photos = emptyList<Photo>()
    private var activeCase = false
    private var generation = 0L
    private var selection: Selection? = null
    private var viewJob: Job? = null
    private var uploadJob: Job? = null
    private var deleteJob: Job? = null
    private fun current() = currentOwner() == owner && foreground()

    fun projection(items: List<Photo>, canAttach: Boolean, checking: Boolean = false) {
        if (checking || photos != items) close()
        photos = items
        activeCase = reporter && canAttach && items.size < 3
        if (!activeCase && !checking && state.value.upload != UploadStep.Idle) discardSelection()
    }

    suspend fun loadConfiguration() {
        if (picker == null || !reporter || !current()) return
        mutable.value = mutable.value.copy(enabled = false)
        val enabled = try { api.uploadEnabled() } catch (e: CancellationException) { throw e } catch (_: Exception) { false }
        currentCoroutineContext().ensureActive()
        if (current()) mutable.value = mutable.value.copy(enabled = enabled)
    }

    fun pick(source: PhotoSource) {
        if (!current() || !activeCase || !state.value.enabled || state.value.quotaReached || state.value.upload != UploadStep.Idle) return
        val nativePicker = picker ?: return
        val expected = ++generation
        mutable.value = mutable.value.copy(upload = UploadStep.Choosing, failure = false)
        fun pending() = expected == generation && currentOwner() == owner && state.value.upload == UploadStep.Choosing
        nativePicker.pick(source, object : PhotoSelectionCallback {
            override fun selected(bytes: ByteArray, contentType: String) {
                if (!pending() || bytes.size !in 1..MaxPhotoBytes || contentType !in photoTypes) {
                    bytes.fill(0)
                    unavailable()
                    return
                }
                selection = Selection(bytes, contentType, newId(), newId())
                mutable.value = mutable.value.copy(upload = UploadStep.Selected)
            }

            override fun cancelled() { if (pending()) discardSelection() }
            override fun unavailable() {
                if (pending()) {
                    discardSelection()
                    mutable.value = mutable.value.copy(failure = true)
                }
            }
        })
    }

    fun assess(level: Sensitivity) {
        if (state.value.upload == UploadStep.Selected) mutable.value = mutable.value.copy(sensitivity = level)
    }

    fun upload() {
        val selected = selection ?: return
        if (!current() || !activeCase || !state.value.enabled || state.value.upload !in setOf(UploadStep.Selected, UploadStep.Retry)) return
        val level = state.value.sensitivity
        mutable.value = mutable.value.copy(upload = UploadStep.Sending, failure = false)
        uploadJob = scope.launch {
            try {
                if (!selected.uploaded) {
                    val ticket = selected.ticket ?: api.reserve(owner, caseId, selected.reserveKey, selected.type, selected.bytes.size, level)
                    currentCoroutineContext().ensureActive()
                    if (!current() || selection !== selected) return@launch
                    selected.ticket = ticket
                    api.put(ticket, selected.bytes, selected.type)
                    currentCoroutineContext().ensureActive()
                    selected.uploaded = true
                }
                if (!current() || selection !== selected) return@launch
                api.complete(owner, checkNotNull(selected.ticket).id, selected.completeKey)
                currentCoroutineContext().ensureActive()
                if (current() && selection === selected) {
                    finishSelection()
                    refresh()
                }
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                if (selection !== selected || !current()) return@launch
                if (e is AuthApiError && e.status == 409 && e.code == "MEDIA_QUOTA_EXCEEDED") {
                    // The visible list cannot tell us how many upload slots remain.
                    finishSelection()
                    mutable.value = mutable.value.copy(quotaReached = true)
                    refresh()
                } else if (e is AuthApiError && e.status in setOf(401, 403, 404)) {
                    finishSelection()
                    refresh()
                } else {
                    if (e is AuthApiError && e.code == "UPLOAD_INCOMPLETE") selected.uploaded = false
                    if (e is AuthApiError && e.code == "UPLOAD_EXPIRED") {
                        // The server definitively rejected the old reservation, including a completion replay.
                        selected.ticket = null
                        selected.uploaded = false
                        selected.reserveKey = newId()
                        selected.completeKey = newId()
                    }
                    mutable.value = mutable.value.copy(upload = UploadStep.Retry, failure = true)
                }
            }
        }
    }

    fun retryAfterQuota() {
        if (!current() || !activeCase || !state.value.quotaReached) return
        mutable.value = mutable.value.copy(quotaReached = false)
    }

    fun discardSelection() {
        uploadJob?.cancel()
        finishSelection()
    }

    private fun finishSelection() {
        generation++
        selection?.bytes?.fill(0)
        selection = null
        mutable.value = mutable.value.copy(upload = UploadStep.Idle, sensitivity = Sensitivity.Unknown)
    }

    fun open(photo: Photo, acknowledged: Boolean) {
        if (!current() || photo !in photos || !photo.ready || (photo.warning && !acknowledged)) return
        close()
        mutable.value = mutable.value.copy(opening = photo.id, failure = false)
        viewJob = scope.launch {
            try {
                val result = api.open(owner, photo, acknowledged)
                try {
                    currentCoroutineContext().ensureActive()
                    val ttl = -result.deadline.elapsedNow()
                    if (!current() || photo !in photos) return@launch
                    require(ttl.inWholeMilliseconds > 0)
                    mutable.value = mutable.value.copy(visible = result)
                    delay(ttl)
                } finally {
                    result.bytes.fill(0)
                    if (state.value.visible === result) mutable.value = mutable.value.copy(visible = null, opening = null)
                }
            } catch (e: CancellationException) {
                throw e
            } catch (_: Exception) {
                currentCoroutineContext().ensureActive()
                if (current()) mutable.value = mutable.value.copy(opening = null, failure = true)
            }
        }
    }

    fun close() {
        viewJob?.cancel()
        state.value.visible?.bytes?.fill(0)
        mutable.value = mutable.value.copy(visible = null, opening = null)
    }

    fun remove(photo: Photo) {
        if (!reporter || !current() || photo !in photos || state.value.removing) return
        close()
        mutable.value = mutable.value.copy(removing = true, failure = false)
        deleteJob = scope.launch {
            try {
                api.remove(owner, photo.id)
                currentCoroutineContext().ensureActive()
                if (current()) {
                    mutable.value = mutable.value.copy(quotaReached = false)
                    refresh()
                }
            } catch (e: CancellationException) {
                throw e
            } catch (_: Exception) {
                currentCoroutineContext().ensureActive()
                if (current()) mutable.value = mutable.value.copy(failure = true)
            } finally {
                mutable.value = mutable.value.copy(removing = false)
            }
        }
    }

    fun background() {
        close()
        // A native library or camera can temporarily take focus before it returns its selection.
        if (state.value.upload != UploadStep.Choosing) discardSelection()
    }

    fun clear() {
        close()
        discardSelection()
        deleteJob?.cancel()
        photos = emptyList()
        activeCase = false
        mutable.value = PhotoUiState()
    }
}
