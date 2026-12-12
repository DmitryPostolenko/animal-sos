package animalsos.cases

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.unit.dp
import animalsos.report.ActionButton
import animalsos.report.DraftChoice
import animalsos.report.DraftField
import animalsos.report.label as observationLabel
import animalsos.resources.*
import animalsos.time.localTimestamp
import animalsos.responder.ResponderIssue
import org.jetbrains.compose.resources.StringResource
import org.jetbrains.compose.resources.stringResource

@Composable
internal fun CaseTimelinePanel(page: CaseBrowserPage<CaseTimelineEvent>, load: (Boolean) -> Unit) {
    Column(Modifier.testTag("case_timeline"), verticalArrangement = Arrangement.spacedBy(8.dp)) {
        BrowserTitle(stringResource(Res.string.lifecycle_timeline))
        page.items.forEach { event ->
            Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
                BrowserText(stringResource(event.type.label))
                BrowserText(localTimestamp(event.at))
                event.actorLabel?.let { BrowserText(it) }
                event.outcome?.let { BrowserText(stringResource(Res.string.lifecycle_outcome_value, stringResource(it.label))) }
                event.observation?.let { observation ->
                    BrowserText(stringResource(Res.string.lifecycle_observed_at, localTimestamp(observation.observedAt)))
                    observation.observations.forEach { BrowserText(stringResource(it.observationLabel)) }
                    if (observation.privateNote.isNotEmpty()) BrowserText(observation.privateNote)
                }
            }
        }
        when {
            page.loading -> BrowserText(stringResource(Res.string.case_loading))
            page.failed -> {
                BrowserText(stringResource(Res.string.lifecycle_timeline_error))
                ActionButton(stringResource(Res.string.case_retry), "case_timeline_retry") { load(page.loaded) }
            }
            page.loaded -> {
                if (page.items.isEmpty()) BrowserText(stringResource(Res.string.lifecycle_timeline_empty))
                if (page.nextCursor != null) {
                    ActionButton(stringResource(Res.string.case_load_more), "case_timeline_more") { load(true) }
                }
            }
        }
    }
}

@Composable
internal fun CaseClosure(summary: ClosedCaseSummary) {
    Column(Modifier.testTag("case_closure"), verticalArrangement = Arrangement.spacedBy(4.dp)) {
        BrowserText(stringResource(Res.string.lifecycle_closed_at, localTimestamp(summary.closedAt)))
        summary.outcome?.let { BrowserText(stringResource(Res.string.lifecycle_outcome_value, stringResource(it.label))) }
        if (summary.outcome == CaseOutcome.HandedOver) BrowserText(stringResource(Res.string.lifecycle_handover_help))
        summary.cancelReason?.let {
            BrowserText(stringResource(Res.string.lifecycle_cancellation_value, stringResource(it.label)))
        }
    }
}

@Composable
internal fun CaseLifecycleActions(
    status: CaseStatus,
    reporter: Boolean,
    receipt: CaseReviewReceipt? = null,
    onAction: (CaseAction) -> Unit,
) {
    var form by remember(status, reporter) { mutableStateOf<LifecycleForm?>(null) }
    val activeForm = form
    if (activeForm != null) {
        when (activeForm) {
            LifecycleForm.Progress -> ProgressForm(onAction)
            LifecycleForm.Complete -> CompleteForm(reporter, onAction)
            LifecycleForm.Cancel -> CancellationForm(status.assigned, onAction)
            LifecycleForm.Reopen -> ReopenForm(onAction)
        }
        ActionButton(stringResource(Res.string.draft_cancel), "case_lifecycle_close_form") { form = null }
        return
    }
    if (!reporter && status.assigned) {
        ActionButton(stringResource(Res.string.lifecycle_progress), "case_progress_form") { form = LifecycleForm.Progress }
    }
    if ((reporter && status == CaseStatus.Open) || (!reporter && status.assigned)) {
        ActionButton(stringResource(Res.string.lifecycle_complete), "case_complete_form") { form = LifecycleForm.Complete }
    }
    if (reporter && (status == CaseStatus.Open || status.assigned) && receipt?.type != CaseReviewType.Cancellation) {
        val title = if (status.assigned) Res.string.lifecycle_request_cancellation else Res.string.lifecycle_cancel
        ActionButton(stringResource(title), "case_cancel_form") { form = LifecycleForm.Cancel }
    }
    if (reporter && status.terminal && receipt?.type != CaseReviewType.Reopening) {
        ActionButton(stringResource(Res.string.lifecycle_request_reopening), "case_reopen_form") { form = LifecycleForm.Reopen }
    }
}

private enum class LifecycleForm { Progress, Complete, Cancel, Reopen }

@Composable
private fun ProgressForm(onAction: (CaseAction) -> Unit) {
    var selected by remember { mutableStateOf<CaseEventType?>(null) }
    DraftChoice(
        Res.string.lifecycle_progress_type, "case_milestone", selected,
        CaseEventType.entries.filter { it.assigneeMilestone }, CaseEventType::label, CaseEventType::wire,
        onChange = { selected = it }, emptyLabel = Res.string.lifecycle_choose_option,
    )
    if (selected == CaseEventType.HandoverRecorded) BrowserText(stringResource(Res.string.lifecycle_handover_help))
    ActionButton(stringResource(Res.string.lifecycle_save_progress), "case_progress_submit", selected != null) {
        selected?.let { onAction(CaseAction.Progress(it)) }
    }
}

@Composable
private fun CompleteForm(reporter: Boolean, onAction: (CaseAction) -> Unit) {
    var selected by remember { mutableStateOf<CaseOutcome?>(null) }
    var note by remember { mutableStateOf("") }
    if (reporter) BrowserText(stringResource(Res.string.lifecycle_reporter_completion_help))
    DraftChoice(
        Res.string.lifecycle_outcome, "case_outcome", selected,
        CaseOutcome.entries.filter { it != CaseOutcome.Unknown }, CaseOutcome::label, CaseOutcome::wire,
        onChange = { selected = it }, emptyLabel = Res.string.lifecycle_choose_option,
    )
    if (selected == CaseOutcome.HandedOver) BrowserText(stringResource(Res.string.lifecycle_handover_help))
    CaseNoteField(Res.string.lifecycle_required_note, note) { note = it }
    val outcome = selected
    val normalized = CaseActionNote.create(note)
    ActionButton(
        stringResource(Res.string.lifecycle_complete), "case_complete_submit", outcome != null && normalized != null,
    ) {
        if (outcome != null && normalized != null) onAction(CaseAction.Complete(outcome, normalized))
    }
}

@Composable
private fun CancellationForm(assigned: Boolean, onAction: (CaseAction) -> Unit) {
    var selected by remember { mutableStateOf<CaseCancelReason?>(null) }
    var note by remember { mutableStateOf("") }
    if (assigned) BrowserText(stringResource(Res.string.lifecycle_request_cancellation_help))
    DraftChoice(
        Res.string.lifecycle_cancel_reason, "case_cancel_reason", selected,
        CaseCancelReason.entries.filter { it.reporterMaySelect }, CaseCancelReason::label, CaseCancelReason::wire,
        onChange = { selected = it }, emptyLabel = Res.string.lifecycle_choose_option,
    )
    val reason = selected
    val required = reason == CaseCancelReason.Other
    CaseNoteField(if (required) Res.string.lifecycle_required_note else Res.string.lifecycle_optional_note, note) { note = it }
    val normalized = CaseActionNote.create(note)
    val valid = reason != null && (normalized != null || (!required && note.isBlank()))
    val title = if (assigned) Res.string.lifecycle_request_cancellation else Res.string.lifecycle_cancel
    ActionButton(stringResource(title), "case_cancel_submit", valid) {
        if (reason != null && valid) onAction(CaseAction.Cancel(reason, normalized))
    }
}

@Composable
private fun ReopenForm(onAction: (CaseAction) -> Unit) {
    var selected by remember { mutableStateOf<CaseReopenReason?>(null) }
    var note by remember { mutableStateOf("") }
    BrowserText(stringResource(Res.string.lifecycle_request_reopening_help))
    DraftChoice(
        Res.string.lifecycle_reopen_reason, "case_reopen_reason", selected,
        CaseReopenReason.entries, CaseReopenReason::label, CaseReopenReason::wire,
        onChange = { selected = it }, emptyLabel = Res.string.lifecycle_choose_option,
    )
    CaseNoteField(Res.string.lifecycle_required_note, note) { note = it }
    val reason = selected
    val normalized = CaseActionNote.create(note)
    ActionButton(
        stringResource(Res.string.lifecycle_request_reopening), "case_reopen_submit", reason != null && normalized != null,
    ) {
        if (reason != null && normalized != null) onAction(CaseAction.RequestReopening(reason, normalized))
    }
}

@Composable
private fun CaseNoteField(title: StringResource, note: String, edit: (String) -> Unit) {
    DraftField(title, "case_lifecycle_note", note, minLines = 2) {
        if (CaseActionNote.length(it) <= CaseActionNote.Limit) edit(it)
    }
}

internal val CaseReviewType.label: StringResource
    get() = when (this) {
        CaseReviewType.Cancellation -> Res.string.lifecycle_cancellation_queued
        CaseReviewType.Reopening -> Res.string.lifecycle_reopening_queued
    }

internal val ResponderIssue.caseActionLabel: StringResource
    get() = when (this) {
        ResponderIssue.Unauthorized -> Res.string.case_sign_in_required
        ResponderIssue.Forbidden -> Res.string.lifecycle_access_restricted
        ResponderIssue.Invalid -> Res.string.lifecycle_action_invalid
        ResponderIssue.Conflict -> Res.string.lifecycle_action_conflict
        ResponderIssue.Unavailable -> Res.string.responder_unavailable
    }

private val CaseEventType.label: StringResource
    get() = when (this) {
        CaseEventType.Created -> Res.string.lifecycle_created
        CaseEventType.Assigned -> Res.string.lifecycle_assigned
        CaseEventType.Departed -> Res.string.lifecycle_departed
        CaseEventType.Arrived -> Res.string.lifecycle_arrived
        CaseEventType.AnimalLocated -> Res.string.lifecycle_animal_located
        CaseEventType.AnimalSecured -> Res.string.lifecycle_animal_secured
        CaseEventType.LocationUpdated -> Res.string.lifecycle_location_updated
        CaseEventType.CaseUpdated -> Res.string.lifecycle_case_updated
        CaseEventType.ObservationsAdded -> Res.string.lifecycle_observations_added
        CaseEventType.SpecialistRequested -> Res.string.lifecycle_specialist_requested
        CaseEventType.HandoverRecorded -> Res.string.lifecycle_handover_recorded
        CaseEventType.AssignmentReleased -> Res.string.assignment_released
        CaseEventType.Completed -> Res.string.case_status_completed
        CaseEventType.Cancelled -> Res.string.case_status_cancelled
        CaseEventType.Reopened -> Res.string.lifecycle_reopened
        CaseEventType.ModerationChanged -> Res.string.lifecycle_moderation_changed
        CaseEventType.Unknown -> Res.string.lifecycle_unknown_event
    }

private val CaseOutcome.label: StringResource
    get() = when (this) {
        CaseOutcome.AssistanceProvided -> Res.string.lifecycle_assistance_provided
        CaseOutcome.HandedOver -> Res.string.lifecycle_handed_over
        CaseOutcome.NotFound -> Res.string.lifecycle_not_found
        CaseOutcome.ResolvedWithoutIntervention -> Res.string.lifecycle_resolved_without_intervention
        CaseOutcome.Deceased -> Res.string.case_situation_deceased
        CaseOutcome.Other -> Res.string.case_option_other
        CaseOutcome.Unknown -> Res.string.case_option_unknown
    }

private val CaseCancelReason.label: StringResource
    get() = when (this) {
        CaseCancelReason.Duplicate -> Res.string.lifecycle_duplicate
        CaseCancelReason.Mistake -> Res.string.lifecycle_mistake
        CaseCancelReason.Withdrawn -> Res.string.lifecycle_withdrawn
        CaseCancelReason.PolicyViolation -> Res.string.lifecycle_policy_violation
        CaseCancelReason.Other -> Res.string.case_option_other
        CaseCancelReason.Unknown -> Res.string.case_option_unknown
    }

private val CaseReopenReason.label: StringResource
    get() = when (this) {
        CaseReopenReason.HelpStillNeeded -> Res.string.lifecycle_help_still_needed
        CaseReopenReason.OutcomeIncorrect -> Res.string.lifecycle_outcome_incorrect
    }
