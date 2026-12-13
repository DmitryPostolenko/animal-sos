package animalsos.responder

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
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.selection.toggleable
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicText
import androidx.compose.foundation.verticalScroll
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import animalsos.cases.CaseBrowserController
import animalsos.cases.CaseBlockController
import animalsos.cases.CaseBrowserPage
import animalsos.cases.CaseChatSupport
import animalsos.cases.ServiceRegion
import animalsos.cases.label
import animalsos.drafts.DraftAnimal
import animalsos.moderation.ComplaintAction
import animalsos.moderation.ComplaintTarget
import animalsos.navigation.RouteBackHandler
import animalsos.report.ActionButton
import animalsos.report.DraftField
import animalsos.report.label as draftLabel
import animalsos.resources.*
import org.jetbrains.compose.resources.StringResource
import org.jetbrains.compose.resources.stringResource

private val ResponderInk = Color(0xFF1D5D6F)
private val ResponderBody = Color(0xFF37474F)
private val CardShape = RoundedCornerShape(10.dp)

@Composable
internal fun ResponderScreen(
    controller: ResponderController,
    caseBrowser: CaseBrowserController,
    assignments: CaseAssignmentController,
    ownerId: String?,
    chat: CaseChatSupport?,
    blocks: CaseBlockController?,
    onBack: () -> Unit,
) {
    val state by controller.state.collectAsState()
    val regions by caseBrowser.regions.collectAsState()
    val assignmentState by assignments.state.collectAsState()
    val canCoordinate = state.ownerId == ownerId && state.profile?.mayCoordinate == true
    val active = assignmentState.takeIf { it.ownerId == ownerId && it.list == AssignmentList.Active }
    RouteBackHandler(state.saving) { }
    if (ownerId != null && canCoordinate) AssignmentListEffect(assignments, ownerId, AssignmentList.Active)
    DisposableEffect(ownerId) {
        ownerId?.let(controller::show)
        onDispose { ownerId?.let(controller::hide) }
    }
    Column(
        Modifier.fillMaxSize().imePadding().verticalScroll(rememberScrollState()).padding(16.dp)
            .testTag("responder_screen"),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        ActionButton(
            stringResource(Res.string.responder_back), "responder_back",
            !state.saving && active?.detail?.canClose != false, onBack,
        )
        Heading(stringResource(Res.string.responder_title))
        if (ownerId == null) {
            Body(stringResource(Res.string.responder_sign_in))
            return
        }
        if (state.ownerId != ownerId) return

        val profile = state.profile
        if (canCoordinate && active?.detail != null) {
            AssignmentPanel(assignments, ownerId, AssignmentList.Active, active, chat, blocks) {
                assignments.close(ownerId, AssignmentList.Active)
                controller.loadCases(ownerId)
            }
            return
        }
        if (profile != null) {
            if (profile.ordinaryAccess) Body(stringResource(Res.string.responder_ordinary_access))
            if (!profile.ordinaryAccess || profile.status != VerificationStatus.NotApplied) {
                Body(stringResource(Res.string.responder_status, stringResource(profile.status.label)))
            }
        }
        if (state.loading || state.saving) Body(stringResource(Res.string.responder_working))
        state.profileIssue?.let { Body(stringResource(it.label)) }
        state.writeIssue?.let { Body(stringResource(it.label)) }
        if (state.retryWrite) {
            ActionButton(stringResource(Res.string.responder_retry_write), "responder_retry_write", !state.loading) {
                controller.retry(ownerId)
            }
        }
        if (profile != null || state.profileIssue != null) {
            ActionButton(
                stringResource(Res.string.responder_refresh), "responder_refresh", !state.loading && !state.saving,
            ) { controller.refresh(ownerId) }
        }
        if (profile == null) return

        val editable = !state.loading && !state.saving && !state.retryWrite && state.writeIssue != ResponderIssue.Conflict
        if (canCoordinate) {
            if (active != null) AssignmentPanel(assignments, ownerId, AssignmentList.Active, active, chat, blocks)
            EligibleCases(state, onLoad = { append -> controller.loadCases(ownerId, append) }) { case ->
                if (controller.canClaim(ownerId, case)) assignments.claim(ownerId, case)
            }
        }
        key(ownerId, profile.status) {
            if (profile.status.mayUpdate || profile.ordinaryAccess) {
                Settings(profile, editable) { changes -> controller.update(ownerId, changes) }
            }
            if (profile.status.mayApply) {
                var showApplication by remember { mutableStateOf(!profile.ordinaryAccess) }
                if (profile.ordinaryAccess) {
                    ActionButton(
                        stringResource(if (showApplication) Res.string.responder_cancel else Res.string.responder_specialist_apply),
                        "responder_specialist_apply", editable,
                    ) { showApplication = !showApplication }
                }
                if (showApplication) {
                    LaunchedEffect(caseBrowser) {
                        if (!regions.loaded) caseBrowser.loadRegions()
                    }
                    ApplicationForm(profile, regions, editable, caseBrowser::loadRegions) { application ->
                        controller.apply(ownerId, application)
                    }
                }
            }
        }
    }
}

@Composable
private fun ApplicationForm(
    profile: ResponderProfile,
    regions: CaseBrowserPage<ServiceRegion>,
    editable: Boolean,
    onLoadRegions: (append: Boolean) -> Unit,
    onApply: (ResponderApplication) -> Unit,
) {
    var name by remember { mutableStateOf(profile.displayName.orEmpty()) }
    var organization by remember { mutableStateOf(profile.organization.orEmpty()) }
    var contactType by remember { mutableStateOf(profile.contact?.type ?: ContactType.Email) }
    var contact by remember { mutableStateOf(profile.contact?.value.orEmpty()) }
    var regionId by remember { mutableStateOf(profile.regionId) }
    var area by remember { mutableStateOf(profile.proposedArea?.area ?: profile.approvedArea) }
    var animals by remember { mutableStateOf(profile.animals) }
    var capabilities by remember { mutableStateOf(profile.requestedCapabilities) }
    var availability by remember { mutableStateOf(profile.availability) }

    Heading(stringResource(Res.string.responder_apply_heading))
    Body(stringResource(Res.string.responder_apply_intro))
    DraftField(Res.string.responder_display_name, "responder_name", name, readOnly = !editable) { name = it }
    DraftField(Res.string.responder_organization, "responder_organization", organization, readOnly = !editable) {
        organization = it
    }
    Heading(stringResource(Res.string.responder_contact))
    Body(stringResource(Res.string.responder_contact_privacy))
    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
        Box(Modifier.weight(1f)) {
            ActionButton(
                stringResource(Res.string.responder_contact_email), "responder_email_type",
                editable && contactType != ContactType.Email,
            ) {
                contactType = ContactType.Email
                contact = ""
            }
        }
        Box(Modifier.weight(1f)) {
            ActionButton(
                stringResource(Res.string.responder_contact_phone), "responder_phone_type",
                editable && contactType != ContactType.Phone,
            ) {
                contactType = ContactType.Phone
                contact = ""
            }
        }
    }
    DraftField(
        if (contactType == ContactType.Email) Res.string.responder_contact_email else Res.string.responder_contact_phone_value,
        "responder_contact", contact, readOnly = !editable,
    ) { contact = it }
    val selectedRegion = regions.items.firstOrNull { it.id == regionId && it.enabled }
    if (!profile.ordinaryAccess) {
        RegionSelector(regions, selectedRegion, editable, onLoadRegions, onSelect = { regionId = it.id })
    }
    Heading(stringResource(Res.string.responder_service_area))
    Body(stringResource(Res.string.responder_fixed_area_copy))
    AreaFields(area, editable, onChange = { area = it })

    Heading(stringResource(Res.string.responder_animals))
    DraftAnimal.entries.forEach { animal ->
        Toggle(stringResource(animal.label), "responder_animal_${animal.wire}", animal in animals, editable) { checked ->
            animals = if (checked) animals + animal else animals - animal
        }
    }
    Heading(stringResource(Res.string.responder_capabilities))
    ResponderCapability.entries.forEach { capability ->
        Toggle(
            stringResource(capability.label), "responder_capability_${capability.wire}", capability in capabilities, editable,
        ) { checked -> capabilities = if (checked) capabilities + capability else capabilities - capability }
    }
    Toggle(
        stringResource(Res.string.responder_available), "responder_availability",
        availability == ResponderAvailability.Available, editable,
    ) { availability = if (it) ResponderAvailability.Available else ResponderAvailability.Paused }

    val validatedArea = area
    val verifiedContact = ResponderContact.create(contactType, contact)
    val normalizedName = name.trim()
    val normalizedOrganization = organization.trim().ifEmpty { null }
    val application = if (
        isPlainText(normalizedName, 80) && (normalizedOrganization == null || isPlainText(normalizedOrganization, 120)) &&
        (selectedRegion != null || (profile.ordinaryAccess && regionId != null)) && verifiedContact != null && validatedArea != null &&
        animals.isNotEmpty() && capabilities.isNotEmpty()
    ) {
        ResponderApplication(
            normalizedName, normalizedOrganization, verifiedContact, requireNotNull(regionId), validatedArea,
            animals, capabilities, availability,
        )
    } else {
        null
    }
    ActionButton(stringResource(Res.string.responder_submit), "responder_submit", application != null && editable) {
        application?.let(onApply)
    }
}

@Composable
internal fun RegionSelector(
    regions: CaseBrowserPage<ServiceRegion>,
    selection: ServiceRegion?,
    editable: Boolean,
    onLoad: (append: Boolean) -> Unit,
    onSelect: (ServiceRegion) -> Unit,
) {
    var expanded by remember { mutableStateOf(false) }
    Heading(stringResource(Res.string.responder_region))
    ActionButton(
        selection?.name ?: stringResource(Res.string.responder_pick_region), "responder_region_picker", editable,
    ) { expanded = !expanded }
    if (!expanded) return

    val enabled = regions.items.filter(ServiceRegion::enabled)
    enabled.forEach { region ->
        ActionButton(region.name, "responder_region_${region.id}", editable) {
            onSelect(region)
            expanded = false
        }
    }
    when {
        regions.loading -> Body(stringResource(Res.string.responder_working))
        regions.failed -> ActionButton(
            stringResource(Res.string.responder_retry), "responder_regions_retry", editable,
        ) { onLoad(regions.loaded) }
        regions.nextCursor != null -> ActionButton(
            stringResource(Res.string.responder_load_more), "responder_regions_next", editable,
        ) { onLoad(true) }
        regions.loaded && enabled.isEmpty() -> Body(stringResource(Res.string.responder_no_regions))
    }
}

@Composable
private fun Settings(profile: ResponderProfile, editable: Boolean, onUpdate: (ResponderProfilePatch) -> Unit) {
    val approved = profile.approvedArea
    val proposed = profile.proposedArea
    var changingArea by remember(proposed?.id) { mutableStateOf(false) }
    Heading(stringResource(Res.string.responder_settings))
    val available = profile.availability == ResponderAvailability.Available
    Body(stringResource(if (available) Res.string.responder_available else Res.string.responder_paused))
    ActionButton(
        stringResource(if (available) Res.string.responder_pause else Res.string.responder_resume),
        "responder_toggle_availability", editable,
    ) {
        val next = if (available) ResponderAvailability.Paused else ResponderAvailability.Available
        onUpdate(ResponderProfilePatch(availability = next))
    }
    Toggle(
        stringResource(Res.string.responder_new_case_push),
        "responder_new_case_push", profile.newCasePush, editable,
    ) { onUpdate(ResponderProfilePatch(newCasePush = it)) }
    if (profile.animals.isNotEmpty()) {
        Heading(stringResource(Res.string.responder_animals))
        Body(profile.animals.map { stringResource(it.label) }.joinToString(", "))
    }
    if (profile.requestedCapabilities.isNotEmpty()) {
        Heading(stringResource(Res.string.responder_capabilities))
        Body(profile.requestedCapabilities.map { stringResource(it.label) }.joinToString(", "))
    }
    if (profile.approvedCapabilities.isNotEmpty()) {
        Heading(stringResource(Res.string.responder_approved_capabilities))
        Body(profile.approvedCapabilities.map { stringResource(it.label) }.joinToString(", "))
    }
    Heading(stringResource(Res.string.responder_service_area))
    if (approved != null) {
        Body(stringResource(Res.string.responder_approved_radius, approved.radiusKm()))
    }
    if (proposed != null) {
        Body(stringResource(Res.string.responder_proposed_radius, proposed.area.radiusKm()))
    }
    if (!profile.status.mayUpdate) return
    ActionButton(
        stringResource(if (changingArea) Res.string.responder_cancel else Res.string.responder_change_area),
        "responder_edit_area", editable,
    ) { changingArea = !changingArea }
    if (changingArea) {
        val initial = proposed?.area ?: approved
        var area by remember(initial) { mutableStateOf(initial) }
        Body(stringResource(Res.string.responder_fixed_area_copy))
        AreaFields(initial, editable, onChange = { area = it })
        ActionButton(
            stringResource(Res.string.responder_submit_area), "responder_submit_area",
            editable && area != null && area != initial,
        ) { area?.let { onUpdate(ResponderProfilePatch(area = it)) } }
    }
}

@Composable
internal fun AreaFields(initial: ResponderArea?, editable: Boolean, onChange: (ResponderArea?) -> Unit) {
    var lat by remember { mutableStateOf(initial?.center?.lat?.toString().orEmpty()) }
    var lon by remember { mutableStateOf(initial?.center?.lon?.toString().orEmpty()) }
    var radius by remember { mutableStateOf(initial?.radiusKm().orEmpty()) }
    DraftField(Res.string.responder_latitude, "responder_latitude", lat, readOnly = !editable) {
        lat = it
        onChange(ResponderArea.create(it, lon, radius))
    }
    DraftField(Res.string.responder_longitude, "responder_longitude", lon, readOnly = !editable) {
        lon = it
        onChange(ResponderArea.create(lat, it, radius))
    }
    DraftField(Res.string.responder_radius, "responder_radius", radius, readOnly = !editable) {
        radius = it
        onChange(ResponderArea.create(lat, lon, it))
    }
}

@Composable
private fun EligibleCases(
    state: ResponderUiState,
    onLoad: (append: Boolean) -> Unit,
    onClaim: (EligibleCase) -> Unit,
) {
    Heading(stringResource(Res.string.responder_eligible_cases))
    when {
        state.profile?.availability == ResponderAvailability.Paused -> {
            Body(stringResource(Res.string.responder_cases_paused))
            return
        }
        state.saving || state.loading || state.retryWrite -> return
    }
    val page = state.cases
    state.casesIssue?.let { Body(stringResource(it.label)) }
    if (page.loading) Body(stringResource(Res.string.responder_working))
    if (page.loaded && page.items.isEmpty()) Body(stringResource(Res.string.responder_no_cases))
    page.items.forEach { case ->
        EligibleCaseCard(case, requireNotNull(state.ownerId), canClaim = !page.loading) { onClaim(case) }
    }
    if (page.failed) {
        ActionButton(stringResource(Res.string.responder_retry), "responder_cases_retry") { onLoad(false) }
    } else if (page.nextCursor != null && !page.loading) {
        ActionButton(stringResource(Res.string.responder_load_more), "responder_cases_next") { onLoad(true) }
    }
}

@Composable
internal fun EligibleCaseCard(case: EligibleCase, ownerId: String, canClaim: Boolean, onClaim: () -> Unit) {
    Column(
        Modifier.fillMaxWidth().background(Color.White, CardShape).padding(12.dp).testTag("responder_case_${case.id}"),
        verticalArrangement = Arrangement.spacedBy(4.dp),
    ) {
        Heading(stringResource(case.animal.label))
        Body(stringResource(case.situation.label))
        Body(stringResource(case.urgency.draftLabel))
        case.district?.let { Body(it) }
        case.approximateDistanceMeters?.let { Body(stringResource(Res.string.responder_case_distance, it)) }
        if (case.observations.isNotEmpty()) {
            Body(case.observations.map { stringResource(it.draftLabel) }.joinToString(", "))
        }
        if (canClaim) ComplaintAction(ownerId, ComplaintTarget.Case, case.id)
        animalsos.media.PhotoPanel(ownerId, case.id, case.photos, grant = "eligible", checking = !canClaim)
        ActionButton(stringResource(Res.string.assignment_claim), "assignment_claim_${case.id}", canClaim, onClaim)
    }
}

@Composable
internal fun Toggle(
    label: String,
    tag: String,
    checked: Boolean,
    enabled: Boolean,
    onChange: (Boolean) -> Unit,
) {
    Row(
        Modifier.fillMaxWidth().border(1.dp, ResponderInk, CardShape).background(Color.White, CardShape)
            .toggleable(value = checked, enabled = enabled, role = Role.Checkbox, onValueChange = onChange)
            .testTag(tag).padding(12.dp),
        horizontalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        BasicText(if (checked) "☑" else "☐", style = TextStyle(color = ResponderInk, fontSize = 16.sp))
        Body(label)
    }
}

@Composable
private fun Heading(text: String) {
    BasicText(text, style = TextStyle(color = ResponderInk, fontSize = 18.sp, fontWeight = FontWeight.Bold))
}

@Composable
private fun Body(text: String) {
    BasicText(text, style = TextStyle(color = ResponderBody, fontSize = 15.sp))
}

private fun ResponderArea.radiusKm(): String =
    if (radiusMeters % 1_000 == 0) (radiusMeters / 1_000).toString() else (radiusMeters / 1_000.0).toString()

private fun isPlainText(value: String, maximum: Int): Boolean =
    value.length in 1..maximum && value.none { it in '\u0000'..'\u001f' || it in '\u007f'..'\u009f' }

private val VerificationStatus.label: StringResource
    get() = when (this) {
        VerificationStatus.NotApplied -> Res.string.responder_not_applied
        VerificationStatus.Pending -> Res.string.responder_pending
        VerificationStatus.Approved -> Res.string.responder_approved
        VerificationStatus.Rejected -> Res.string.responder_rejected
        VerificationStatus.Suspended -> Res.string.responder_suspended
    }

private val ResponderCapability.label: StringResource
    get() = when (this) {
        ResponderCapability.BasicAssistance -> Res.string.responder_basic_assistance
        ResponderCapability.Transport -> Res.string.responder_transport
        ResponderCapability.WildlifeHandling -> Res.string.responder_wildlife
        ResponderCapability.VeterinaryCare -> Res.string.responder_veterinary
    }

internal val ResponderIssue.label: StringResource
    get() = when (this) {
        ResponderIssue.Unauthorized -> Res.string.responder_sign_in
        ResponderIssue.Forbidden -> Res.string.responder_forbidden
        ResponderIssue.Invalid -> Res.string.responder_invalid
        ResponderIssue.Conflict -> Res.string.responder_conflict
        ResponderIssue.Unavailable -> Res.string.responder_unavailable
    }
