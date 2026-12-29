package animalsos.cases

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.unit.dp
import animalsos.report.ActionButton
import animalsos.report.DraftField
import animalsos.resources.*
import org.jetbrains.compose.resources.stringResource
import kotlin.time.Clock
import kotlin.time.Instant

@Composable
internal fun DuplicateSuggestionPanel(
    controller: CaseFollowUpController,
    query: DuplicateQuery,
    page: CaseBrowserPage<CaseSummary>,
    observedAt: Instant,
) {
    var selectedId by remember(query) { mutableStateOf<String?>(null) }
    Column(
        Modifier.testTag("draft_duplicate_suggestions"),
        verticalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        BrowserTitle(stringResource(Res.string.case_duplicates_title))
        when {
            page.failed -> {
                BrowserText(stringResource(Res.string.case_duplicates_error))
                ActionButton(stringResource(Res.string.case_retry), "draft_duplicates_retry") {
                    controller.loadDuplicates(query, append = page.loaded)
                }
            }
            page.loading || !page.loaded -> BrowserText(stringResource(Res.string.case_duplicates_loading))
            page.items.isEmpty() -> BrowserText(stringResource(Res.string.case_duplicates_empty))
        }
        page.items.forEach { candidate ->
            CaseCard(candidate)
            if (selectedId == candidate.id) {
                BrowserText(stringResource(Res.string.case_duplicate_draft_kept))
                CaseFollowUpActions(controller, query.ownerId, candidate, query, observedAt)
                ActionButton(stringResource(Res.string.case_close_detail), "draft_duplicate_close") {
                    selectedId = null
                }
            } else {
                ActionButton(stringResource(Res.string.case_duplicate_same), "draft_duplicate_${candidate.id}") {
                    selectedId = candidate.id
                }
            }
        }
        if (page.nextCursor != null && !page.loading && !page.failed) {
            ActionButton(stringResource(Res.string.case_load_more), "draft_duplicates_more") {
                controller.loadDuplicates(query, append = true)
            }
        }
    }
}

@Composable
internal fun CaseFollowUpActions(
    controller: CaseFollowUpController,
    ownerId: String?,
    case: CaseSummary,
    query: DuplicateQuery? = null,
    observedAt: Instant? = null,
) {
    val session by controller.session.collectAsState()
    if (ownerId == null || session.ownerId != ownerId) {
        BrowserText(stringResource(Res.string.case_follow_sign_in))
        return
    }
    val state = session.cases[case.id] ?: CaseFollowUp()
    var showNote by remember(session.revision, case.id, query) { mutableStateOf(false) }
    var note by remember(session.revision, case.id, query) { mutableStateOf("") }
    val focus = LocalFocusManager.current
    LaunchedEffect(state.observationReceiptKey) {
        if (state.observationReceiptKey != null) {
            note = ""
            showNote = false
        }
    }

    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
        if (state.observationReceiptKey != null) {
            BrowserText(stringResource(Res.string.case_observation_saved), Modifier.testTag("case_observation_saved"))
        }
        val followStatus = when (state.following) {
            true -> Res.string.case_follow_confirmed
            false -> Res.string.case_unfollow_confirmed
            null -> null
        }
        followStatus?.let { BrowserText(stringResource(it), Modifier.testTag("case_follow_status")) }
        when (state.status) {
            CaseWriteStatus.Idle -> Unit
            CaseWriteStatus.Sending -> BrowserText(stringResource(Res.string.case_change_working))
            CaseWriteStatus.Waiting -> BrowserText(stringResource(Res.string.case_follow_wait))
            CaseWriteStatus.Unconfirmed -> {
                BrowserText(stringResource(Res.string.case_retry_expired))
                ActionButton(stringResource(Res.string.case_acknowledge_unknown), "case_acknowledge_unknown") {
                    controller.acknowledgeUnknownOutcome(ownerId, case.id, query)
                }
                return@Column
            }
            CaseWriteStatus.Retry, CaseWriteStatus.Rejected -> {
                val error = if (state.canRetry) Res.string.case_follow_retry_message else Res.string.case_follow_rejected
                BrowserText(stringResource(error), Modifier.testTag("case_follow_error"))
            }
        }
        if (state.canRetry) {
            ActionButton(stringResource(Res.string.case_retry), "case_follow_retry") {
                controller.retry(ownerId, case.id, query)
            }
        } else if (!state.working) {
            if (state.following != true) {
                ActionButton(stringResource(Res.string.case_follow), "case_follow") {
                    controller.setFollow(ownerId, case.id, following = true, query = query)
                }
            }
            if (state.following != false) {
                ActionButton(stringResource(Res.string.case_unfollow), "case_unfollow") {
                    controller.setFollow(ownerId, case.id, following = false, query = query)
                }
            }
        }

        if (case.status == CaseStatus.Open && showNote && !state.working && !state.canRetry) {
            BrowserText(stringResource(Res.string.case_observation_notice))
            DraftField(
                Res.string.case_observation_note, "case_observation_note", note, minLines = 3,
                onEdit = { if (it.length <= ObservationNoteLimit) note = it },
            )
            ActionButton(stringResource(Res.string.case_observation_send), "case_observation_send", note.isNotBlank()) {
                focus.clearFocus()
                controller.addObservation(ownerId, case.id, note, observedAt ?: Clock.System.now(), query)
            }
        } else if (case.status == CaseStatus.Open && !state.working && !state.canRetry) {
            ActionButton(stringResource(Res.string.case_observation_add), "case_observation_add") {
                showNote = true
            }
        }
    }
}
