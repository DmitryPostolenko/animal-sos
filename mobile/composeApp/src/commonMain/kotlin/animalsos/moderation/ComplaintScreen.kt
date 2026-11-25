package animalsos.moderation

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.unit.dp
import androidx.compose.ui.window.Dialog
import animalsos.cases.BrowserText
import animalsos.cases.BrowserTitle
import animalsos.report.ActionButton
import animalsos.report.DraftField
import animalsos.resources.*
import org.jetbrains.compose.resources.stringResource

internal val LocalComplaints = staticCompositionLocalOf<ComplaintController?> { null }

@Composable
internal fun ComplaintAction(owner: String, type: ComplaintTarget, id: String) {
    val controller = LocalComplaints.current ?: return
    ActionButton(stringResource(type.label), "complaint_${type.wire}_$id") {
        controller.open(owner, ComplaintSubject.Target(type, id))
    }
}

@Composable
internal fun AppealAction(owner: String, reportId: String) {
    val controller = LocalComplaints.current ?: return
    ActionButton(stringResource(Res.string.complaint_appeal), "complaint_appeal_$reportId") {
        controller.open(owner, ComplaintSubject.Appeal(reportId))
    }
}

@Composable
internal fun ComplaintDialog(controller: ComplaintController, owner: String) {
    val state by controller.state.collectAsState()
    val form = state?.takeIf { it.owner == owner } ?: return
    val subject = form.subject
    Dialog(onDismissRequest = controller::dismiss) {
        Column(
            Modifier.background(Color.White, RoundedCornerShape(16.dp)).imePadding()
                .verticalScroll(rememberScrollState()).padding(20.dp),
            verticalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            BrowserTitle(stringResource(if (subject is ComplaintSubject.Target) subject.type.label else Res.string.complaint_appeal))
            when (form.stage) {
                ComplaintStage.Editing -> {
                    if (subject is ComplaintSubject.Target) {
                        BrowserText(stringResource(Res.string.complaint_choose_reason))
                        ComplaintReason.entries.forEach { reason ->
                            ActionButton(stringResource(reason.label), "complaint_reason_${reason.wire}", form.reason != reason) {
                                controller.editReason(reason)
                            }
                        }
                    }
                    DraftField(
                        if (subject is ComplaintSubject.Target) Res.string.complaint_optional_text else Res.string.complaint_appeal_text,
                        "complaint_text", form.explanation, minLines = 2, onEdit = controller::editText,
                    )
                    ActionButton(stringResource(Res.string.complaint_submit), "complaint_submit", form.valid, controller::submit)
                }
                ComplaintStage.Sending -> BrowserText(stringResource(Res.string.complaint_sending))
                ComplaintStage.Retry -> {
                    BrowserText(stringResource(Res.string.complaint_retry_notice))
                    ActionButton(stringResource(Res.string.case_retry), "complaint_retry", onClick = controller::submit)
                }
                ComplaintStage.Accepted -> BrowserText(stringResource(
                    if (subject is ComplaintSubject.Appeal) Res.string.complaint_appeal_received else Res.string.complaint_received,
                ))
                ComplaintStage.Unavailable -> BrowserText(stringResource(Res.string.complaint_unavailable))
                ComplaintStage.AppealUnavailable -> BrowserText(stringResource(Res.string.complaint_appeal_unavailable))
                ComplaintStage.Rejected -> BrowserText(stringResource(Res.string.complaint_rejected))
            }
            if (form.stage != ComplaintStage.Sending) {
                ActionButton(stringResource(Res.string.complaint_close), "complaint_close", onClick = controller::dismiss)
            }
        }
    }
}

private val ComplaintTarget.label get() = when (this) {
    ComplaintTarget.Case -> Res.string.complaint_case
    ComplaintTarget.Photo -> Res.string.complaint_photo
    ComplaintTarget.Message -> Res.string.complaint_message
    ComplaintTarget.User -> Res.string.complaint_user
}

private val ComplaintReason.label get() = when (this) {
    ComplaintReason.Shock -> Res.string.complaint_shock
    ComplaintReason.Unrelated -> Res.string.complaint_unrelated
    ComplaintReason.Violence -> Res.string.complaint_violence
    ComplaintReason.PersonalData -> Res.string.complaint_personal_data
    ComplaintReason.Spam -> Res.string.complaint_spam
    ComplaintReason.Incorrect -> Res.string.complaint_incorrect
    ComplaintReason.Other -> Res.string.complaint_other
}
