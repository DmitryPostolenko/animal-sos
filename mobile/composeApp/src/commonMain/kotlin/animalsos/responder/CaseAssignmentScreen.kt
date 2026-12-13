package animalsos.responder

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.Saver
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.unit.dp
import animalsos.LocalAppForeground
import animalsos.cases.BrowserText
import animalsos.cases.BrowserTitle
import animalsos.cases.BlockParticipantAction
import animalsos.cases.CaseBlockController
import animalsos.cases.CaseBlockSource
import animalsos.cases.CaseCard
import animalsos.cases.CaseChatAccess
import animalsos.cases.CaseChatPanel
import animalsos.cases.CaseChatSupport
import animalsos.cases.CaseChatTarget
import animalsos.cases.CaseClosure
import animalsos.cases.CaseLifecycleActions
import animalsos.cases.CaseTimelinePanel
import animalsos.cases.caseActionLabel
import animalsos.cases.label as caseLabel
import animalsos.moderation.ComplaintAction
import animalsos.moderation.ComplaintTarget
import animalsos.navigation.LocalExternalNavigation
import animalsos.navigation.RouteBackHandler
import animalsos.report.ActionButton
import animalsos.report.DraftField
import animalsos.resources.*
import kotlinx.coroutines.launch
import org.jetbrains.compose.resources.stringResource

private class AssignmentSelection(val route: AssignmentRoute = AssignmentRoute()) {
    var detached: List<String>? = null
}

@Composable
internal fun AssignmentListEffect(
    controller: CaseAssignmentController,
    ownerId: String,
    list: AssignmentList,
) {
    // Read the live selection when Android saves the Activity, even during a grant check.
    val selection = rememberSaveable(
        ownerId, list,
        saver = Saver<AssignmentSelection, List<String>>(
            save = { it.detached ?: AssignmentRoute.save(controller.state.value) },
            restore = { AssignmentSelection(AssignmentRoute(it)) },
        ),
    ) { AssignmentSelection() }
    DisposableEffect(controller, ownerId, list) {
        controller.show(ownerId, list, selection.route)
        onDispose {
            // A covering tab may save this state after hide clears the detail.
            selection.detached = AssignmentRoute.save(controller.state.value)
            controller.hide(ownerId, list)
        }
    }
}

@Composable
internal fun AcceptedCasesScreen(
    controller: CaseAssignmentController,
    ownerId: String,
    chat: CaseChatSupport?,
    blocks: CaseBlockController?,
    onBack: () -> Unit,
) {
    val state by controller.state.collectAsState()
    val list = AssignmentList.Accepted
    AssignmentListEffect(controller, ownerId, list)
    val accepted = state.takeIf { it.ownerId == ownerId && it.list == list }
    RouteBackHandler(onBack = onBack)
    Column(
        Modifier.fillMaxSize().imePadding().verticalScroll(rememberScrollState()).padding(16.dp)
            .testTag("accepted_case_list"),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        ActionButton(
            stringResource(Res.string.assignment_reported_cases), "case_mine_reported",
            accepted?.detail?.canClose != false, onBack,
        )
        if (accepted != null) AssignmentPanel(controller, ownerId, list, accepted, chat, blocks)
    }
}

@Composable
internal fun InboxAssignmentCaseScreen(
    controller: CaseAssignmentController,
    ownerId: String,
    caseId: String,
    allowEligible: Boolean,
    chat: CaseChatSupport?,
    blocks: CaseBlockController?,
    onBack: () -> Unit,
) {
    val state by controller.state.collectAsState()
    val list = AssignmentList.Accepted
    DisposableEffect(controller, ownerId, caseId, allowEligible) {
        controller.openFromInbox(ownerId, caseId, allowEligible)
        onDispose { controller.hide(ownerId, list) }
    }
    Column(
        Modifier.fillMaxSize().imePadding().verticalScroll(rememberScrollState()).padding(16.dp)
            .testTag("inbox_assignment_case"),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        val detail = state.detail?.takeIf {
            state.ownerId == ownerId && state.list == list && it.caseId == caseId
        }
        if (detail != null) {
            AssignmentDetail(
                controller, ownerId, list, detail, chat, blocks, onClose = onBack,
                onClaimEligible = { case -> controller.claimFromInbox(ownerId, case) },
            )
        } else {
            ActionButton(stringResource(Res.string.case_back), "assignment_detail_back", onBack)
            if (state.ownerId != ownerId || state.list != list) {
                BrowserText(stringResource(Res.string.case_loading))
            } else {
                BrowserText(stringResource(Res.string.inbox_case_failed))
                ActionButton(stringResource(Res.string.case_retry), "inbox_assignment_retry") {
                    controller.openFromInbox(ownerId, caseId, allowEligible)
                }
            }
        }
    }
}

@Composable
internal fun AssignmentPanel(
    controller: CaseAssignmentController,
    ownerId: String,
    list: AssignmentList,
    state: AssignmentUiState,
    chat: CaseChatSupport?,
    blocks: CaseBlockController?,
    onClose: () -> Unit = { controller.close(ownerId, list) },
) {
    val detail = state.detail
    RouteBackHandler(detail != null) { if (detail?.canClose == true) onClose() }
    if (detail != null) {
        AssignmentDetail(controller, ownerId, list, detail, chat, blocks, onClose)
        return
    }
    val active = list == AssignmentList.Active
    BrowserTitle(stringResource(if (active) Res.string.assignment_active_cases else Res.string.assignment_accepted_cases))
    val page = state.page
    if (page.loading) BrowserText(stringResource(Res.string.case_loading))
    if (page.loaded && page.items.isEmpty()) {
        BrowserText(stringResource(if (active) Res.string.assignment_active_empty else Res.string.assignment_accepted_empty))
    }
    page.items.forEach { entry ->
        val summary = entry.summary
        if (summary != null) {
            CaseCard(summary) { controller.open(ownerId, list, entry.id) }
        } else {
            BrowserText(stringResource(entry.status.caseLabel))
            BrowserText(stringResource(Res.string.case_reference, entry.id))
            ActionButton(stringResource(Res.string.assignment_case_detail), "assignment_case_${entry.id}") {
                controller.open(ownerId, list, entry.id)
            }
        }
    }
    if (page.failed) {
        BrowserText(stringResource(Res.string.case_load_error))
        ActionButton(stringResource(Res.string.case_retry), "assignment_list_retry") { controller.loadPage(ownerId, list) }
    } else if (page.loaded && !page.loading) {
        if (page.nextCursor != null) {
            ActionButton(stringResource(Res.string.case_load_more), "assignment_list_next") {
                controller.loadPage(ownerId, list, append = true)
            }
        }
        ActionButton(stringResource(Res.string.case_refresh), "assignment_list_refresh") {
            controller.loadPage(ownerId, list)
        }
    }
}

@Composable
private fun AssignmentDetail(
    controller: CaseAssignmentController,
    ownerId: String,
    list: AssignmentList,
    state: AssignmentDetailState,
    chat: CaseChatSupport?,
    blocks: CaseBlockController?,
    onClose: () -> Unit,
    onClaimEligible: ((EligibleCase) -> Unit)? = null,
) {
    val timeline by controller.timeline.collectAsState()
    val foreground = LocalAppForeground.current
    val active by foreground.collectAsState()
    val navigation = LocalExternalNavigation.current
    val scope = rememberCoroutineScope()
    var navigationFailed by remember(ownerId, state.caseId) { mutableStateOf(false) }
    LaunchedEffect(controller, ownerId, list, state.caseId, foreground) {
        controller.watchDetail(ownerId, list, state.caseId, foreground)
    }
    ActionButton(
        stringResource(Res.string.case_back), "assignment_detail_back", state.canClose, onClose,
    )
    if (state.working) BrowserText(stringResource(Res.string.case_loading))
    state.issue?.let { issue -> BrowserText(stringResource(issue.caseActionLabel)) }
    if (state.released) BrowserTitle(stringResource(Res.string.assignment_released))
    val view = state.view.takeIf { active }
    val participant = view?.participant
    val summary = view?.entry?.summary
    val eligible = view?.eligible
    if (participant != null) BrowserTitle(stringResource(Res.string.assignment_assigned_to_you))
    when {
        eligible != null && onClaimEligible != null -> {
            EligibleCaseCard(eligible, ownerId, canClaim = !state.working && !state.recovering) { onClaimEligible(eligible) }
        }
        summary != null -> CaseCard(summary)
        else -> view?.entry?.let { BrowserText(stringResource(it.status.caseLabel)) }
    }
    if (view != null && (eligible == null || onClaimEligible == null) && !state.working && !state.recovering) {
        ComplaintAction(ownerId, ComplaintTarget.Case, view.entry.id)
    }
    BrowserText(stringResource(Res.string.case_reference, state.caseId))
    view?.entry?.closure?.let { CaseClosure(it) }
    if (participant != null) {
        val detail = participant.detail
        detail.assignmentId?.let { animalsos.media.PhotoPanel(ownerId, state.caseId, detail.photos, it, checking = state.working || state.recovering) }
        detail.description?.let { BrowserText(it) }
        detail.privateLandmark?.let { BrowserText(stringResource(Res.string.case_private_landmark, it)) }
        detail.exactPoint?.let { point ->
            BrowserText(stringResource(Res.string.case_private_location, point.lat.toString(), point.lon.toString()))
        }
        if (state.directionsPoint != null) {
            ActionButton(stringResource(Res.string.assignment_open_directions), "assignment_open_directions") {
                navigationFailed = false
                scope.launch {
                    val destination = controller.checkDirections(ownerId, list, state.caseId) ?: return@launch
                    if (foreground.value) navigationFailed = !navigation.openDirections(destination)
                }
            }
            if (navigationFailed) {
                BrowserText(
                    stringResource(Res.string.assignment_navigation_unavailable),
                    Modifier.testTag("assignment_navigation_unavailable"),
                )
            }
        }
        detail.reporterIsNearby?.let { nearby ->
            BrowserText(stringResource(if (nearby) Res.string.reporter_here else Res.string.reporter_away))
        }
        participant.reporterPhone?.let { BrowserText(stringResource(Res.string.assignment_reporter_phone, it)) }
        if (!state.recovering) {
            CaseLifecycleActions(detail.summary.status, reporter = false) { controller.act(ownerId, list, it) }
            var reason by remember(ownerId, state.caseId, detail.version) { mutableStateOf("") }
            DraftField(Res.string.assignment_release_reason, "assignment_release_reason", reason) {
                if (releaseReasonLength(it) <= ReleaseReasonLimit) reason = it
            }
            ActionButton(
                stringResource(Res.string.assignment_release), "assignment_release", releaseReason(reason) != null,
            ) { controller.release(ownerId, list, reason) }
        }
    }
    if (!state.working && !state.released) {
        ActionButton(stringResource(Res.string.assignment_refresh), "assignment_refresh") {
            controller.refreshDetail(ownerId, list)
        }
    }
    if (state.canRetry) {
        ActionButton(stringResource(Res.string.assignment_retry), "assignment_retry") {
            controller.retry(ownerId, list)
        }
    }
    if (view != null) CaseTimelinePanel(timeline) { append -> controller.loadTimeline(ownerId, list, append) }
    CaseChatPanel(
        chat, CaseChatTarget(ownerId, state.caseId, reporter = false),
        participant?.detail?.assignmentId?.let(::CaseChatAccess),
        checking = !active || (!state.released && (state.working || state.recovering ||
            (state.view == null && (state.checkingAccess || state.issue == ResponderIssue.Unavailable)))),
    )
    controller.blockCounterpart(ownerId, state.caseId)?.let { ComplaintAction(ownerId, ComplaintTarget.User, it) }
    if (participant?.reporterId != null && blocks != null) {
        BlockParticipantAction(blocks, CaseBlockSource(ownerId, state.caseId, reporter = false))
    }
}
