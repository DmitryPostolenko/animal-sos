package animalsos.notifications

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.unit.dp
import animalsos.cases.BrowserText
import animalsos.cases.CaseBrowserController
import animalsos.cases.label
import animalsos.cases.OperatorContactAction
import animalsos.moderation.AppealAction
import animalsos.cases.BrowserTitle
import animalsos.push.DevicePushController
import animalsos.push.PushStatus
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import animalsos.report.ActionButton
import animalsos.resources.*
import animalsos.time.localTimestamp
import org.jetbrains.compose.resources.StringResource
import org.jetbrains.compose.resources.stringResource

@Composable
internal fun InboxScreen(
    controller: InboxController,
    ownerId: String,
    state: InboxState,
    devicePush: DevicePushController?,
    cases: CaseBrowserController,
    onBack: () -> Unit,
) {
    val pageIssue = state.issue as? InboxIssue.Page
    val enabled = !state.working && state.ownerId == ownerId
    LazyColumn(
        Modifier.fillMaxSize().testTag("notification_inbox"),
        contentPadding = PaddingValues(16.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        item {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                ActionButton(stringResource(Res.string.case_back), "inbox_back", !state.submitting, onBack)
                BrowserTitle(stringResource(Res.string.inbox_title))
                if (devicePush != null) DevicePushAction(devicePush, ownerId)
                val link = state.issue as? InboxIssue.Link
                if (link != null) {
                    BrowserText(stringResource(if (link.inaccessible) Res.string.inbox_case_inaccessible else Res.string.inbox_load_failed))
                    if (!link.inaccessible) ActionButton(stringResource(Res.string.case_retry), "push_link_retry", enabled) {
                        controller.openNotification(ownerId, link.id)
                    }
                }
                ActionButton(stringResource(Res.string.case_refresh), "inbox_refresh", enabled) { controller.load(ownerId) }
                if (state.working || state.ownerId != ownerId) BrowserText(stringResource(Res.string.case_loading))
                if (state.cached) BrowserText(stringResource(Res.string.case_cached_notice), Modifier.testTag("inbox_cached"))
                state.refreshedAt?.let {
                    BrowserText(stringResource(Res.string.last_refreshed_at, localTimestamp(it)), Modifier.testTag("inbox_refreshed_at"))
                }
                if (state.loaded && state.items.isEmpty() && pageIssue == null) BrowserText(stringResource(Res.string.inbox_empty))
            }
        }
        items(state.items, key = { it.id }) { entry ->
            InboxCard(
                entry, state.issue, enabled, ownerId, cases, cached = state.cached,
                onRead = { controller.markRead(ownerId, entry.id) },
                onOpen = { controller.openCase(ownerId, entry.id) },
                unconfirmedReply = state.unconfirmedReplies[entry.id],
                onReply = { controller.reply(ownerId, entry.id, it) },
            )
        }
        item {
            if (pageIssue != null) {
                val error = when (pageIssue.deniedStatus) {
                    401 -> Res.string.case_sign_in_required
                    403, 404 -> Res.string.lifecycle_access_restricted
                    409 -> Res.string.inbox_outreach_conflict
                    else -> Res.string.inbox_load_failed
                }
                BrowserText(stringResource(error))
                ActionButton(stringResource(Res.string.case_retry), "inbox_retry", enabled) {
                    controller.load(ownerId, append = pageIssue.append)
                }
            } else if (state.nextCursor != null) {
                ActionButton(stringResource(Res.string.case_load_more), "inbox_load_more", enabled) {
                    controller.load(ownerId, append = true)
                }
            }
        }
    }
}

@Composable
private fun DevicePushAction(push: DevicePushController, owner: String) {
    val status by push.status.collectAsState()
    when (status) {
        PushStatus.Unconfigured -> BrowserText(stringResource(Res.string.push_unconfigured))
        PushStatus.Busy -> BrowserText(stringResource(Res.string.push_busy))
        PushStatus.RemovalFailed, PushStatus.On -> {
            if (status == PushStatus.RemovalFailed) BrowserText(stringResource(Res.string.push_remove_failed))
            ActionButton(stringResource(Res.string.push_disable), "push_disable") { push.disable(owner) }
        }
        PushStatus.Off, PushStatus.Denied, PushStatus.Failed -> {
            if (status == PushStatus.Denied) BrowserText(stringResource(Res.string.push_denied))
            if (status == PushStatus.Failed) BrowserText(stringResource(Res.string.push_failed))
            ActionButton(stringResource(Res.string.push_enable), "push_enable") { push.enable(owner) }
            if (status == PushStatus.Failed) {
                ActionButton(stringResource(Res.string.push_disable), "push_disable") { push.disable(owner) }
            }
        }
    }
}

@Composable
private fun InboxCard(
    entry: InboxEntry,
    issue: InboxIssue?,
    enabled: Boolean,
    ownerId: String,
    cases: CaseBrowserController,
    cached: Boolean,
    onRead: () -> Unit,
    onOpen: () -> Unit,
    unconfirmedReply: OutreachReply?,
    onReply: (OutreachReply) -> Unit,
) {
    Column(
        Modifier.fillMaxWidth().background(Color.White, RoundedCornerShape(10.dp)).padding(12.dp)
            .testTag("inbox_entry_${entry.id}"),
        verticalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        BrowserTitle(stringResource(entry.warning?.label ?: entry.reportReply?.label ?: entry.type.label))
        if (entry.warning != null) OperatorContactAction(cases)
        if (entry.reportId != null && entry.reportReply != null && entry.reportReply != ReportReply.Received) {
            AppealAction(ownerId, entry.reportId)
        }
        BrowserText(stringResource(if (entry.isRead) Res.string.inbox_read else Res.string.inbox_unread))
        BrowserText(localTimestamp(entry.createdAt), Modifier.testTag("inbox_created_at"))

        if (cached) return@Column
        when (issue) {
            is InboxIssue.Read -> if (issue.id == entry.id) BrowserText(stringResource(Res.string.inbox_read_failed))
            is InboxIssue.Case -> if (issue.id == entry.id) {
                val message = if (issue.inaccessible) Res.string.inbox_case_inaccessible else Res.string.inbox_case_failed
                BrowserText(stringResource(message))
            }
            else -> Unit
        }
        val status = entry.eligibilityCaseStatus
        if (status != null) {
            BrowserText(stringResource(Res.string.inbox_current_case_status, stringResource(status.label)),
                Modifier.testTag("inbox_current_case_status"))
        } else if (entry.caseId != null) {
            ActionButton(stringResource(Res.string.inbox_open_case), "inbox_open_case_${entry.id}", enabled, onOpen)
        } else if (entry.type.isEligibilityNotice) {
            ActionButton(stringResource(Res.string.inbox_check_case_status), "inbox_check_case_status_${entry.id}", enabled, onOpen)
        }
        if (entry.type.isOutreach && entry.caseId != null) {
            OutreachActions(entry.outreachReply, unconfirmedReply, enabled, onReply)
        }
        if (!entry.isRead) {
            ActionButton(stringResource(Res.string.inbox_mark_read), "inbox_mark_read_${entry.id}", enabled, onRead)
        }
    }
}

@Composable
private fun OutreachActions(
    recorded: OutreachReply?,
    unconfirmed: OutreachReply?,
    enabled: Boolean,
    onReply: (OutreachReply) -> Unit,
) {
    if (recorded != null) {
        BrowserText(stringResource(Res.string.inbox_outreach_recorded, stringResource(recorded.label)))
        return
    }
    BrowserText(stringResource(Res.string.inbox_outreach_privacy))
    if (unconfirmed != null) {
        BrowserText(stringResource(Res.string.inbox_outreach_unconfirmed, stringResource(unconfirmed.label)))
        ActionButton(stringResource(Res.string.case_retry), "inbox_reply_retry", enabled) { onReply(unconfirmed) }
    } else {
        OutreachReply.entries.forEach { reply ->
            ActionButton(stringResource(reply.label), "inbox_reply_${reply.wire}", enabled) { onReply(reply) }
        }
    }
}

private val OutreachReply.label get() = when (this) {
    OutreachReply.StillActive -> Res.string.inbox_outreach_active
    OutreachReply.NeedHelp -> Res.string.inbox_outreach_help
}

private val NotificationType.label: StringResource
    get() = when (this) {
        NotificationType.EligibleCaseOpened -> Res.string.inbox_eligible_opened
        NotificationType.EligibleCaseReopened -> Res.string.inbox_eligible_reopened
        NotificationType.ResponderAssigned -> Res.string.inbox_responder_assigned
        NotificationType.CaseMessageReceived -> Res.string.inbox_message_received
        NotificationType.CaseLocationChanged -> Res.string.inbox_location_changed
        NotificationType.CaseStatusChanged -> Res.string.inbox_status_changed
        NotificationType.ResponderReleased -> Res.string.inbox_responder_released
        NotificationType.NoCandidates -> Res.string.inbox_no_candidates
        NotificationType.NoResponse -> Res.string.inbox_no_response
        NotificationType.OperatorReminder -> Res.string.inbox_operator_reminder
        NotificationType.OperatorContact -> Res.string.inbox_operator_contact
        NotificationType.ResponderVerificationDecided -> Res.string.inbox_verification_decided
        NotificationType.AccountWarning -> Res.string.complaint_warn
        NotificationType.ReportReply -> Res.string.inbox_report_reply
    }

private val AccountWarning.label get() = when (this) {
    AccountWarning.Safety -> Res.string.complaint_warn_safety
    AccountWarning.Privacy -> Res.string.complaint_warn_privacy
    AccountWarning.Conduct -> Res.string.complaint_warn_conduct
}

private val ReportReply.label: StringResource
    get() = when (this) {
        ReportReply.Received -> Res.string.inbox_report_received
        ReportReply.ReviewComplete -> Res.string.inbox_report_review_complete
        ReportReply.ActionTaken -> Res.string.inbox_report_action_taken
        ReportReply.Dismissed -> Res.string.inbox_report_dismissed
    }
