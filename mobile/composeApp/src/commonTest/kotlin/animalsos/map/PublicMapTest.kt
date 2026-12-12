package animalsos.map

import androidx.compose.ui.unit.DpOffset
import androidx.compose.ui.unit.dp
import animalsos.location.GeoPoint
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class PublicMapTest {
    @Test
    fun fieldConfigurationRejectsTheKeylessRehearsalAndOtherOrigins() {
        val field = "https://api.example.org"
        val emulator = "https://api.animalsos.test:18443"
        val style = "https://api.maptiler.com/maps/streets-v2/style.json"
        val configured = "$style?key=DEMO-test-only"
        val mode = MapPreviewMode.Configured(field, configured)
        assertFalse(mode.rehearsal)
        assertEquals(configured, mode.styleUrl)
        assertFalse("DEMO-test-only" in mode.toString())
        assertTrue(MapPreviewMode.Configured(emulator, "rehearsal").rehearsal)
        assertFailsWith<IllegalArgumentException> { MapPreviewMode.Configured(emulator, configured) }
        for (invalid in listOf(
            "", "rehearsal", "asset://demo.json", style, "$style?key=", configured.replace("https:", "http:"),
            configured.replace("api.maptiler.com", "api.maptiler.com.example.org"), "$configured&other=1",
            "$configured\napiOrigin=$emulator",
        )) {
            assertFailsWith<IllegalArgumentException> { MapPreviewMode.Configured(field, invalid) }
        }
    }

    @Test
    fun overlappingTargetsSeparateOnZoomButTheSamePublicCellAlwaysOffersEveryCase() {
        val cell = GeoPoint(1.0, 1.0)
        val adjacent = GeoPoint(1.0, 1.01)
        val remote = GeoPoint(2.0, 2.0)
        val pins = listOf(
            PublicCasePin("dog", cell), PublicCasePin("cat", cell),
            PublicCasePin("bird", adjacent), PublicCasePin("distant", remote),
        )
        val grouped = publicMarkers(pins) { point ->
            when (point) {
                cell -> DpOffset(44.dp, 44.dp)
                adjacent -> DpOffset(50.dp, 44.dp)
                else -> DpOffset(120.dp, 45.dp)
            }
        }
        assertEquals(listOf("dog", "cat", "bird"), grouped.first().ids)
        assertEquals(cell, grouped.first().point)
        assertEquals(listOf("distant"), grouped.last().ids)
        assertEquals(2, grouped.size)
        val zoomed = publicMarkers(pins) { point ->
            when (point) {
                cell -> DpOffset(44.dp, 44.dp)
                adjacent -> DpOffset(92.dp, 44.dp)
                else -> null
            }
        }
        assertEquals(listOf(listOf("dog", "cat"), listOf("bird")), zoomed.map { it.ids })
        assertEquals(listOf(cell, adjacent), zoomed.map { it.point })
    }
}
