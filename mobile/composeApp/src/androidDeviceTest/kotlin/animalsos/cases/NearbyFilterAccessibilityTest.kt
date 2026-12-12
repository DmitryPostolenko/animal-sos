package animalsos.cases

import androidx.activity.ComponentActivity
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.SemanticsActions
import androidx.compose.ui.semantics.SemanticsProperties
import androidx.compose.ui.test.DeviceConfigurationOverride
import androidx.compose.ui.test.FontScale
import androidx.compose.ui.test.Locales
import androidx.compose.ui.test.SemanticsMatcher
import androidx.compose.ui.test.assert
import androidx.compose.ui.test.assertHasClickAction
import androidx.compose.ui.test.assertHeightIsAtLeast
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.assertIsEnabled
import androidx.compose.ui.test.assertTextEquals
import androidx.compose.ui.test.assertWidthIsAtLeast
import androidx.compose.ui.test.junit4.v2.createAndroidComposeRule
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollTo
import androidx.compose.ui.test.performSemanticsAction
import androidx.compose.ui.text.TextLayoutResult
import androidx.compose.ui.text.intl.LocaleList
import androidx.compose.ui.unit.dp
import animalsos.drafts.DraftAnimal
import animalsos.drafts.DraftSituation
import org.junit.Rule
import org.junit.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class NearbyFilterAccessibilityTest {
    @get:Rule
    val compose = createAndroidComposeRule<ComponentActivity>()

    @Test
    fun englishAtDoubleSize() = exercise(
        "en-US", "Any", "Clear case filters",
        listOf(
            Choice("animal", "Animal type", "wild_mammal", "Wild mammal"),
            Choice("status", "Status", "in_progress", "In progress"),
            Choice("situation", "Situation", "road_accident", "Road accident"),
        ),
    )

    @Test
    fun bulgarianAtDoubleSize() = exercise(
        "bg-BG", "Всички", "Изчистване на филтрите за случаи",
        listOf(
            Choice("animal", "Вид животно", "wild_mammal", "Див бозайник"),
            Choice("status", "Статус", "in_progress", "В процес на работа"),
            Choice("situation", "Ситуация", "road_accident", "Пътнотранспортно произшествие"),
        ),
    )

    private data class Choice(val key: String, val title: String, val wire: String, val value: String) {
        val tag get() = "case_filter_$key"
    }

    private fun exercise(language: String, any: String, clear: String, choices: List<Choice>) {
        val original = android.os.LocaleList.getDefault()
        try {
            android.os.LocaleList.setDefault(android.os.LocaleList.forLanguageTags(language))
            var filters by mutableStateOf(NearbyFilters())
            compose.setContent {
                DeviceConfigurationOverride(DeviceConfigurationOverride.Locales(LocaleList(language))) {
                    DeviceConfigurationOverride(DeviceConfigurationOverride.FontScale(2f)) {
                        Column(
                            Modifier.width(320.dp).verticalScroll(rememberScrollState()),
                            verticalArrangement = Arrangement.spacedBy(8.dp),
                        ) {
                            NearbyFilterPanel(filters) { filters = it }
                        }
                    }
                }
            }
            compose.onNodeWithTag("case_filters").performClick()
            for (choice in choices) {
                button(choice.tag, "${choice.title} · $any").performClick()
                button("${choice.tag}_${choice.wire}", choice.value).performClick()
                button(choice.tag, "${choice.title} · ${choice.value}")
            }
            compose.runOnIdle {
                assertEquals(
                    NearbyFilters(DraftAnimal.WildMammal, CaseStatus.InProgress, DraftSituation.RoadAccident),
                    filters,
                )
            }
            button("case_clear_filters", clear).performClick()
            compose.runOnIdle { assertTrue(filters.empty) }
            compose.onNodeWithTag("case_clear_filters").assertDoesNotExist()
            for (choice in choices) button(choice.tag, "${choice.title} · $any")
        } finally {
            android.os.LocaleList.setDefault(original)
        }
    }

    private fun button(tag: String, label: String) = compose.onNodeWithTag(tag)
        .performScrollTo().assertIsDisplayed().assertIsEnabled().assertHasClickAction()
        .assert(SemanticsMatcher.expectValue(SemanticsProperties.Role, Role.Button))
        .assertHeightIsAtLeast(48.dp).assertWidthIsAtLeast(48.dp).assertTextEquals(label)
        .also {
            compose.onNodeWithText(label, useUnmergedTree = true)
                .performSemanticsAction(SemanticsActions.GetTextLayoutResult) { read ->
                    val results = mutableListOf<TextLayoutResult>()
                    assertTrue(read(results))
                    assertFalse(results.single().hasVisualOverflow, "Overflow in $tag")
                }
        }
}
