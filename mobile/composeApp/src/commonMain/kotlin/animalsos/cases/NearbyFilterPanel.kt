package animalsos.cases

import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import animalsos.drafts.DraftAnimal
import animalsos.drafts.DraftSituation
import animalsos.report.ActionButton
import animalsos.report.DraftChoice
import animalsos.resources.*
import org.jetbrains.compose.resources.StringResource
import org.jetbrains.compose.resources.stringResource

@Composable
internal fun NearbyFilterPanel(filters: NearbyFilters, onChange: (NearbyFilters) -> Unit) {
    var expanded by remember { mutableStateOf(false) }
    val title = if (expanded) Res.string.nearby_hide_filters else Res.string.nearby_filters
    ActionButton(stringResource(title), "case_filters") { expanded = !expanded }
    if (expanded) {
        FilterChoice(
            Res.string.draft_animal_type, "case_filter_animal", filters.animal, DraftAnimal.entries,
            DraftAnimal::label, DraftAnimal::wire,
        ) { onChange(filters.copy(animal = it)) }
        FilterChoice(
            Res.string.nearby_status, "case_filter_status", filters.status, publicStatuses,
            CaseStatus::label, CaseStatus::wire,
        ) { onChange(filters.copy(status = it)) }
        FilterChoice(
            Res.string.nearby_situation, "case_filter_situation", filters.situation, DraftSituation.entries,
            DraftSituation::label, DraftSituation::wire,
        ) { onChange(filters.copy(situation = it)) }
    } else if (!filters.empty) {
        val labels = listOfNotNull(filters.animal?.label, filters.status?.label, filters.situation?.label)
        BrowserText(labels.map { stringResource(it) }.joinToString(" · "))
    }
    if (!filters.empty) {
        ActionButton(stringResource(Res.string.nearby_clear_filters), "case_clear_filters") { onChange(NearbyFilters()) }
    }
}

private data class Option<T>(val value: T?)

@Composable
private fun <T : Any> FilterChoice(
    title: StringResource, tag: String, value: T?, options: List<T>,
    label: (T) -> StringResource, key: (T) -> String, onChange: (T?) -> Unit,
) {
    DraftChoice(
        title, tag, Option(value), listOf(Option<T>(null)) + options.map { Option(it) },
        label = { it.value?.let(label) ?: Res.string.nearby_any },
        key = { it.value?.let(key) ?: "any" },
        onChange = { onChange(it.value) },
        inlineTitle = true,
    )
}
