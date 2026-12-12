package dev.animalsos.spike

import androidx.activity.compose.setContent
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.test.click
import androidx.compose.ui.test.hasContentDescription
import androidx.compose.ui.test.junit4.v2.createAndroidComposeRule
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performTouchInput
import androidx.test.platform.app.InstrumentationRegistry
import animalsos.location.GeoPoint
import animalsos.map.AnimalMap
import animalsos.map.MapPreviewMode
import animalsos.map.MapStatus
import animalsos.map.PublicCasePin
import org.junit.Assert.assertEquals
import org.junit.Assume.assumeTrue
import org.junit.Rule
import org.junit.Test

class PublicMapTest {
    @get:Rule
    val compose = createAndroidComposeRule<MainActivity>()

    @Test
    fun controlledStyleOffersBothCoincidentCasesAndTheSeparateMarker() {
        assumeTrue(InstrumentationRegistry.getArguments().getString("pilotPublicMapProbe") == "true")
        val mode = MapPreviewMode.Configured("https://api.animalsos.test:18443", "rehearsal")
        val centerPoint = GeoPoint(42.70, 23.32)
        val pins = listOf(
            PublicCasePin("demo-dog", centerPoint),
            PublicCasePin("demo-cat", centerPoint),
            PublicCasePin("demo-bird", GeoPoint(42.70, 23.34)),
        )
        var selected = emptyList<String>()
        var status = MapStatus.Loading
        compose.activityRule.scenario.onActivity { activity ->
            activity.setContent {
                AnimalMap(
                    point = null, mode = mode, recenterPoint = centerPoint, publicPins = pins,
                    onPublicPinsSelected = { selected = it }, onStatusChanged = { status = it },
                    modifier = Modifier.testTag("controlled_map"),
                )
            }
        }
        val cluster = hasContentDescription("Cases at this pin · 2") or hasContentDescription("Случаи при този маркер · 2")
        val single = hasContentDescription("Cases at this pin · 1") or hasContentDescription("Случаи при този маркер · 1")
        compose.waitUntil(20_000L) {
            compose.onAllNodes(cluster).fetchSemanticsNodes().size == 1 &&
                compose.onAllNodes(single).fetchSemanticsNodes().size == 1
        }
        compose.runOnIdle { assertEquals(MapStatus.Ready, status) }
        compose.onNodeWithTag("controlled_map").performTouchInput { click(center) }
        compose.runOnIdle { assertEquals(listOf("demo-dog", "demo-cat"), selected) }
        compose.onNode(single).performClick()
        compose.runOnIdle { assertEquals(listOf("demo-bird"), selected) }
    }
}
