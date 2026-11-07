package animalsos.report

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawingPadding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicText
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.verticalScroll
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.window.Dialog
import animalsos.drafts.Draft
import animalsos.map.MapPreviewMode
import animalsos.resources.*
import kotlin.time.Clock
import kotlin.time.Instant
import org.jetbrains.compose.resources.stringResource

private val DraftInk = Color(0xFF1D5D6F)
private val DraftBody = Color(0xFF37474F)

@Composable
fun DraftScreen(
    controller: DraftController,
    mapMode: MapPreviewMode,
    accountAction: (@Composable () -> Unit)? = null,
) {
    val state by controller.state.collectAsState()
    var showDetails by remember { mutableStateOf(false) }
    var pendingDeletionId by remember { mutableStateOf<String?>(null) }
    val focus = LocalFocusManager.current
    val draft = state.draft
    Column(
        Modifier.fillMaxSize().background(Color(0xFFF8F9F3)).safeDrawingPadding(),
    ) {
        val statusText = when (state.saveStatus) {
            DraftSaveStatus.Loading -> Res.string.draft_loading
            DraftSaveStatus.Saving -> Res.string.draft_saving
            DraftSaveStatus.Saved -> Res.string.draft_saved
            DraftSaveStatus.Error -> when (state.errorOperation) {
                DraftErrorOperation.Open -> Res.string.draft_open_error
                DraftErrorOperation.Delete -> Res.string.draft_delete_error
                else -> Res.string.draft_save_error
            }
        }
        Row(
            Modifier.fillMaxWidth().padding(16.dp),
            horizontalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            BasicText(
                stringResource(statusText),
                modifier = Modifier.weight(1f).testTag(
                    if (state.saveStatus == DraftSaveStatus.Saved) "draft_saved" else "draft_save_status",
                ),
                style = TextStyle(color = DraftBody, fontSize = 14.sp),
            )
            if (accountAction != null) {
                Box(Modifier.weight(1f)) { accountAction() }
            }
        }
        if (state.saveStatus == DraftSaveStatus.Error) {
            Box(Modifier.padding(horizontal = 16.dp)) {
                val retryText = if (state.errorOperation == DraftErrorOperation.Delete) {
                    Res.string.draft_retry_delete
                } else {
                    Res.string.draft_retry
                }
                ActionButton(stringResource(retryText), "draft_retry", controller::retry)
            }
        }
        if (draft != null) {
            Row(
                Modifier.padding(horizontal = 16.dp),
                horizontalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                Box(Modifier.weight(1f)) {
                    ActionButton(stringResource(Res.string.draft_location_tab), "draft_location_tab") {
                        focus.clearFocus()
                        showDetails = false
                    }
                }
                Box(Modifier.weight(1f)) {
                    ActionButton(stringResource(Res.string.draft_details_tab), "draft_details_tab") {
                        focus.clearFocus()
                        showDetails = true
                    }
                }
            }
            if (showDetails) {
                DraftDetails(
                    draft = draft,
                    observationInFuture = state.observationInFuture,
                    onDescriptionChanged = controller::editDescription,
                    onObservationChanged = controller::editObservation,
                    onDelete = { focus.clearFocus(); pendingDeletionId = draft.clientRequestId },
                )
            } else {
                LocationPicker(
                    mapMode = mapMode,
                    selection = draft.location,
                    onEditLatitude = controller::editLatitude,
                    onEditLongitude = controller::editLongitude,
                    onSelectPoint = controller::selectPoint,
                    onConfirmPoint = controller::confirmPoint,
                )
            }
        }
    }
    val deletionId = pendingDeletionId?.takeIf { it == draft?.clientRequestId }
    if (deletionId != null) {
        Dialog(onDismissRequest = { pendingDeletionId = null }) {
            Column(
                Modifier.background(Color.White, RoundedCornerShape(16.dp)).padding(20.dp),
                verticalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                BasicText(
                    stringResource(Res.string.draft_delete_confirmation),
                    style = TextStyle(color = DraftBody, fontSize = 18.sp),
                )
                ActionButton(stringResource(Res.string.draft_delete), "draft_delete_confirm") {
                    pendingDeletionId = null
                    controller.deleteDraft(deletionId)
                }
                ActionButton(stringResource(Res.string.draft_cancel), "draft_delete_cancel") {
                    pendingDeletionId = null
                }
            }
        }
    }
}

@Composable
private fun DraftDetails(
    draft: Draft,
    observationInFuture: Boolean,
    onDescriptionChanged: (String) -> Unit,
    onObservationChanged: (Long) -> Unit,
    onDelete: () -> Unit,
) {
    val label = stringResource(Res.string.draft_description)
    Column(
        Modifier.fillMaxSize().imePadding().verticalScroll(rememberScrollState()).padding(20.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        BasicText(label, style = TextStyle(color = DraftInk, fontSize = 18.sp))
        BasicTextField(
            value = draft.description,
            onValueChange = onDescriptionChanged,
            minLines = 3,
            maxLines = 5,
            textStyle = TextStyle(color = DraftBody, fontSize = 18.sp),
            modifier = Modifier.fillMaxWidth()
                .background(Color.White, RoundedCornerShape(10.dp))
                .border(1.dp, DraftInk, RoundedCornerShape(10.dp))
                .padding(14.dp)
                .semantics { contentDescription = label }
                .testTag("draft_description"),
        )
        BasicText(
            stringResource(Res.string.draft_observed_at),
            style = TextStyle(color = DraftBody, fontSize = 16.sp),
        )
        BasicText(
            Instant.fromEpochMilliseconds(draft.observedAtEpochMillis)
                .toString().take(19).replace('T', ' ') + " UTC",
            Modifier.testTag("draft_observed_at"),
            style = TextStyle(color = DraftBody, fontSize = 16.sp),
        )
        ActionButton(stringResource(Res.string.draft_observed_now), "draft_observed_now") {
            onObservationChanged(Clock.System.now().toEpochMilliseconds())
        }
        ActionButton(stringResource(Res.string.draft_observed_hour), "draft_observed_hour") {
            onObservationChanged(Clock.System.now().toEpochMilliseconds() - 60 * 60 * 1000L)
        }
        ActionButton(stringResource(Res.string.draft_observed_day), "draft_observed_day") {
            onObservationChanged(Clock.System.now().toEpochMilliseconds() - 24 * 60 * 60 * 1000L)
        }
        if (observationInFuture) {
            BasicText(
                stringResource(Res.string.draft_observation_future),
                Modifier.testTag("draft_observation_error"),
                style = TextStyle(color = Color(0xFF9E3030), fontSize = 14.sp),
            )
        }
        if (draft.requiresReview) {
            BasicText(
                stringResource(Res.string.draft_review_restored),
                Modifier.testTag("draft_review_required"),
                style = TextStyle(color = DraftBody, fontSize = 14.sp),
            )
        }
        BasicText(
            stringResource(Res.string.draft_retention),
            style = TextStyle(color = DraftBody, fontSize = 14.sp),
        )
        ActionButton(stringResource(Res.string.draft_delete), "draft_delete", onDelete)
    }
}
