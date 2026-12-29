package animalsos.media

import animalsos.auth.AuthApiError
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.CoroutineStart
import kotlinx.coroutines.Job
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.delay
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.launch
import kotlinx.coroutines.withTimeoutOrNull
import kotlin.uuid.Uuid

internal enum class UploadStep {
    Idle, Choosing, CheckingAccess, Selected, Sending, Retry;

    val beforeUpload get() = this == Choosing || this == CheckingAccess || this == Selected
}

internal data class PhotoUiState(
    val enabled: Boolean = false,
    val upload: UploadStep = UploadStep.Idle,
    val failure: Boolean = false,
    val pickInterrupted: Boolean = false,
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
    private val verifyAttachment: suspend (String, String) -> Boolean,
) {
    private val mutable = MutableStateFlow(PhotoUiState())
    val state = mutable.asStateFlow()
    private var photos = emptyList<Photo>()
    private var activeCase = false
    private var generation = 0L
    private val projectionReady = MutableStateFlow(false)
    private var checkingPick: Job? = null
    private var unverifiedBytes: ByteArray? = null
    private var selection: Selection? = null
    private var viewJob: Job? = null
    private var uploadJob: Job? = null
    private var deleteJob: Job? = null
    private fun current() = currentOwner() == owner && foreground()

    // The saved marker contains only route identifiers. It never grants access or restores a file.
    fun pickMarker(): List<String>? = if (reporter && (state.value.pickInterrupted || state.value.upload.beforeUpload)) {
        listOf(owner, caseId)
    } else null

    fun belongsTo(owner: String, caseId: String) = this.owner == owner && this.caseId == caseId

    fun interrupted() {
        discardSelection()
        mutable.value = mutable.value.copy(pickInterrupted = true)
    }

    fun projection(items: List<Photo>, canAttach: Boolean, checking: Boolean = false) {
        if (checking || photos != items) close()
        photos = items
        activeCase = reporter && canAttach && items.size < 3 && !checking
        if (!activeCase && !checking && state.value.upload != UploadStep.Idle) {
            if (state.value.upload.beforeUpload) interrupted()
            else discardSelection()
        }
        projectionReady.value = activeCase && current()
    }

    suspend fun loadConfiguration() {
        if (picker == null || !reporter || !current()) return
        mutable.value = mutable.value.copy(enabled = false)
        val enabled = try { api.uploadEnabled() } catch (e: CancellationException) { throw e } catch (_: Exception) { false }
        currentCoroutineContext().ensureActive()
        if (current()) {
            mutable.value = mutable.value.copy(enabled = enabled)
            if (!enabled && state.value.upload.beforeUpload) interrupted()
        }
    }

    fun pick(source: PhotoSource) {
        if (!current() || !activeCase || !state.value.enabled || state.value.quotaReached || state.value.upload != UploadStep.Idle) return
        val nativePicker = picker ?: return
        val expected = ++generation
        mutable.value = mutable.value.copy(upload = UploadStep.Choosing, failure = false, pickInterrupted = false)
        fun pending() = expected == generation && state.value.upload == UploadStep.Choosing
        nativePicker.pick(source, object : PhotoSelectionCallback {
            override fun selected(bytes: ByteArray, contentType: String) {
                if (!pending()) {
                    bytes.fill(0)
                    return
                }
                if (!current() || bytes.size !in 1..MaxPhotoBytes || contentType !in photoTypes) {
                    bytes.fill(0)
                    interrupted()
                    return
                }
                // A native result may beat the returning screen and its authenticated case read.
                // Hold only the normalized bytes and never start an upload here.
                unverifiedBytes = bytes
                mutable.value = mutable.value.copy(upload = UploadStep.CheckingAccess)
                fun checking() = expected == generation && state.value.upload == UploadStep.CheckingAccess
                checkingPick = scope.launch(start = CoroutineStart.UNDISPATCHED) {
                    var accepted = false
                    try {
                        val allowed = withTimeoutOrNull(60_000) {
                            projectionReady.first { it }
                            current() && verifyAttachment(owner, caseId) && api.uploadEnabled()
                        } == true
                        currentCoroutineContext().ensureActive()
                        if (allowed && checking() && current() && projectionReady.value) {
                            selection = Selection(bytes, contentType, newId(), newId())
                            mutable.value = mutable.value.copy(upload = UploadStep.Selected, enabled = true)
                            accepted = true
                        }
                    } catch (e: CancellationException) {
                        throw e
                    } catch (_: Exception) {
                        // Failure to verify access is a failed pick, never permission to upload.
                    } finally {
                        if (unverifiedBytes === bytes) unverifiedBytes = null
                        if (!accepted) {
                            bytes.fill(0)
                            if (checking()) {
                                finishSelection()
                                mutable.value = mutable.value.copy(pickInterrupted = true)
                            }
                        }
                    }
                }
            }

            override fun cancelled() { if (pending()) discardSelection() }
            override fun unavailable() {
                if (pending()) interrupted()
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
        checkingPick?.cancel()
        checkingPick = null
    }

    private fun finishSelection() {
        generation++
        unverifiedBytes?.fill(0)
        unverifiedBytes = null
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
        projectionReady.value = false
        // A native library or camera can temporarily take focus before it returns its selection.
        when (state.value.upload) {
            UploadStep.Choosing -> Unit
            UploadStep.CheckingAccess, UploadStep.Selected -> interrupted()
            else -> discardSelection()
        }
    }

    fun clear() {
        close()
        discardSelection()
        deleteJob?.cancel()
        photos = emptyList()
        activeCase = false
        projectionReady.value = false
        mutable.value = PhotoUiState()
    }
}
