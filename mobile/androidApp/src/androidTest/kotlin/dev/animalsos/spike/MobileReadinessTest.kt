package dev.animalsos.spike

import androidx.activity.compose.setContent
import androidx.compose.runtime.SideEffect
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.SemanticsProperties
import androidx.compose.ui.test.DeviceConfigurationOverride
import androidx.compose.ui.test.FontScale
import androidx.compose.ui.test.SemanticsMatcher
import androidx.compose.ui.test.assert
import androidx.compose.ui.test.assertHasClickAction
import androidx.compose.ui.test.assertHeightIsAtLeast
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.hasTestTag
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.junit4.v2.createAndroidComposeRule
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollTo
import androidx.compose.ui.unit.dp
import androidx.test.platform.app.InstrumentationRegistry
import animalsos.App
import animalsos.map.MapPreviewMode
import org.junit.Assert.assertEquals
import org.junit.Assume.assumeTrue
import org.junit.Rule
import org.junit.Test

class MobileReadinessTest {
    @get:Rule
    val compose = createAndroidComposeRule<MainActivity>()

    @Test
    fun guestCanUseHelpDirectoryAndReportingAtLargeText() {
        val args = InstrumentationRegistry.getArguments()
        assumeTrue(
            "Run with readinessLocalProbe=true on the dedicated emulator.",
            args.getString("readinessLocalProbe") == "true",
        )
        var appliedFontScale = 0f
        compose.activityRule.scenario.onActivity { activity ->
            val app = activity.application as AnimalSosApplication
            activity.setContent {
                DeviceConfigurationOverride(DeviceConfigurationOverride.FontScale(2f)) {
                    val fontScale = LocalDensity.current.fontScale
                    SideEffect { appliedFontScale = fontScale }
                    App(app.appController, mapMode = MapPreviewMode.StyleFailure)
                }
            }
        }
        compose.runOnIdle { assertEquals(2f, appliedFontScale, 0.01f) }
        await("auth_account_action")
        val profile = hasTestTag("auth_account_action") and (hasText("Profile") or hasText("Профил"))
        if (compose.onAllNodes(profile).fetchSemanticsNodes().isNotEmpty()) {
            tap("auth_account_action")
            tap("auth_sign_out", scroll = true)
            compose.waitUntil(20_000L) { compose.onAllNodes(profile).fetchSemanticsNodes().isEmpty() }
        }

        tap("app_nav_help")
        visible("help_title")
        visible("help_demo_notice")
        tap("help_terms", scroll = true)
        visible("help_terms_title")
        visible("help_policy_unavailable")
        tap("help_back", scroll = true)
        tap("help_privacy", scroll = true)
        visible("help_privacy_title")
        visible("help_policy_unavailable")
        tap("help_back", scroll = true)
        tap("help_onboarding", scroll = true)
        visible("help_onboarding_title")
        tap("help_onboarding_done")

        tap("help_contacts", scroll = true)
        await("case_regional_contacts")
        val offlineProbe = args.getString("readinessOfflineProbe") == "true"
        val directoryAction = if (offlineProbe) "case_regions_retry" else "case_regions_refresh"
        await(directoryAction)
        if (offlineProbe) visible("case_regions_error")
        tap(directoryAction, scroll = true)
        await(directoryAction)

        tap("app_nav_mine")
        await("case_mine_list")
        val signInRequired = hasText("Sign in to view your reports.") or
            hasText("Влезте в профила си, за да видите своите сигнали.")
        compose.onNode(signInRequired).performScrollTo().assertIsDisplayed()
        node("app_nav_inbox").assertDoesNotExist()

        tap("app_nav_report")
        await("draft_saved")
        tap("draft_location_tab")
        tap("use_location", scroll = true)
        visible("location_unavailable")
        compose.onNode(hasText("Checkout") or hasText("Плащане")).assertDoesNotExist()
    }

    private fun node(tag: String) = compose.onNodeWithTag(tag)

    private fun await(tag: String) {
        compose.waitUntil(timeoutMillis = 20_000L) {
            compose.onAllNodes(hasTestTag(tag)).fetchSemanticsNodes().isNotEmpty()
        }
    }

    private fun visible(tag: String) {
        await(tag)
        node(tag).performScrollTo().assertIsDisplayed()
    }

    private fun tap(tag: String, scroll: Boolean = false) {
        val button = node(tag)
        if (scroll) button.performScrollTo()
        val buttonRole = SemanticsMatcher.expectValue(SemanticsProperties.Role, Role.Button)
        val tabRole = SemanticsMatcher.expectValue(SemanticsProperties.Role, Role.Tab)
        button.assertIsDisplayed()
            .assertHasClickAction()
            .assert(buttonRole or tabRole)
            .assertHeightIsAtLeast(48.dp)
            .performClick()
    }
}
