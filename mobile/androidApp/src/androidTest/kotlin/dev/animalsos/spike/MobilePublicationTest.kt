package dev.animalsos.spike

import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.assertTextEquals
import androidx.compose.ui.test.hasTestTag
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.isEnabled
import androidx.compose.ui.test.junit4.v2.createAndroidComposeRule
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollTo
import androidx.compose.ui.test.performTextReplacement
import androidx.test.platform.app.InstrumentationRegistry
import java.util.UUID
import org.junit.Assume.assumeTrue
import org.junit.Rule
import org.junit.Test

class MobilePublicationTest {
    @get:Rule
    val compose = createAndroidComposeRule<MainActivity>()

    @Test
    fun savesOutsideCoverageAndWaitsForLostReceipt() {
        assumeLocalProbe()
        compose.activityRule.scenario.onActivity { activity ->
            activity.intent.putExtra("simulate_map_failure", true)
        }
        compose.activityRule.scenario.recreate()
        waitFor("draft_saved")
        node("draft_what_tab").performClick()
        select("draft_animal_type", "dog")
        select("draft_situation", "injured")
        node("draft_location_tab").performClick()
        waitForMapFailure("map_status")
        node("draft_location_contacts").performScrollTo().assertIsDisplayed()
        setPoint("1", "0.005")
        node("draft_details_tab").performClick()
        setDescription()
        waitFor("draft_saved")
        signIn()
        node("draft_description").performScrollTo().assertTextEquals(Description)
        node("draft_location_tab").performClick()
        setPoint("1", "0.005")
        node("draft_details_tab").performClick()
        approveAndPublish()
        waitFor("draft_outside_coverage")
        node("draft_description").performScrollTo().assertTextEquals(Description)
        node("owner_case_confirmation").assertDoesNotExist()

        node("draft_location_tab").performClick()
        setPoint("0.005", "0.005")
        node("draft_details_tab").performClick()
        approveAndPublish()
        waitFor("draft_retry_needed")
        node("owner_case_confirmation").assertDoesNotExist()
    }

    @Test
    fun recoversTheCommittedCaseAfterProcessRestart() {
        assumeLocalProbe()
        waitFor("draft_saved")
        node("draft_details_tab").performClick()
        waitFor("draft_retry_needed")
        node("draft_description").performScrollTo().assertTextEquals(Description)
        node("draft_publish").performScrollTo().performClick()
        waitFor("owner_case_confirmation")
        node("owner_case_detail").assertIsDisplayed()
        node("app_nav_mine").performClick()
        waitFor("case_mine_list")
        node("app_nav_nearby").performClick()
        waitFor("case_nearby_list")
        node("case_regional_contacts_toggle").performScrollTo().performClick()
        waitFor("case_regional_contacts")
    }

    private fun setPoint(lat: String, lon: String) {
        node("latitude_input").performScrollTo().performTextReplacement(lat)
        node("longitude_input").performScrollTo().performTextReplacement(lon)
        node("confirm_location").performScrollTo().performClick()
        node("location_confirmed").performScrollTo().assertIsDisplayed()
        waitFor("draft_saved")
    }

    private fun setDescription() {
        node("draft_description").performScrollTo().performTextReplacement(Description)
        node("draft_description").performScrollTo().assertTextEquals(Description)
    }

    private fun select(tag: String, value: String) {
        node(tag).performScrollTo().performClick()
        node("${tag}_$value").performClick()
    }

    private fun signIn() {
        val address = "demo-publication-android-${UUID.randomUUID()}@example.invalid"
        val port = InstrumentationRegistry.getArguments().getString("authMailpitPort")?.toInt() ?: 18025
        node("auth_account_action").performClick()
        node("auth_email").performTextReplacement(address)
        node("auth_send_code").performScrollTo().performClick()
        waitFor("auth_code")
        node("auth_code").performScrollTo().performTextReplacement(localMailpitCode(address, port))
        node("auth_accept_documents").performScrollTo().performClick()
        node("auth_verify").performScrollTo().performClick()
        waitFor("auth_pilot_request_help")
        node("auth_pilot_request_help").performScrollTo().performClick()
        node("auth_pilot_save").performScrollTo().performClick()
        waitFor("draft_ugc_consent")
        waitFor("draft_saved")
    }

    private fun approveAndPublish() {
        waitFor("draft_ugc_consent")
        val ready = hasTestTag("draft_publish") and isEnabled()
        if (compose.onAllNodes(ready).fetchSemanticsNodes().isEmpty()) {
            node("draft_ugc_consent").performScrollTo().performClick()
        }
        compose.waitUntil(timeoutMillis = Timeout) {
            compose.onAllNodes(ready).fetchSemanticsNodes().isNotEmpty()
        }
        node("draft_publish").performScrollTo().performClick()
    }

    private fun waitForMapFailure(tag: String) = compose.waitUntil(timeoutMillis = Timeout) {
        val unavailable = hasText("Map unavailable.", substring = true) or
            hasText("Картата не е достъпна.", substring = true)
        compose.onAllNodes(hasTestTag(tag) and unavailable).fetchSemanticsNodes().isNotEmpty()
    }

    private fun waitFor(tag: String) = compose.waitUntil(timeoutMillis = Timeout) {
        compose.onAllNodes(hasTestTag(tag)).fetchSemanticsNodes().isNotEmpty()
    }

    private fun assumeLocalProbe() {
        assumeTrue(InstrumentationRegistry.getArguments().getString("publicationLocalProbe") == "true")
    }

    private fun node(tag: String) = compose.onNodeWithTag(tag)

    private companion object {
        const val Description = "DEMO mobile publication Android"
        const val Timeout = 30_000L
    }
}
