package dev.animalsos.spike

import android.os.Build
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.assertIsSelected
import androidx.compose.ui.test.junit4.v2.createAndroidComposeRule
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollTo
import org.junit.Assume.assumeTrue
import org.junit.Rule
import org.junit.Test

class NavigationRecreationTest {
    @get:Rule
    val compose = createAndroidComposeRule<MainActivity>()

    @Test
    fun backRestoresThePreviousDestinationAfterRecreatingContactsAndTerms() {
        // The debug host exposes the full navigation only on Android emulators.
        assumeTrue(Build.HARDWARE in setOf("ranchu", "goldfish"))
        node("app_nav_report").assertIsSelected()
        node("app_nav_nearby").performClick()
        node("case_nearby_list").assertIsDisplayed()
        node("app_nav_help").performClick()
        node("help_contacts").performScrollTo().performClick()
        node("app_contacts_back").assertIsDisplayed()

        compose.activityRule.scenario.recreate()
        node("app_contacts_back").assertIsDisplayed()
        back()
        node("help_title").performScrollTo().assertIsDisplayed()
        node("help_terms").performScrollTo().performClick()
        node("help_terms_title").assertIsDisplayed()

        compose.activityRule.scenario.recreate()
        node("help_terms_title").assertIsDisplayed()
        back()
        node("help_title").performScrollTo().assertIsDisplayed()
        back()
        node("app_nav_nearby").assertIsSelected()
        node("case_nearby_list").assertIsDisplayed()
        back()
        node("app_nav_report").assertIsSelected()
    }

    private fun node(tag: String) = compose.onNodeWithTag(tag)

    private fun back() {
        compose.activityRule.scenario.onActivity { it.onBackPressedDispatcher.onBackPressed() }
    }
}
