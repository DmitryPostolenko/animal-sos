package animalsos.report

import androidx.compose.foundation.text.BasicText
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import animalsos.location.GeoPoint
import animalsos.resources.*
import org.jetbrains.compose.resources.stringResource

@Composable
internal fun DraftAddressSearch(controller: DraftGeocoding, select: (GeoPoint) -> Unit) {
    val state by controller.state.collectAsState()
    if (state.regions.isNotEmpty()) {
        BasicText(stringResource(Res.string.draft_address_region))
        state.regions.forEachIndexed { index, region ->
            ActionButton(region.name, "draft_address_region_$index", enabled = region.id != state.region) {
                controller.selectRegion(region.id)
            }
        }
    }
    if (state.region != null) {
        BasicText(stringResource(Res.string.draft_address_online))
        DraftField(
            Res.string.draft_address_search, "draft_address_search", state.query,
            onEdit = controller::editQuery,
        )
        state.results.forEachIndexed { index, result ->
            ActionButton(result.label, "draft_address_candidate_$index") {
                controller.select(result)?.let(select)
            }
        }
    }
    if (state.unavailable || state.noResults) BasicText(
        stringResource(if (state.unavailable) Res.string.draft_address_unavailable else Res.string.draft_address_empty),
        Modifier.testTag("draft_address_status").semantics { liveRegion = LiveRegionMode.Polite },
    )
}

@Composable
internal fun DraftReverseAddress(
    controller: DraftGeocoding,
    confirmedPoint: GeoPoint?,
    manualLandmark: String,
    lookup: () -> Unit,
    accept: () -> Unit,
) {
    val state by controller.state.collectAsState()
    if (confirmedPoint == null || state.region == null) return
    BasicText(stringResource(Res.string.draft_address_reverse_online))
    ActionButton(
        stringResource(Res.string.draft_address_reverse), "draft_address_reverse",
        enabled = !state.reversePending, onClick = lookup,
    )
    if (state.reverseUnavailable) BasicText(
        stringResource(Res.string.draft_address_reverse_unavailable),
        Modifier.testTag("draft_address_reverse_status").semantics { liveRegion = LiveRegionMode.Polite },
    )
    val label = state.reverseLabel ?: return
    BasicText(label, Modifier.testTag("draft_address_private_suggestion"))
    if (manualLandmark.isBlank()) {
        ActionButton(stringResource(Res.string.draft_address_use_landmark), "draft_address_use_landmark", accept)
    }
}
