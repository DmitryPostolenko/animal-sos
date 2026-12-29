package animalsos.report

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawingPadding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.selection.toggleable
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicText
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.verticalScroll
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.window.Dialog
import animalsos.cases.CaseBrowserPage
import animalsos.cases.CaseFollowUpController
import animalsos.cases.DuplicateQuery
import animalsos.cases.DuplicateSuggestionPanel
import animalsos.cases.label
import animalsos.drafts.Draft
import animalsos.drafts.DraftAnimal
import animalsos.drafts.DraftChoice
import animalsos.drafts.DraftObservation
import animalsos.drafts.DraftSituation
import animalsos.drafts.DraftSlot
import animalsos.drafts.DraftState
import animalsos.drafts.DraftUrgency
import animalsos.help.HelpDestination
import animalsos.help.PolicyDialog
import animalsos.map.MapPreviewMode
import animalsos.resources.*
import animalsos.time.displayNow
import animalsos.time.localTimestamp
import kotlin.time.Clock
import kotlin.time.Duration.Companion.days
import kotlin.time.Instant
import org.jetbrains.compose.resources.StringResource
import org.jetbrains.compose.resources.stringResource

private val DraftInk = Color(0xFF1D5D6F)
private val DraftBody = Color(0xFF37474F)
private val DraftError = Color(0xFF9E3030)

private enum class DraftStep(val title: StringResource, val tag: String) {
    What(Res.string.draft_what_tab, "draft_what_tab"),
    Where(Res.string.draft_location_tab, "draft_location_tab"),
    Details(Res.string.draft_details_tab, "draft_details_tab"),
}

@Composable
fun DraftScreen(
    controller: DraftController,
    mapMode: MapPreviewMode,
    accountAction: (@Composable () -> Unit)? = null,
) {
    DraftScreen(controller, mapMode, null, null, accountAction)
}

@Composable
internal fun DraftScreen(
    controller: DraftController,
    mapMode: MapPreviewMode,
    followUp: CaseFollowUpController?,
    ownerId: String?,
    accountAction: (@Composable () -> Unit)?,
    publicationAvailable: Boolean = accountAction != null,
    onContacts: (() -> Unit)? = null,
) {
    val state by controller.state.collectAsState()
    var stepName by rememberSaveable { mutableStateOf(DraftStep.What.name) }
    val step = DraftStep.valueOf(stepName)
    val displayedSlot = state.slot
    var pendingDeletionId by remember(displayedSlot, ownerId) { mutableStateOf<String?>(null) }
    val focus = LocalFocusManager.current
    val draft = state.draft?.takeIf { it.ownerId == null || it.ownerId == ownerId }
    val published = state.publishedCase != null
    val pending = draft != null && draft.state != DraftState.Draft
    val selectStep: (DraftStep) -> Unit = {
        focus.clearFocus()
        stepName = it.name
    }
    Column(
        Modifier.fillMaxSize().background(Color(0xFFF8F9F3)).safeDrawingPadding(),
    ) {
        val statusText = when {
            published -> Res.string.case_created
            pending && state.saveStatus == DraftSaveStatus.Error -> Res.string.draft_publish_storage_error
            draft?.state == DraftState.Submitting -> Res.string.draft_publishing
            draft?.state == DraftState.RetryNeeded -> Res.string.draft_retry_status
            draft?.state == DraftState.Conflict -> Res.string.draft_conflict_status
            else -> when (state.saveStatus) {
                DraftSaveStatus.Loading -> Res.string.draft_loading
                DraftSaveStatus.NewGuest -> Res.string.draft_guest_ready
                DraftSaveStatus.Saving -> Res.string.draft_saving
                DraftSaveStatus.Saved -> Res.string.draft_saved
                DraftSaveStatus.Error -> when (state.errorOperation) {
                    DraftErrorOperation.Open -> Res.string.draft_open_error
                    DraftErrorOperation.Delete -> Res.string.draft_delete_error
                    else -> Res.string.draft_save_error
                }
            }
        }
        Row(
            Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 8.dp),
            horizontalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            val statusSemantics = if (pending || published || state.saveStatus == DraftSaveStatus.Error) {
                Modifier.semantics { liveRegion = LiveRegionMode.Polite }
            } else {
                Modifier
            }
            BasicText(
                stringResource(statusText),
                modifier = Modifier.weight(1f).testTag(
                    if (!published && state.saveStatus == DraftSaveStatus.Saved) "draft_saved"
                    else "draft_save_status",
                ).then(statusSemantics),
                style = TextStyle(color = DraftBody, fontSize = 14.sp),
            )
            if (accountAction != null) {
                Box(Modifier.weight(1f)) { accountAction() }
            } else if (draft != null && state.choice != null && !published) {
                val choice = checkNotNull(state.choice)
                val text = when (choice) {
                    DraftChoice.OpenGuest -> Res.string.draft_open_guest
                    DraftChoice.OpenPrimary -> Res.string.draft_open_primary
                    DraftChoice.AttachGuest -> Res.string.draft_attach_guest
                }
                Box(Modifier.weight(1f)) {
                    ActionButton(
                        stringResource(text), "draft_switch",
                        state.saveStatus == DraftSaveStatus.Saved && draft.state != DraftState.Submitting,
                    ) {
                        focus.clearFocus()
                        controller.chooseDraft(draft.clientRequestId, choice, ownerId)
                    }
                }
            }
        }
        if (draft != null && state.slot == DraftSlot.OfflineGuest && !published) {
            val message = when {
                !publicationAvailable -> Res.string.draft_guest_unverified
                state.choice == DraftChoice.OpenPrimary -> Res.string.draft_guest_separate
                else -> Res.string.draft_guest_local
            }
            DraftText(
                stringResource(message),
                Modifier.padding(horizontal = 16.dp).testTag("draft_guest_notice").semantics { liveRegion = LiveRegionMode.Polite },
            )
        }
        if (!published && state.publication.error != null) {
            Box(Modifier.padding(horizontal = 16.dp, vertical = 4.dp)) {
                DraftPublicationNotice(state.publication.error, controller.policies.isDevelopment)
            }
        }
        if (!published && state.saveStatus == DraftSaveStatus.Error) {
            Box(Modifier.padding(horizontal = 16.dp)) {
                val retryText = if (state.errorOperation == DraftErrorOperation.Delete) {
                    Res.string.draft_retry_delete
                } else {
                    Res.string.draft_retry
                }
                ActionButton(stringResource(retryText), "draft_retry", controller::retry)
            }
        }
        val archive = state.archive
        if (!published && ownerId != null && archive?.ownerId == ownerId && draft != null) {
            key(ownerId, archive.clientRequestId) {
                ArchiveViewer(archive, state.archiveDeleteFailed) {
                    controller.deleteArchive(archive.clientRequestId, ownerId)
                }
            }
        }
        if (draft != null && pending && !published) {
            Column(
                Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(20.dp).testTag("draft_details"),
                verticalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                if (draft.state == DraftState.Conflict && ownerId != null) {
                    if (archive == null) {
                        DraftText(stringResource(Res.string.draft_archive_explanation))
                        ActionButton(
                            stringResource(Res.string.draft_archive), "draft_archive",
                            state.saveStatus == DraftSaveStatus.Saved,
                        ) {
                            selectStep(DraftStep.What)
                            controller.archiveConflict(draft.clientRequestId, ownerId)
                        }
                    } else {
                        DraftText(stringResource(Res.string.draft_archive_full))
                    }
                }
                if (draft.state == DraftState.RetryNeeded) {
                    DraftText(stringResource(Res.string.draft_retry_needed), Modifier.testTag("draft_retry_needed"))
                    ActionButton(stringResource(Res.string.draft_retry_publish), "draft_publish", state.canPublish) {
                        controller.publishDraft()
                    }
                }
                ActionButton(stringResource(Res.string.draft_details_tab), "draft_details_tab") {
                    selectStep(DraftStep.Details)
                }
                if (step == DraftStep.Details) {
                    FrozenDetails(draft, "draft_description")
                }
            }
        }
        if (draft != null && !pending && !published) {
            DraftStepTabs(step, selectStep)
            Box(Modifier.weight(1f)) {
                when (step) {
                    DraftStep.What -> DraftWhatHappened(draft, controller)
                    DraftStep.Where -> key(draft.ownerId, draft.clientRequestId, state.slot) {
                        val config = state.publication.configuration?.geocoding
                        val geocoding = key(config) {
                            val lookupScope = rememberCoroutineScope()
                            val lookup = remember(controller) {
                                config?.let { controller.createGeocoding(draft, state.slot, it, lookupScope) }
                            }
                            LaunchedEffect(lookup) { lookup?.loadRegions() }
                            lookup
                        }
                        LocationPicker(
                            mapMode = mapMode,
                            selection = draft.location,
                            onEditLatitude = { geocoding?.pointChanged(); controller.editLatitude(it) },
                            onEditLongitude = { geocoding?.pointChanged(); controller.editLongitude(it) },
                            onSelectPoint = { geocoding?.pointChanged(); controller.selectPoint(it) },
                            onDeviceLocation = { geocoding?.pointChanged(); controller.selectDeviceLocation(it) },
                            onConfirmPoint = controller::confirmPoint,
                            onContacts = onContacts,
                            addressLookup = { cancelDeviceLocation ->
                                if (geocoding != null) DraftAddressSearch(geocoding) { point ->
                                    cancelDeviceLocation()
                                    controller.selectAddress(point)
                                }
                            },
                        ) {
                            if (geocoding != null) DraftReverseAddress(
                                geocoding, draft.location.confirmedPoint, draft.privateLandmark,
                                lookup = { controller.lookupConfirmedAddress(geocoding) },
                                accept = { controller.acceptPrivateAddress(geocoding) },
                            )
                            DraftWhereAndWhen(draft, state.observationInFuture, controller)
                        }
                    }
                    DraftStep.Details -> DraftDetails(
                        draft = draft,
                        state = state,
                        controller = controller,
                        publicationAvailable = publicationAvailable && (ownerId == null || draft.ownerId == ownerId),
                        followUp = followUp,
                        ownerId = ownerId,
                        onLocation = { selectStep(DraftStep.Where) },
                        onContacts = onContacts,
                        onDelete = {
                            focus.clearFocus()
                            pendingDeletionId = draft.clientRequestId
                        },
                    )
                }
            }
        }
    }
    val deletionId = pendingDeletionId?.takeIf { !published && !pending && it == draft?.clientRequestId }
    if (deletionId != null) {
        Dialog(onDismissRequest = { pendingDeletionId = null }) {
            Column(
                Modifier.background(Color.White, RoundedCornerShape(16.dp))
                    .verticalScroll(rememberScrollState()).padding(20.dp),
                verticalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                BasicText(
                    stringResource(Res.string.draft_delete_confirmation),
                    style = TextStyle(color = DraftBody, fontSize = 18.sp),
                )
                ActionButton(stringResource(Res.string.draft_delete), "draft_delete_confirm") {
                    pendingDeletionId = null
                    selectStep(DraftStep.What)
                    controller.deleteDraft(deletionId, displayedSlot)
                }
                ActionButton(stringResource(Res.string.draft_cancel), "draft_delete_cancel") {
                    pendingDeletionId = null
                }
            }
        }
    }
}

@Composable
private fun ArchiveViewer(archive: Draft, deletionFailed: Boolean, onDelete: () -> Unit) {
    var open by remember { mutableStateOf(false) }
    Box(Modifier.padding(horizontal = 16.dp, vertical = 4.dp)) {
        ActionButton(stringResource(Res.string.draft_archive_view), "draft_archive_view") { open = true }
    }
    if (!open) return
    var confirming by remember { mutableStateOf(false) }
    Dialog(onDismissRequest = { open = false }) {
        Column(
            Modifier.background(Color.White, RoundedCornerShape(16.dp))
                .verticalScroll(rememberScrollState()).padding(20.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            DraftHeading(stringResource(Res.string.draft_archive_view))
            DraftText(stringResource(Res.string.draft_archive_retention))
            FrozenDetails(archive, "draft_archive_description")
            if (deletionFailed) DraftText(stringResource(Res.string.draft_archive_delete_failed))
            if (confirming) {
                DraftText(stringResource(Res.string.draft_archive_confirm))
                ActionButton(stringResource(Res.string.draft_archive_delete), "draft_archive_delete_confirm", onDelete)
            } else {
                ActionButton(stringResource(Res.string.draft_archive_delete), "draft_archive_delete") { confirming = true }
            }
            ActionButton(stringResource(Res.string.draft_cancel), "draft_archive_cancel") { open = false }
        }
    }
}

@Composable
private fun FrozenDetails(draft: Draft, descriptionTag: String) {
    DraftHeading(stringResource(draft.animalType.label))
    DraftText(stringResource(draft.situation.label))
    DraftText(stringResource(draft.urgency.label))
    for (flag in draft.observations) DraftText(stringResource(flag.label))
    DraftText(stringResource(if (draft.reporterIsNearby) Res.string.owner_nearby_yes else Res.string.owner_nearby_no))
    DraftText(localTimestamp(Instant.fromEpochMilliseconds(draft.observedAtEpochMillis)))
    DraftText(stringResource(Res.string.case_private_location, draft.location.latitudeText, draft.location.longitudeText))
    DraftField(
        Res.string.draft_description, descriptionTag, draft.description,
        minLines = 3, readOnly = true, onEdit = {},
    )
    if (draft.privateLandmark.isNotEmpty()) {
        DraftText(stringResource(Res.string.case_private_landmark, draft.privateLandmark))
    }
}

@Composable
private fun DraftStepTabs(selected: DraftStep, onSelect: (DraftStep) -> Unit) {
    BoxWithConstraints(Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 4.dp)) {
        val columns = if (maxWidth < 340.dp || LocalDensity.current.fontScale >= 1.35f) 2 else 3
        Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
            DraftStep.entries.chunked(columns).forEach { steps ->
                Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    steps.forEach { step ->
                        Box(Modifier.weight(1f)) {
                            NavigationButton(stringResource(step.title), step.tag, step == selected) { onSelect(step) }
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun DraftWhatHappened(draft: Draft, controller: DraftController) {
    Column(
        Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(20.dp).testTag("draft_what"),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        DraftChoice(
            Res.string.draft_animal_type, "draft_animal_type", draft.animalType, DraftAnimal.entries,
            DraftAnimal::label, DraftAnimal::wire, controller::editAnimalType,
        )
        DraftChoice(
            Res.string.draft_situation, "draft_situation", draft.situation, DraftSituation.entries,
            DraftSituation::label, DraftSituation::wire, controller::editSituation,
        )
        DraftChoice(
            Res.string.draft_urgency, "draft_urgency", draft.urgency, DraftUrgency.entries,
            DraftUrgency::label, DraftUrgency::wire, controller::editUrgency,
        )
        DraftHeading(stringResource(Res.string.draft_observations))
        Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
            DraftObservation.entries.forEach { observation ->
                DraftToggle(
                    stringResource(observation.label),
                    "draft_observation_${observation.wire}",
                    observation in draft.observations,
                ) { controller.editObservationFlag(observation, it) }
            }
        }
    }
}

@Composable
private fun DraftWhereAndWhen(draft: Draft, observationInFuture: Boolean, controller: DraftController) {
    DraftHeading(stringResource(Res.string.draft_observed_at))
    val observedAt = Instant.fromEpochMilliseconds(draft.observedAtEpochMillis)
    val now = displayNow(observedAt)
    BasicText(
        if (draft.observationIsDefault) stringResource(Res.string.draft_observation_default)
        else localTimestamp(observedAt, now),
        Modifier.testTag("draft_observed_at"),
        style = TextStyle(color = DraftBody, fontSize = 16.sp),
    )
    if (!draft.observationIsDefault && draft.requiresReview) {
        DraftText(stringResource(Res.string.draft_review_time))
    }
    if (!draft.observationIsDefault && now - observedAt >= 1.days) {
        DraftText(stringResource(Res.string.draft_observation_old))
    }
    ActionButton(stringResource(Res.string.draft_observed_now), "draft_observed_now") {
        controller.editObservation(Clock.System.now().toEpochMilliseconds())
    }
    ActionButton(stringResource(Res.string.draft_observed_hour), "draft_observed_hour") {
        controller.editObservation(Clock.System.now().toEpochMilliseconds() - 60 * 60 * 1000L)
    }
    ActionButton(stringResource(Res.string.draft_observed_day), "draft_observed_day") {
        controller.editObservation(Clock.System.now().toEpochMilliseconds() - 24 * 60 * 60 * 1000L)
    }
    if (observationInFuture) {
        BasicText(
            stringResource(Res.string.draft_observation_future),
            Modifier.testTag("draft_observation_error"),
            style = TextStyle(color = DraftError, fontSize = 14.sp),
        )
    }
    DraftField(
        Res.string.draft_private_landmark, "draft_private_landmark", draft.privateLandmark,
        onEdit = controller::editPrivateLandmark,
    )
}

@Composable
private fun DraftDetails(
    draft: Draft,
    state: DraftUiState,
    controller: DraftController,
    publicationAvailable: Boolean,
    followUp: CaseFollowUpController?,
    ownerId: String?,
    onLocation: () -> Unit,
    onContacts: (() -> Unit)?,
    onDelete: () -> Unit,
) {
    val focus = LocalFocusManager.current
    Column(
        Modifier.fillMaxSize().imePadding().verticalScroll(rememberScrollState()).padding(20.dp)
            .testTag("draft_details"),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        ActionButton(stringResource(Res.string.draft_delete), "draft_delete", onDelete)
        DraftField(
            Res.string.draft_description, "draft_description", draft.description, minLines = 3,
            onEdit = controller::editDescription,
        )
        DraftToggle(
            stringResource(Res.string.draft_reporter_nearby), "draft_reporter_nearby", draft.reporterIsNearby,
            controller::editReporterIsNearby,
        )
        if (draft.requiresReview) {
            BasicText(
                stringResource(Res.string.draft_review_restored),
                Modifier.testTag("draft_review_required"),
                style = TextStyle(color = DraftBody, fontSize = 14.sp),
            )
        }
        DraftText(stringResource(Res.string.draft_retention))
        if (publicationAvailable) {
            if (state.publication.configuration?.mediaUploadEnabled == true) {
                DraftText(stringResource(Res.string.draft_add_photos_after_publication))
            }
            DraftHeading(stringResource(Res.string.draft_publish_section))
            DraftText(stringResource(Res.string.draft_response_notice))
            if (!draft.location.isConfirmed) {
                DraftText(stringResource(Res.string.draft_confirm_before_publish))
            }
            if (state.observationInFuture) {
                DraftText(stringResource(Res.string.draft_observation_future))
            }
            if (!draft.location.isConfirmed || state.observationInFuture) {
                ActionButton(stringResource(Res.string.draft_location_tab), "draft_confirm_before_publish", onLocation)
            }
            val query = DuplicateQuery.from(ownerId, draft)
            val duplicatePage = if (followUp != null && query != null) {
                val suggestions by followUp.suggestions.collectAsState()
                val page = suggestions?.takeIf { it.query == query }?.page ?: CaseBrowserPage()
                DuplicateSuggestionPanel(
                    followUp, query, page, Instant.fromEpochMilliseconds(draft.observedAtEpochMillis),
                )
                page
            } else {
                null
            }
            DraftPublicationControls(draft, state.publication, controller)
            val publishLabel = if (duplicatePage?.items?.isNotEmpty() == true) {
                Res.string.case_duplicate_publish_separate
            } else {
                Res.string.draft_publish
            }
            val canPublish = state.canPublish && (followUp == null || ownerId == draft.ownerId)
            ActionButton(stringResource(publishLabel), "draft_publish", canPublish) {
                focus.clearFocus()
                controller.publishDraft()
            }
            if (onContacts != null && (state.publication.configuration?.reportsEnabled == false ||
                    state.publication.error == DraftPublicationError.OutsideCoverage)
            ) {
                ActionButton(stringResource(Res.string.help_contacts), "draft_publication_contacts", onContacts)
            }
        }
    }
}

@Composable
private fun DraftPublicationControls(draft: Draft, publication: DraftPublication, controller: DraftController) {
    val config = publication.configuration
    when {
        draft.ownerId == null -> DraftText(stringResource(Res.string.draft_sign_in_to_publish))
        publication.loadingConfiguration -> DraftText(stringResource(Res.string.draft_rules_loading))
        config?.reportsEnabled == false -> {
            if (publication.error != DraftPublicationError.ReadOnly) {
                DraftText(stringResource(Res.string.draft_service_read_only))
            }
        }
        publication.canAcceptRules && config != null -> {
            val policies = controller.policies
            if (policies.isDevelopment) {
                DraftHeading(stringResource(Res.string.draft_rules_title, config.ugcRulesVersion))
                DraftText(stringResource(Res.string.draft_rules_body))
            } else {
                var openRules by remember { mutableStateOf(false) }
                ActionButton(stringResource(Res.string.help_community_rules), "draft_community_rules") { openRules = true }
                if (openRules) PolicyDialog(policies, HelpDestination.Rules) { openRules = false }
            }
            DraftToggle(
                stringResource(Res.string.draft_rules_accept),
                "draft_ugc_consent",
                draft.ugcRulesVersion == config.ugcRulesVersion,
                controller::acceptRules,
            )
        }
        else -> DraftText(stringResource(Res.string.draft_rules_unavailable))
    }
    if (draft.ownerId != null && !publication.loadingConfiguration && !publication.canAcceptRules) {
        ActionButton(
            stringResource(Res.string.draft_rules_reload), "draft_rules_reload", controller::loadPublicationConfiguration,
        )
    }
}

@Composable
private fun DraftPublicationNotice(error: DraftPublicationError?, development: Boolean) {
    val label = when (error) {
        DraftPublicationError.Unavailable -> Res.string.draft_publish_unavailable
        DraftPublicationError.OutsideCoverage -> Res.string.draft_outside_coverage
        DraftPublicationError.Validation -> Res.string.draft_publish_validation
        DraftPublicationError.ReadOnly -> Res.string.draft_service_read_only
        DraftPublicationError.PolicyChanged -> if (development) Res.string.draft_publish_policy_changed
            else Res.string.draft_pilot_policy_changed
        DraftPublicationError.RateLimited -> Res.string.draft_publish_rate_limited
        DraftPublicationError.SessionEnded -> Res.string.draft_publish_session_ended
        DraftPublicationError.Conflict -> Res.string.draft_publish_conflict
        null -> return
    }
    val tag = if (error == DraftPublicationError.OutsideCoverage) "draft_outside_coverage" else "draft_publication_error"
    BasicText(
        stringResource(label),
        Modifier.testTag(tag).semantics { liveRegion = LiveRegionMode.Polite },
        style = TextStyle(color = DraftError, fontSize = 14.sp),
    )
}

@Composable
internal fun <T : Any> DraftChoice(
    title: StringResource,
    tag: String,
    current: T?,
    options: List<T>,
    label: (T) -> StringResource,
    key: (T) -> String,
    onChange: (T) -> Unit,
    emptyLabel: StringResource = title,
    inlineTitle: Boolean = false,
) {
    var open by remember { mutableStateOf(false) }
    val focus = LocalFocusManager.current
    Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
        val heading = stringResource(title)
        val value = stringResource(current?.let(label) ?: emptyLabel)
        if (!inlineTitle) DraftHeading(heading)
        ActionButton(if (inlineTitle) "$heading · $value" else value, tag) {
            focus.clearFocus()
            open = true
        }
    }
    if (open) {
        Dialog(onDismissRequest = { open = false }) {
            Column(
                Modifier.background(Color.White, RoundedCornerShape(16.dp)).verticalScroll(rememberScrollState())
                    .padding(16.dp),
                verticalArrangement = Arrangement.spacedBy(8.dp),
            ) {
                DraftHeading(stringResource(title))
                options.forEach { option ->
                    ActionButton(stringResource(label(option)), "${tag}_${key(option)}") {
                        open = false
                        onChange(option)
                    }
                }
                ActionButton(stringResource(Res.string.draft_cancel), "${tag}_cancel") { open = false }
            }
        }
    }
}

@Composable
internal fun DraftField(
    title: StringResource,
    tag: String,
    value: String,
    minLines: Int = 1,
    readOnly: Boolean = false,
    onEdit: (String) -> Unit,
) {
    val label = stringResource(title)
    Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
        DraftHeading(label)
        BasicTextField(
            value,
            onValueChange = onEdit,
            readOnly = readOnly,
            minLines = minLines,
            maxLines = 5,
            textStyle = TextStyle(color = DraftBody, fontSize = 17.sp),
            modifier = Modifier.fillMaxWidth().background(Color.White, RoundedCornerShape(10.dp))
                .border(1.dp, DraftInk, RoundedCornerShape(10.dp)).padding(12.dp)
                .semantics { contentDescription = label }.testTag(tag),
        )
    }
}

@Composable
private fun DraftToggle(label: String, tag: String, checked: Boolean, onChange: (Boolean) -> Unit) {
    Row(
        Modifier.fillMaxWidth().heightIn(min = 48.dp).background(Color.White, RoundedCornerShape(10.dp))
            .toggleable(value = checked, role = Role.Checkbox, onValueChange = onChange)
            .testTag(tag).padding(12.dp),
        horizontalArrangement = Arrangement.spacedBy(8.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        DraftText(if (checked) "☑" else "☐", Modifier.clearAndSetSemantics {})
        DraftText(label, Modifier.weight(1f))
    }
}

@Composable
private fun DraftHeading(text: String) {
    BasicText(
        text, Modifier.semantics { heading() },
        style = TextStyle(color = DraftInk, fontSize = 17.sp, fontWeight = FontWeight.Bold),
    )
}

@Composable
private fun DraftText(text: String, modifier: Modifier = Modifier) {
    BasicText(text, modifier, style = TextStyle(color = DraftBody, fontSize = 15.sp))
}

internal val DraftUrgency.label: StringResource
    get() = when (this) {
        DraftUrgency.Unknown -> Res.string.case_option_unknown
        DraftUrgency.Standard -> Res.string.draft_urgency_standard
        DraftUrgency.Urgent -> Res.string.draft_urgency_urgent
    }

internal val DraftObservation.label: StringResource
    get() = when (this) {
        DraftObservation.NotMoving -> Res.string.draft_observation_not_moving
        DraftObservation.CannotStand -> Res.string.draft_observation_cannot_stand
        DraftObservation.NearTraffic -> Res.string.draft_observation_near_traffic
        DraftObservation.Trapped -> Res.string.case_situation_trapped
        DraftObservation.VisibleInjury -> Res.string.draft_observation_visible_injury
        DraftObservation.Unknown -> Res.string.case_option_unknown
    }
