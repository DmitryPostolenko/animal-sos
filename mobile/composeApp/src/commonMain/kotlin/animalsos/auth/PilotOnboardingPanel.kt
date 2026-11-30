package animalsos.auth

import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import animalsos.cases.CaseBrowserController
import animalsos.report.ActionButton
import animalsos.responder.AreaFields
import animalsos.responder.RegionSelector
import animalsos.responder.ResponderArea
import animalsos.responder.ResponderAvailability
import animalsos.responder.Toggle
import animalsos.resources.*
import org.jetbrains.compose.resources.stringResource

@Composable
internal fun PilotOnboardingPanel(
    state: AuthUiState,
    caseBrowser: CaseBrowserController,
    onSave: (PilotOnboarding) -> Unit,
) {
    val profile = state.profile ?: return
    val regions by caseBrowser.regions.collectAsState()
    var intent by remember(profile.id, profile.usageIntent) { mutableStateOf(profile.usageIntent) }
    var regionId by remember(profile.id) { mutableStateOf<String?>(null) }
    var area by remember(profile.id) { mutableStateOf<ResponderArea?>(null) }
    var available by remember(profile.id) { mutableStateOf(true) }

    UsageIntent.entries.forEach { choice ->
        val label = when (choice) {
            UsageIntent.RequestHelp -> Res.string.auth_pilot_request_help
            UsageIntent.OfferHelp -> Res.string.auth_pilot_offer_help
            UsageIntent.Both -> Res.string.auth_pilot_both
        }
        ActionButton(stringResource(label), "auth_pilot_${choice.wire}", !state.busy && intent != choice) { intent = choice }
    }

    val offersHelp = intent != null && intent != UsageIntent.RequestHelp
    val needsArea = offersHelp && profile.hasResponderProfile == false
    if (needsArea) {
        LaunchedEffect(caseBrowser) {
            if (!regions.loaded) caseBrowser.loadRegions()
        }
        RegionSelector(
            regions, regions.items.firstOrNull { it.id == regionId && it.enabled }, !state.busy,
            caseBrowser::loadRegions, onSelect = { regionId = it.id },
        )
        AreaFields(initial = area, editable = !state.busy, onChange = { area = it })
    }

    val setAvailability = needsArea || (offersHelp && profile.usageIntent == UsageIntent.RequestHelp)
    if (setAvailability) {
        Toggle(stringResource(Res.string.responder_available), "auth_pilot_available", available, !state.busy) {
            available = it
        }
    }
    val selected = intent
    val center = area
    val region = regions.items.firstOrNull { it.id == regionId && it.enabled }
    ActionButton(
        stringResource(Res.string.auth_pilot_save), "auth_pilot_save",
        !state.busy && selected != null && (!needsArea || (region != null && center != null)),
    ) {
        if (selected != null) {
            onSave(PilotOnboarding(
                intent = selected,
                regionId = region?.id.takeIf { needsArea },
                area = center.takeIf { needsArea },
                availability = if (setAvailability) {
                    if (available) ResponderAvailability.Available else ResponderAvailability.Paused
                } else {
                    null
                },
            ))
        }
    }
}
