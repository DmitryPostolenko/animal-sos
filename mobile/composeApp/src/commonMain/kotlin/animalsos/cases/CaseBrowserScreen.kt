package animalsos.cases

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicText
import androidx.compose.foundation.verticalScroll
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import animalsos.LocalAppForeground
import animalsos.location.GeoPoint
import animalsos.map.AnimalMap
import animalsos.time.localTimestamp
import animalsos.map.MapPreviewMode
import animalsos.map.MapStatus
import animalsos.map.PublicCasePin
import animalsos.moderation.ComplaintAction
import animalsos.moderation.ComplaintTarget
import animalsos.navigation.RouteBackHandler
import animalsos.report.ActionButton
import animalsos.resources.*
import animalsos.responder.AcceptedCasesScreen
import animalsos.responder.CaseAssignmentController
import animalsos.responder.ResponderIssue
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import org.jetbrains.compose.resources.StringResource
import org.jetbrains.compose.resources.stringResource
import kotlin.time.Clock

private val BrowserBackground = Color(0xFFF8F9F3)
private val BrowserInk = Color(0xFF1D5D6F)
private val BrowserBody = Color(0xFF37474F)

@Composable
internal fun NearbyCasesScreen(
    controller: CaseBrowserController,
    mapMode: MapPreviewMode,
    followUp: CaseFollowUpController? = null,
    ownerId: String? = null,
) {
    val nearby by controller.nearby.collectAsState()
    val activeViewport by controller.nearbyViewport.collectAsState()
    val filters by controller.nearbyFilters.collectAsState()
    var lastViewport by remember { mutableStateOf(activeViewport) }
    val selected by controller.publicCase.collectAsState()
    val timeline by controller.publicTimeline.collectAsState()
    var showContacts by remember { mutableStateOf(false) }
    var mapStatus by remember(mapMode) { mutableStateOf(MapStatus.Loading) }
    var recenterRequest by remember { mutableIntStateOf(0) }
    val listState = rememberLazyListState()
    val scope = rememberCoroutineScope()
    val pins = remember(nearby.items) {
        nearby.items.mapNotNull { entry -> entry.approximatePoint?.let { PublicCasePin(entry.id, it) } }
    }
    var cluster by remember(pins, filters, activeViewport) { mutableStateOf(emptyList<String>()) }
    val selectedId = selected?.id
    RouteBackHandler(selectedId != null || cluster.isNotEmpty() || showContacts) {
        when {
            selectedId != null -> controller.clearPublicCase()
            cluster.isNotEmpty() -> cluster = emptyList()
            else -> showContacts = false
        }
    }
    var mapCenter by remember { mutableStateOf<GeoPoint?>(null) }
    LaunchedEffect(pins, selectedId) {
        // Center the initial list once. Loading a new area must preserve the camera the user chose.
        if (selectedId != null) {
            pins.firstOrNull { it.caseId == selectedId }?.let { mapCenter = it.approximatePoint }
        } else if (mapCenter == null && activeViewport == null) {
            mapCenter = pins.firstOrNull()?.approximatePoint
        }
    }

    val foreground = LocalAppForeground.current
    LaunchedEffect(controller, foreground) { controller.watchNearby(foreground) }
    LaunchedEffect(controller, selectedId, foreground) {
        if (selectedId != null) controller.watchPublicCase(selectedId, foreground)
    }
    LaunchedEffect(selectedId) {
        if (selectedId != null) listState.animateScrollToItem(if (mapMode == MapPreviewMode.Manual) 1 else 2)
    }

    LazyColumn(
        state = listState,
        modifier = Modifier.fillMaxSize().background(BrowserBackground).testTag("case_nearby_list"),
        contentPadding = PaddingValues(16.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        item {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                BrowserTitle(stringResource(Res.string.case_tab_nearby))
                ActionButton(stringResource(Res.string.case_regional_contacts), "case_regional_contacts_toggle") {
                    showContacts = !showContacts
                }
                if (showContacts) RegionalContacts(controller)
                if (activeViewport != null) {
                    ActionButton(stringResource(Res.string.case_map_clear_area), "case_clear_area") {
                        controller.searchNearby(null)
                    }
                }
                OperatorContactAction(controller)
                NearbyFilterPanel(filters) { controller.searchNearby(activeViewport, it) }
            }
        }
        if (mapMode != MapPreviewMode.Manual) item {
            var visibleViewport by remember { mutableStateOf<CaseViewport?>(null) }
            val initialBounds = remember { lastViewport.takeIf { selectedId == null } }
            Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                val notice = if (mapMode is MapPreviewMode.Configured && !mapMode.rehearsal) {
                    Res.string.nearby_public_notice
                } else Res.string.case_map_notice
                BrowserText(stringResource(notice))
                AnimalMap(
                    point = null,
                    mode = mapMode,
                    onStatusChanged = { mapStatus = it },
                    modifier = Modifier.fillMaxWidth().height(206.dp).testTag("case_nearby_map"),
                    recenterPoint = mapCenter,
                    publicPins = pins,
                    onPublicPinsSelected = { ids ->
                        if (ids.size == 1) {
                            cluster = emptyList()
                            controller.selectPublicCase(ids.single())
                        } else {
                            controller.clearPublicCase()
                            cluster = ids
                            scope.launch { listState.animateScrollToItem(1) }
                        }
                    },
                    recenterRequest = recenterRequest,
                    initialBounds = initialBounds,
                    onViewportChanged = {
                        visibleViewport = it
                        if (it != null) lastViewport = it
                    },
                )
                val mapLabel = when (mapStatus) {
                    MapStatus.Loading -> Res.string.case_map_loading
                    MapStatus.Ready -> if (pins.isEmpty()) Res.string.case_map_no_pins else Res.string.case_map_ready
                    MapStatus.Unavailable -> Res.string.case_map_unavailable
                }
                BrowserText(stringResource(mapLabel), Modifier.testTag("case_nearby_map_status"))
                if (mapStatus == MapStatus.Ready) {
                    val bounds = visibleViewport
                    if (bounds == null) {
                        BrowserText(stringResource(Res.string.case_map_zoom_to_search))
                    }
                    ActionButton(stringResource(Res.string.case_map_search_area), "case_search_area", bounds != null) {
                        if (bounds != null) controller.searchNearby(bounds)
                    }
                }
            }
        }
        if (cluster.isNotEmpty()) {
            item {
                BrowserTitle(stringResource(Res.string.nearby_choose_case, cluster.size), Modifier.testTag("case_cluster"))
                ActionButton(stringResource(Res.string.draft_cancel), "case_cluster_close") { cluster = emptyList() }
            }
            items(nearby.items.filter { it.id in cluster }, key = { "cluster_" + it.id }) { entry ->
                Column(Modifier.testTag("case_cluster_" + entry.id).clickable(role = Role.Button) {
                    cluster = emptyList()
                    controller.selectPublicCase(entry.id)
                }) {
                    CaseCard(entry)
                    BrowserText(stringResource(Res.string.case_reference, entry.id))
                }
            }
        }
        item {
            val case = selected
            if (case != null) {
                Column(
                    Modifier.testTag("case_public_detail"),
                    verticalArrangement = Arrangement.spacedBy(8.dp),
                ) {
                    val summary = case.value
                    if (summary != null) CaseCard(summary)
                    case.storedAt?.let { BrowserText(stringResource(Res.string.last_refreshed_at, localTimestamp(it))) }
                    when {
                        case.failed -> {
                            val message = if (case.cached) Res.string.case_cached_notice
                                else case.issue?.caseActionLabel ?: Res.string.case_load_error
                            BrowserText(stringResource(message))
                            ActionButton(stringResource(Res.string.case_retry), "case_retry_public_detail") {
                                controller.loadPublicCase(case.id)
                            }
                        }
                        summary == null -> BrowserText(stringResource(Res.string.case_loading))
                    }
                    if (summary?.approximatePoint != null && mapStatus == MapStatus.Ready) {
                        ActionButton(stringResource(Res.string.case_center_map), "case_center_map") {
                            recenterRequest++
                            scope.launch { listState.animateScrollToItem(1) }
                        }
                    }
                    if (summary != null && !case.cached && !nearby.cached && ownerId != null) ComplaintAction(ownerId, ComplaintTarget.Case, summary.id)
                    if (summary != null && !case.cached && !nearby.cached && followUp != null) {
                        CaseFollowUpActions(followUp, ownerId, summary)
                    }
                    if (summary != null && !case.cached) CaseTimelinePanel(timeline, controller::loadPublicTimeline)
                    ActionButton(stringResource(Res.string.case_close_detail), "case_close_public_detail") {
                        controller.clearPublicCase()
                    }
                }
            }
        }
        item {
            BrowserTitle(stringResource(Res.string.case_public_list_title))
            nearby.storedAt?.let { BrowserText(stringResource(Res.string.last_refreshed_at, localTimestamp(it))) }
        }
        items(nearby.items, key = { it.id }) { entry ->
            CaseCard(entry, onOpen = {
                cluster = emptyList()
                controller.selectPublicCase(entry.id)
            })
        }
        item {
            BrowserPageActions(
                nearby, Res.string.case_public_empty, "case_nearby",
                load = controller::loadNearby,
            )
        }
    }
}

@Composable
internal fun MyCasesScreen(
    controller: CaseBrowserController,
    ownerId: String?,
    assignments: CaseAssignmentController?,
    chat: CaseChatSupport?,
    blocks: CaseBlockController?,
    onOpenCase: (String) -> Unit,
) {
    val activeOwner by controller.ownerId.collectAsState()
    val cases by controller.reported.collectAsState()
    val owner = ownerId?.takeIf { it == activeOwner }
    var acceptedOwner by rememberSaveable(ownerId) { mutableStateOf<String?>(null) }
    if (owner != null && acceptedOwner == owner && assignments != null) {
        AcceptedCasesScreen(assignments, owner, chat, blocks) { acceptedOwner = null }
        return
    }
    val visibleCases = cases.takeIf { owner != null && it.contextId == owner } ?: CaseBrowserPage()
    LaunchedEffect(controller, owner) { if (owner != null) controller.loadReported(owner) }

    LazyColumn(
        modifier = Modifier.fillMaxSize().background(BrowserBackground).testTag("case_mine_list"),
        contentPadding = PaddingValues(16.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        item { BrowserTitle(stringResource(Res.string.case_tab_mine)) }
        if (owner != null) {
            if (assignments != null) {
                item {
                    ActionButton(stringResource(Res.string.assignment_accepted_cases), "case_mine_accepted") {
                        acceptedOwner = owner
                    }
                }
            }
            items(visibleCases.items, key = { it.summary.id }) { entry ->
                CaseCard(entry.summary, entry.coordinationReview) { onOpenCase(entry.summary.id) }
            }
            item {
                BrowserPageActions(visibleCases, Res.string.case_mine_empty, "case_mine") { append ->
                    controller.loadReported(owner, append)
                }
            }
        } else {
            item { BrowserText(stringResource(Res.string.case_sign_in_required)) }
        }
    }
}

@Composable
internal fun OwnerCaseScreen(
    controller: CaseBrowserController,
    ownerId: String?,
    caseId: String,
    onBack: () -> Unit,
    justPublished: Boolean = false,
    chat: CaseChatSupport? = null,
    blocks: CaseBlockController? = null,
) {
    val activeOwner by controller.ownerId.collectAsState()
    val ownerCase by controller.ownerCase.collectAsState()
    val timeline by controller.ownerTimeline.collectAsState()
    val owner = ownerId?.takeIf { it == activeOwner }
    val foreground = LocalAppForeground.current
    val active by foreground.collectAsState()
    LaunchedEffect(controller, owner, caseId, foreground) {
        if (owner != null) controller.watchOwnerCase(owner, caseId, foreground)
    }
    DisposableEffect(controller, owner, caseId) {
        onDispose { if (owner != null) controller.clearOwnerCase(owner, caseId) }
    }

    Column(
        Modifier.fillMaxSize().background(BrowserBackground).imePadding().verticalScroll(rememberScrollState())
            .padding(16.dp).testTag("owner_case_detail"),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        ActionButton(stringResource(Res.string.case_back), "owner_case_back", onBack)
        if (owner == null) {
            BrowserText(stringResource(Res.string.case_sign_in_required))
            return@Column
        }
        val currentRequest = ownerCase?.takeIf { it.id == caseId && it.ownerId == owner }
        val request = currentRequest.takeIf { active }
        val detail = request?.value
        request?.issue?.let { BrowserText(stringResource(it.caseActionLabel)) }
        request?.receipt?.let { BrowserText(stringResource(it.type.label), Modifier.testTag("case_review_queued")) }
        when {
            detail != null -> {
                if (justPublished) {
                    val confirmed = if (detail.summary.status == CaseStatus.Open && detail.coordinationReview == null) {
                        Res.string.case_created_open
                    } else {
                        Res.string.case_created
                    }
                    BrowserTitle(stringResource(confirmed), Modifier.testTag("owner_case_confirmation"))
                }
                CaseCard(detail.summary, detail.coordinationReview)
                if (!request.working) ComplaintAction(owner, ComplaintTarget.Case, caseId)
                BrowserText(stringResource(Res.string.case_reference, detail.summary.id))
                OwnerCaseResponse(detail, controller, owner)
                detail.description?.let { BrowserText(it) }
                detail.privateLandmark?.let { BrowserText(stringResource(Res.string.case_private_landmark, it)) }
                detail.exactPoint?.let { point ->
                    BrowserText(stringResource(Res.string.case_private_location, point.lat.toString(), point.lon.toString()))
                }
                detail.closure?.let { CaseClosure(it) }
                detail.outcomeNote?.let { BrowserText(it, Modifier.testTag("case_outcome_note")) }
                if (detail.version != null && !request.recovering) {
                    if (!detail.summary.status.terminal) {
                        androidx.compose.runtime.key(owner, caseId, detail.version, detail.assignmentId) {
                            ReporterEditPanel(detail) { edit ->
                                controller.editOwnerCase(owner, caseId, detail.version, edit)
                            }
                        }
                    }
                    CaseLifecycleActions(detail.summary.status, reporter = true, receipt = request.receipt) {
                        controller.actOnOwnerCase(owner, it)
                    }
                }
                ActionButton(stringResource(Res.string.assignment_refresh), "case_refresh_owner_detail") {
                    controller.loadOwnerCase(owner, caseId, refresh = true)
                }
                CaseTimelinePanel(timeline, controller::loadOwnerTimeline)
            }
            request?.failed == true -> {
                BrowserText(stringResource(Res.string.case_load_error))
                ActionButton(stringResource(Res.string.case_retry), "case_retry_owner_detail") {
                    controller.loadOwnerCase(owner, caseId, refresh = true)
                }
            }
            else -> BrowserText(stringResource(Res.string.case_loading))
        }
        // Keep the native request mounted without rendering any private content during the handoff.
        animalsos.media.PhotoPanel(owner, caseId, detail?.photos.orEmpty(), grant = "reporter", reporter = true,
            activeCase = detail?.summary?.status in publicStatuses,
            checking = !active || request == null || request.working)
        CaseChatPanel(
            chat, CaseChatTarget(owner, caseId, reporter = true), detail?.reporterChatAccess,
            checking = !active || currentRequest == null || currentRequest.working ||
                (currentRequest.value == null && currentRequest.issue == ResponderIssue.Unavailable),
        )
        if (detail != null) controller.blockCounterpart(owner, caseId)?.let { ComplaintAction(owner, ComplaintTarget.User, it) }
        if (detail?.assignedResponderId != null && blocks != null) {
            BlockParticipantAction(blocks, CaseBlockSource(owner, caseId, reporter = true))
        }
        if (request?.canRetry == true) {
            ActionButton(stringResource(Res.string.assignment_retry), "case_retry_owner_action") {
                controller.retryOwnerAction(owner)
            }
        }
    }
}

@Composable
private fun OwnerCaseResponse(detail: CaseDetail, controller: CaseBrowserController, owner: String) {
    val response = detail.matchingState ?: return
    val label = when (response) {
        CaseResponseState.NotEvaluated -> Res.string.case_response_pending
        CaseResponseState.NoCandidates -> Res.string.case_response_no_candidates
        CaseResponseState.WaitingForAcceptance -> Res.string.case_response_waiting
        CaseResponseState.Assigned, CaseResponseState.Closed -> return
    }
    BrowserText(stringResource(label), Modifier.testTag("case_response_${response.wire}"))
    if (detail.contactRegionId != null) {
        val contacts by controller.ownerContacts.collectAsState()
        val id = detail.summary.id
        val page = contacts.takeIf { it.contextId == id } ?: CaseBrowserPage()
        VerifiedRegionalContacts(page) { append -> controller.loadOwnerContacts(owner, id, append) }
    }
}

@Composable
private fun VerifiedRegionalContacts(
    page: CaseBrowserPage<RegionalContact>, operatorsOnly: Boolean = false, load: (Boolean) -> Unit,
) {
    var now by remember(page.items) { mutableStateOf(Clock.System.now()) }
    LaunchedEffect(page.items) {
        while (true) {
            val current = Clock.System.now()
            now = current
            val nextExpiry = page.items.asSequence().filter { it.isCurrentAt(current) }.minOfOrNull { it.expiresAt }
                ?: break
            delay(nextExpiry - current)
        }
    }
    val candidates = if (operatorsOnly) page.items.filter { it.isOperator } else page.items
    val currentContacts = candidates.filter { it.isCurrentAt(now) }
    val tag = if (operatorsOnly) "moderation_operators" else "case_owner_contacts"
    Column(
        Modifier.testTag(tag),
        verticalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        if (!operatorsOnly) BrowserTitle(stringResource(Res.string.case_owner_contacts_title))
        if (currentContacts.any { it.hours.isNotEmpty() }) {
            BrowserText(stringResource(Res.string.case_owner_contacts_local_hours))
        }
        currentContacts.forEach { RegionalContactCard(it) }
        if (currentContacts.size < candidates.size) {
            BrowserText(stringResource(Res.string.case_owner_contacts_expired))
        }
        val empty = when {
            operatorsOnly && page.nextCursor != null -> Res.string.complaint_operators_more
            operatorsOnly -> Res.string.complaint_operators_empty
            page.nextCursor != null -> Res.string.case_owner_contacts_empty_so_far
            else -> Res.string.case_owner_contacts_empty
        }
        BrowserPageActions(page.copy(items = currentContacts), empty, tag, load)
    }
}

@Composable
internal fun OperatorContactAction(controller: CaseBrowserController) {
    var open by remember { mutableStateOf(false) }
    ActionButton(stringResource(Res.string.complaint_operators), "moderation_operator_contacts") { open = !open }
    if (open) RegionalContacts(controller, operatorsOnly = true)
}

@Composable
internal fun RegionalContacts(controller: CaseBrowserController, operatorsOnly: Boolean = false) {
    val regions by controller.regions.collectAsState()
    val contacts by controller.contacts.collectAsState()
    val regionId by controller.contactRegionId.collectAsState()
    LaunchedEffect(controller) { controller.loadRegions() }
    Column(
        Modifier.testTag("case_regional_contacts"),
        verticalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        val selected = regions.items.firstOrNull { it.id == regionId }
        if (selected != null) {
            val regionContacts = contacts.takeIf { it.contextId == selected.id } ?: CaseBrowserPage()
            BrowserText(stringResource(Res.string.case_contact_time_zone, selected.timezone))
            if (operatorsOnly) {
                VerifiedRegionalContacts(regionContacts, operatorsOnly = true) { append -> controller.loadContacts(selected.id, append) }
            } else {
                regionContacts.items.forEach { RegionalContactCard(it) }
                BrowserPageActions(regionContacts, Res.string.case_contacts_empty, "case_contacts") { append ->
                    controller.loadContacts(selected.id, append)
                }
            }
        }
        BrowserText(stringResource(Res.string.case_choose_region))
        regions.items.forEach { region ->
            val name = if (region.enabled) region.name else stringResource(Res.string.case_region_reference, region.name)
            ActionButton(name, "case_region_${region.id}") { controller.loadContacts(region.id) }
        }
        BrowserPageActions(regions, Res.string.case_regions_empty, "case_regions", controller::loadRegions)
    }
}

@Composable
private fun RegionalContactCard(contact: RegionalContact) {
    Column(
        Modifier.fillMaxWidth().background(Color.White, RoundedCornerShape(12.dp)).padding(12.dp),
        verticalArrangement = Arrangement.spacedBy(4.dp),
    ) {
        BrowserTitle(contact.name)
        contact.organizationName?.let { BrowserText(it) }
        if (contact.isExpired) BrowserText(stringResource(Res.string.case_contact_expired))
        contact.phone?.let { BrowserText(it) }
        contact.url?.let { BrowserText(it) }
        if (contact.hours.isEmpty()) {
            BrowserText(stringResource(Res.string.case_contact_hours_unknown))
        } else {
            contact.hours.forEach { interval ->
                val day = weekdays.getOrNull(interval.dayOfWeek - 1)
                if (day != null) {
                    BrowserText(stringResource(Res.string.case_contact_hours, stringResource(day), interval.opensAt, interval.closesAt))
                }
            }
        }
    }
}

private val weekdays = listOf(
    Res.string.case_monday,
    Res.string.case_tuesday,
    Res.string.case_wednesday,
    Res.string.case_thursday,
    Res.string.case_friday,
    Res.string.case_saturday,
    Res.string.case_sunday,
)

@Composable
private fun <T> BrowserPageActions(
    page: CaseBrowserPage<T>,
    emptyText: StringResource,
    tag: String,
    load: (Boolean) -> Unit,
) {
    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
        when {
            page.loading || (!page.loaded && !page.failed) -> BrowserText(stringResource(Res.string.case_loading))
            page.zoomInRequired -> BrowserText(stringResource(Res.string.case_map_zoom_to_search), Modifier.testTag("${tag}_error"))
            page.failed -> {
                BrowserText(stringResource(page.issue?.caseActionLabel ?: Res.string.case_load_error), Modifier.testTag("${tag}_error"))
                if (page.cached) BrowserText(stringResource(Res.string.case_cached_notice), Modifier.testTag("${tag}_cached"))
                ActionButton(stringResource(Res.string.case_retry), "${tag}_retry") { load(page.retryAppend) }
            }
            else -> {
                if (page.items.isEmpty()) BrowserText(stringResource(emptyText))
                if (page.nextCursor != null) {
                    ActionButton(stringResource(Res.string.case_load_more), "${tag}_more") { load(true) }
                }
                ActionButton(stringResource(Res.string.case_refresh), "${tag}_refresh") { load(false) }
            }
        }
    }
}

@Composable
internal fun CaseCard(summary: CaseSummary, review: CoordinationReview? = null, onOpen: (() -> Unit)? = null) {
    val card = Modifier.fillMaxWidth().background(Color.White, RoundedCornerShape(12.dp))
    Column(
        (if (onOpen == null) card else card.clickable(role = Role.Button, onClick = onOpen)
            .testTag("case_card_${summary.id}")).padding(12.dp),
        verticalArrangement = Arrangement.spacedBy(4.dp),
    ) {
        BrowserTitle(stringResource(summary.animalType.label))
        BrowserText(stringResource(summary.situation.label))
        if (review == null) {
            BrowserText(stringResource(summary.status.label))
        } else {
            BrowserText(stringResource(review.label), Modifier.testTag("case_coordination_${review.wire}"))
        }
        summary.district?.let { BrowserText(it) }
        BrowserText(stringResource(Res.string.case_seen_at, localTimestamp(summary.observedAt)))
        BrowserText(stringResource(Res.string.case_updated_at, localTimestamp(summary.updatedAt)))
    }
}

@Composable
internal fun BrowserTitle(text: String, modifier: Modifier = Modifier) {
    BasicText(text, modifier, style = TextStyle(color = BrowserInk, fontSize = 18.sp, fontWeight = FontWeight.Bold))
}

@Composable
internal fun BrowserText(text: String, modifier: Modifier = Modifier) {
    BasicText(text, modifier, style = TextStyle(color = BrowserBody, fontSize = 15.sp))
}
