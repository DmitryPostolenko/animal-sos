package dev.animalsos.spike

import android.content.pm.ApplicationInfo
import android.os.Build
import androidx.compose.ui.semantics.SemanticsProperties
import androidx.compose.ui.test.SemanticsMatcher
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.click
import androidx.compose.ui.test.hasAnyAncestor
import androidx.compose.ui.test.hasContentDescription
import androidx.compose.ui.test.hasTestTag
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.isEnabled
import androidx.compose.ui.test.junit4.v2.createAndroidComposeRule
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollTo
import androidx.compose.ui.test.performScrollToNode
import androidx.compose.ui.test.performTouchInput
import androidx.test.platform.app.InstrumentationRegistry
import org.junit.Assume.assumeTrue
import org.junit.Rule
import org.junit.Test

class NearbyFiltersTest {
    @get:Rule
    val compose = createAndroidComposeRule<MainActivity>()

    // Matches the three synthetic records in backend/tests/android-nearby.sql.
    private val dog = "00000000-0000-4000-8000-000000004901"
    private val cat = "00000000-0000-4000-8000-000000004902"
    private val distantDog = "00000000-0000-4000-8000-000000004903"
    private val list get() = compose.onNodeWithTag("case_nearby_list")

    @Test
    fun keepsTheSamePublicCasesOnTheMapAndInTheList() {
        assumeTrue(InstrumentationRegistry.getArguments().getString("pilotNearbyFilters") == "true")
        check(compose.activity.applicationInfo.flags and ApplicationInfo.FLAG_DEBUGGABLE != 0)
        check(Build.HARDWARE in setOf("ranchu", "goldfish"))
        compose.onNodeWithTag("app_nav_nearby").performClick()
        expectCases(dog, cat, distantDog)
        scrollTo("case_nearby_map")
        await(hasTestTag("case_search_area") and isEnabled())
        tap("case_search_area")
        expectCases(dog, cat)

        tapPin(2)
        scrollTo("case_cluster_$dog")
        compose.onNodeWithTag("case_cluster_$dog").assertIsDisplayed()
        tap("case_cluster_$cat")
        expectDetail("DEMO area 2")

        tap("case_filters")
        tap("case_filter_animal")
        compose.onNodeWithTag("case_filter_animal_dog").performScrollTo().performClick()
        expectCases(dog)
        tapPin(1)
        expectDetail("DEMO area 1")

        tap("case_clear_filters")
        expectCases(dog, cat)
        tapPin(2)
        tap("case_cluster_close")
        tap("case_clear_area")
        expectCases(dog, cat, distantDog)
    }

    private fun expectCases(vararg expected: String) {
        // The lazy list knows the keys of off-screen rows too.
        compose.waitUntil(20_000L) {
            val index = list.fetchSemanticsNode().config[SemanticsProperties.IndexForKey]
            compose.runOnIdle {
                listOf(dog, cat, distantDog).filter { index(it) >= 0 } == expected.toList()
            }
        }
        for (id in expected) scrollTo("case_card_$id")
    }

    private fun tapPin(count: Int) {
        scrollTo("case_nearby_map")
        val marker = hasContentDescription("Cases at this pin · $count") or
            hasContentDescription("Случаи при този маркер · $count")
        await(marker)
        compose.onNode(marker).assertIsDisplayed().performTouchInput { click(center) }
    }

    private fun expectDetail(area: String) {
        scrollTo("case_public_detail")
        await(hasText(area) and hasAnyAncestor(hasTestTag("case_public_detail")))
    }

    private fun await(matcher: SemanticsMatcher) {
        compose.waitUntil(20_000L) { compose.onAllNodes(matcher).fetchSemanticsNodes().size == 1 }
    }

    private fun scrollTo(tag: String) {
        list.performScrollToNode(hasTestTag(tag))
        compose.onNodeWithTag(tag).performScrollTo()
    }

    private fun tap(tag: String) {
        scrollTo(tag)
        compose.onNodeWithTag(tag).performClick()
    }
}
