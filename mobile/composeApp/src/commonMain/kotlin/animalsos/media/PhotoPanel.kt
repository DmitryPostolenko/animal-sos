package animalsos.media

import androidx.compose.foundation.Image
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.SideEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.unit.dp
import animalsos.cases.BrowserText
import animalsos.moderation.ComplaintAction
import animalsos.moderation.ComplaintTarget
import animalsos.report.ActionButton
import animalsos.resources.*
import kotlinx.coroutines.flow.StateFlow
import org.jetbrains.compose.resources.decodeToImageBitmap
import org.jetbrains.compose.resources.stringResource

internal class PhotoSupport(
    val api: PhotoApi,
    val picker: PhotoPicker?,
    val currentOwner: () -> String?,
    val foreground: StateFlow<Boolean>,
) {
    val mounted = mutableSetOf<PhotoController>()
    fun invalidate() = mounted.forEach(PhotoController::clear)
    fun background() = mounted.forEach(PhotoController::background)
    fun closeViewers() = mounted.forEach(PhotoController::close)
}

internal val LocalPhotoSupport = staticCompositionLocalOf<PhotoSupport?> { null }

@Composable
internal fun PhotoPanel(
    owner: String,
    caseId: String,
    photos: List<Photo>,
    grant: String,
    reporter: Boolean = false,
    activeCase: Boolean = false,
    checking: Boolean = false,
    refresh: () -> Unit = {},
) {
    val support = LocalPhotoSupport.current ?: return
    val scope = rememberCoroutineScope()
    val onRefresh by rememberUpdatedState(refresh)
    val controller = remember(support, owner, caseId, grant) {
        PhotoController(support.api, support.picker, owner, caseId, reporter, scope, support.currentOwner,
            { support.foreground.value }, { onRefresh() })
    }
    DisposableEffect(controller) {
        support.mounted.add(controller)
        onDispose {
            support.mounted.remove(controller)
            controller.clear()
        }
    }
    SideEffect { controller.projection(photos, activeCase, checking) }
    val foreground by support.foreground.collectAsState()
    LaunchedEffect(controller, foreground, activeCase) {
        if (foreground && activeCase) controller.loadConfiguration()
    }
    if (!foreground || support.currentOwner() != owner || checking) return
    val state by controller.state.collectAsState()
    var confirmingRemove by remember(controller, photos) { mutableStateOf<String?>(null) }
    photos.forEach { photo ->
        val label = when (photo.state) {
            PhotoState.Pending -> Res.string.photo_processing
            PhotoState.Failed -> if (reporter && activeCase && state.enabled) Res.string.photo_replace_failed
                else Res.string.photo_processing_failed
            PhotoState.Ready -> if (photo.warning) Res.string.photo_warning else Res.string.photo_hidden
        }
        BrowserText(stringResource(label), Modifier.testTag("photo_status_${photo.id}"))
        if (state.opening == photo.id) {
            val revealed = state.visible
            if (revealed != null) {
                val bitmap = remember(revealed) { runCatching { revealed.bytes.decodeToImageBitmap() }.getOrNull() }
                if (bitmap == null) BrowserText(stringResource(Res.string.photo_failed))
                else Image(bitmap, stringResource(Res.string.photo_image), Modifier.fillMaxWidth().heightIn(max = 360.dp))
            }
            ActionButton(stringResource(Res.string.photo_close), "photo_close") { controller.close() }
        } else if (photo.ready) {
            ActionButton(stringResource(if (photo.warning) Res.string.photo_ack_open else Res.string.photo_open), "photo_open_${photo.id}") {
                support.closeViewers()
                controller.open(photo, acknowledged = photo.warning)
            }
        }
        ComplaintAction(owner, ComplaintTarget.Photo, photo.id)
        if (reporter) {
            if (confirmingRemove == photo.id) {
                ActionButton(stringResource(Res.string.photo_confirm_remove), "photo_confirm_remove", !state.removing) {
                    confirmingRemove = null
                    controller.remove(photo)
                }
                ActionButton(stringResource(Res.string.photo_cancel), "photo_keep") { confirmingRemove = null }
            } else ActionButton(stringResource(Res.string.photo_remove), "photo_remove_${photo.id}", !state.removing) {
                confirmingRemove = photo.id
            }
        }
    }
    if (reporter && activeCase && state.quotaReached) {
        BrowserText(stringResource(Res.string.photo_limit_reached), Modifier.testTag("photo_limit_reached"))
        if (photos.size < 3 && state.enabled) {
            ActionButton(stringResource(Res.string.photo_try_again), "photo_try_again", !state.removing) {
                controller.retryAfterQuota()
            }
        }
    } else if (reporter && activeCase && photos.size < 3 && state.enabled) {
        when (state.upload) {
            UploadStep.Idle -> {
                BrowserText(stringResource(Res.string.photo_guidance))
                ActionButton(stringResource(Res.string.photo_library), "photo_library") { controller.pick(PhotoSource.Library) }
                ActionButton(stringResource(Res.string.photo_camera), "photo_camera") { controller.pick(PhotoSource.Camera) }
            }
            UploadStep.Choosing -> Unit
            UploadStep.Selected, UploadStep.Retry -> {
                if (state.upload == UploadStep.Selected) {
                    BrowserText(stringResource(Res.string.photo_assessment, stringResource(state.sensitivity.label())))
                    Sensitivity.entries.filter { it != Sensitivity.Prohibited && it != state.sensitivity }.forEach { level ->
                        ActionButton(stringResource(level.label()), "photo_sensitivity_${level.wire}") { controller.assess(level) }
                    }
                }
                ActionButton(stringResource(if (state.upload == UploadStep.Retry) Res.string.case_retry else Res.string.photo_upload),
                    "photo_upload") { controller.upload() }
                ActionButton(stringResource(Res.string.photo_cancel), "photo_discard") { controller.discardSelection() }
            }
            UploadStep.Sending -> BrowserText(stringResource(Res.string.photo_uploading))
        }
    }
    if (state.failure) BrowserText(stringResource(Res.string.photo_failed))
}

private fun Sensitivity.label() = when (this) {
    Sensitivity.Unknown -> Res.string.photo_unknown
    Sensitivity.Ordinary -> Res.string.photo_ordinary
    Sensitivity.Sensitive -> Res.string.photo_sensitive
    Sensitivity.Extreme, Sensitivity.Prohibited -> Res.string.photo_extreme
}
