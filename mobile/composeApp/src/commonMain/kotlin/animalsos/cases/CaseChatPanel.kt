package animalsos.cases

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.unit.dp
import animalsos.moderation.ComplaintAction
import animalsos.moderation.ComplaintTarget
import animalsos.report.ActionButton
import animalsos.report.DraftField
import animalsos.resources.*
import animalsos.time.localTimestamp
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import org.jetbrains.compose.resources.stringResource

internal class CaseChatSupport(
    val api: CaseChatApi,
    val foreground: StateFlow<Boolean>,
    val drafts: MessageDraftStore? = null,
    val currentOwner: () -> String?,
) {
    private val mounted = mutableSetOf<CaseChatController>()
    private val accessRevision = MutableStateFlow(0L)
    val revision: StateFlow<Long> = accessRevision

    fun attach(chat: CaseChatController) { mounted.add(chat) }

    fun detach(chat: CaseChatController) {
        mounted.remove(chat)
        chat.clear()
    }

    fun changeDraftOwner(ownerId: String?) { drafts?.retainOwner(ownerId) }

    fun invalidate(clearDraft: Boolean = true) {
        if (clearDraft) drafts?.discardAll()
        accessRevision.value++
        mounted.forEach(CaseChatController::clear)
    }
}

@Composable
internal fun CaseChatPanel(
    support: CaseChatSupport?,
    target: CaseChatTarget,
    projection: CaseChatAccess?,
    checking: Boolean,
) {
    if (support == null) return
    val scope = rememberCoroutineScope()
    val revision by support.revision.collectAsState()
    val grantRevision = revision
    val chat = remember(support, target, grantRevision) {
        CaseChatController(support.api, target, scope, isCurrent = {
            support.foreground.value && support.currentOwner() == target.ownerId &&
                support.revision.value == grantRevision
        }, drafts = support.drafts)
    }
    val foreground by support.foreground.collectAsState()
    DisposableEffect(chat) {
        support.attach(chat)
        onDispose { support.detach(chat) }
    }
    LaunchedEffect(chat, projection, checking) {
        support.foreground.collect { active -> chat.updateAvailability(active, checking, projection) }
    }
    if (projection == null || checking || !foreground || support.currentOwner() != target.ownerId) return
    key(chat) { CaseChatContent(chat, target.ownerId, projection.assignmentOnHold) }
}

@Composable
private fun CaseChatContent(chat: CaseChatController, ownerId: String, assignmentOnHold: Boolean) {
    val state by chat.state.collectAsState()
    Column(Modifier.testTag("case_chat"), verticalArrangement = Arrangement.spacedBy(8.dp)) {
        BrowserTitle(stringResource(Res.string.chat_title))
        when {
            state.denied -> BrowserText(stringResource(Res.string.chat_unavailable))
            state.loadFailed -> BrowserText(stringResource(Res.string.chat_load_failed))
            !state.loaded -> BrowserText(stringResource(Res.string.case_loading))
            state.messages.isEmpty() -> BrowserText(stringResource(Res.string.chat_empty))
        }
        if (state.loaded) {
            if (state.historyFailed) BrowserText(stringResource(Res.string.chat_history_failed))
            if (state.hasOlder) {
                ActionButton(
                    stringResource(if (state.historyFailed) Res.string.case_retry else Res.string.chat_older),
                    "case_chat_older", !state.loadingOlder,
                    chat::loadOlder,
                )
            }
            state.messages.forEach { message ->
                val sender = if (message.senderId == ownerId) Res.string.chat_you else Res.string.chat_participant
                BrowserText(stringResource(sender, message.text), Modifier.testTag("case_chat_message"))
                BrowserText(localTimestamp(message.sentAt), Modifier.testTag("case_chat_sent_at"))
                ComplaintAction(ownerId, ComplaintTarget.Message, message.id)
            }
        }
        if (assignmentOnHold || state.access?.assignmentOnHold == true) {
            BrowserText(stringResource(Res.string.case_chat_hold))
            return@Column
        }
        if (state.canWrite) {
            DraftField(
                Res.string.chat_input, "case_chat_input", state.draft,
                readOnly = state.sending || state.sendIssue == ChatSendIssue.Retry,
                onEdit = chat::edit,
            )
            if (state.sendIssue == ChatSendIssue.Retry) {
                ActionButton(stringResource(Res.string.chat_retry_send), "case_chat_retry_send", onClick = chat::retry)
            } else {
                ActionButton(
                    stringResource(if (state.sending) Res.string.chat_sending else Res.string.chat_send),
                    "case_chat_send",
                    !state.sending && messageText(state.draft) != null,
                    chat::send,
                )
            }
        } else if (state.loaded && !state.loadFailed && state.access?.assignmentId == null) {
            BrowserText(stringResource(Res.string.chat_read_only))
        }
        state.sendIssue?.let { issue ->
            BrowserText(stringResource(when (issue) {
                ChatSendIssue.Retry -> Res.string.chat_retry_notice
                ChatSendIssue.Changed -> Res.string.chat_assignment_changed
                ChatSendIssue.Rejected -> Res.string.chat_send_failed
            }))
        }
    }
}
