package dev.animalsos.spike

import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.semantics.SemanticsProperties
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.assertTextEquals
import androidx.compose.ui.test.click
import androidx.compose.ui.test.hasTestTag
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.junit4.v2.createAndroidComposeRule
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performImeAction
import androidx.compose.ui.test.performScrollTo
import androidx.compose.ui.test.performTextReplacement
import androidx.compose.ui.test.performTouchInput
import androidx.compose.ui.test.swipe
import kotlin.math.abs
import org.junit.Before
import org.junit.Rule
import org.junit.Test

class LocationPickerTest {
    @get:Rule
    val compose = createAndroidComposeRule<MainActivity>()

    @Before
    fun startWithEmptyDraft() {
        awaitSaved()
        node("draft_details_tab").performClick()
        tapButton("draft_delete")
        node("draft_delete_confirm").performClick()
        awaitSaved()
        node("draft_location_tab").performClick()
    }

    @Test
    fun unavailableGpsAllowsManualConfirmationAndEditingClearsIt() {
        tapButton("use_location")
        node("location_unavailable").performScrollTo().assertIsDisplayed()

        edit("latitude_input", "-12,5")
        edit("longitude_input", "130.25")
        node("location_confirmed").assertDoesNotExist()
        tapButton("confirm_location")
        node("location_confirmed").performScrollTo().assertIsDisplayed()

        edit("latitude_input", "91")
        node("location_confirmed").assertDoesNotExist()
        tapButton("confirm_location")
        node("coordinate_error").performScrollTo().assertIsDisplayed()
        node("location_confirmed").assertDoesNotExist()
    }

    @Test
    fun failedMapStyleLeavesManualFormUsable() {
        compose.activityRule.scenario.onActivity { activity ->
            activity.intent.putExtra("simulate_map_failure", true)
        }
        compose.activityRule.scenario.recreate()
        awaitSaved()
        node("draft_location_tab").performClick()

        awaitMapStatus("Map unavailable.", "Картата не е достъпна.")
        edit("latitude_input", "-12")
        edit("longitude_input", "125")
        tapButton("confirm_location")
        node("location_confirmed").performScrollTo().assertIsDisplayed()
    }

    @Test
    fun demoMapTapSelectsPointAndPanningAllowsNewSelection() {
        awaitMapStatus("Tap the map to place a pin", "Докоснете картата")
        val map = node("animal_map")
        map.performScrollTo().performTouchInput { click(center) }

        compose.waitUntil(timeoutMillis = MAP_TIMEOUT_MS) {
            coordinate("latitude_input") != null && coordinate("longitude_input") != null
        }
        val initialLongitude = checkNotNull(coordinate("longitude_input"))
        node("location_confirmed").assertDoesNotExist()
        tapButton("confirm_location")
        node("location_confirmed").performScrollTo().assertIsDisplayed()

        map.performScrollTo().performTouchInput {
            swipe(
                start = Offset(width * 0.75f, center.y),
                end = Offset(width * 0.25f, center.y),
                durationMillis = 900,
            )
        }
        map.performTouchInput { click(center) }

        compose.waitUntil(timeoutMillis = MAP_TIMEOUT_MS) {
            val longitude = coordinate("longitude_input")
            longitude != null && abs(longitude - initialLongitude) > 0.0001
        }
        node("location_confirmed").assertDoesNotExist()
    }

    @Test
    fun recreationRestoresDraftAndConfirmedPoint() {
        edit("latitude_input", "-12.5")
        edit("longitude_input", "130.25")
        tapButton("confirm_location")
        awaitSaved()
        compose.activityRule.scenario.recreate()
        awaitSaved()
        node("draft_location_tab").performClick()
        node("latitude_input").performScrollTo().assertTextEquals("-12.5")
        node("longitude_input").performScrollTo().assertTextEquals("130.25")
        node("location_confirmed").performScrollTo().assertIsDisplayed()
        awaitMapStatus("Tap the map to place a pin", "Докоснете картата")
        node("animal_map").performScrollTo().performTouchInput { click(center) }
        compose.waitUntil(timeoutMillis = MAP_TIMEOUT_MS) {
            val lat = coordinate("latitude_input")
            val lon = coordinate("longitude_input")
            lat != null && lon != null && abs(lat + 12.5) < 0.0001 && abs(lon - 130.25) < 0.0001
        }
    }

    @Test
    fun savedFieldsSurviveScreenChangesAndRecreation() {
        edit("latitude_input", "-12.5")
        edit("longitude_input", "130.25")
        tapButton("confirm_location")
        tapButton("draft_observed_hour")
        val observed = node("draft_observed_at").fetchSemanticsNode().config[SemanticsProperties.Text].single().text
        node("draft_details_tab").performClick()
        node("draft_description").performScrollTo().performTextReplacement("DEMO restart draft")
        awaitSaved()
        node("draft_location_tab").performClick()
        node("latitude_input").performScrollTo().assertTextEquals("-12.5")
        compose.activityRule.scenario.recreate()
        awaitSaved()
        node("draft_details_tab").performClick()
        node("draft_description").performScrollTo().assertTextEquals("DEMO restart draft")
        node("draft_location_tab").performClick()
        node("draft_observed_at").performScrollTo().assertTextEquals(observed)
    }

    private fun awaitSaved() {
        compose.waitUntil(timeoutMillis = MAP_TIMEOUT_MS) {
            compose.onAllNodes(hasTestTag("draft_saved")).fetchSemanticsNodes().isNotEmpty()
        }
    }

    private fun node(tag: String) = compose.onNodeWithTag(tag)

    private fun tapButton(tag: String) {
        node(tag).performScrollTo().performClick()
    }

    private fun edit(tag: String, value: String) {
        val field = node(tag).performScrollTo()
        field.performTextReplacement(value)
        field.performImeAction()
    }

    private fun coordinate(tag: String): Double? =
        node(tag).fetchSemanticsNode().config[SemanticsProperties.EditableText].text.toDoubleOrNull()

    private fun awaitMapStatus(english: String, bulgarian: String) {
        val message = hasText(english, substring = true) or hasText(bulgarian, substring = true)
        compose.waitUntil(timeoutMillis = MAP_TIMEOUT_MS) {
            compose.onAllNodes(hasTestTag("map_status") and message).fetchSemanticsNodes().isNotEmpty()
        }
        node("map_status").performScrollTo().assertIsDisplayed()
    }

    private companion object {
        const val MAP_TIMEOUT_MS = 10_000L
    }
}
