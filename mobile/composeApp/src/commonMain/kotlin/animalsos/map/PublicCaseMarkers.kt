package animalsos.map

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.text.BasicText
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.runtime.snapshotFlow
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.LinkAnnotation
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.withLink
import androidx.compose.ui.unit.DpOffset
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import animalsos.location.GeoPoint
import animalsos.resources.*
import kotlinx.coroutines.flow.filterNotNull
import org.jetbrains.compose.resources.stringResource
import org.maplibre.compose.map.MapState
import org.maplibre.compose.overlay.MapOverlayScope
import org.maplibre.spatialk.geojson.Position
import kotlin.math.abs

internal data class PublicMarker(val point: GeoPoint, val ids: List<String>)

// Group overlapping tap targets on the current screen, retaining a real public point as the anchor.
internal fun publicMarkers(pins: List<PublicCasePin>, project: (GeoPoint) -> DpOffset?): List<PublicMarker> {
    val groups = mutableMapOf<DpOffset, MutableList<PublicCasePin>>()
    for (pin in pins) {
        val position = project(pin.approximatePoint) ?: continue
        val anchor = groups.keys.firstOrNull {
            abs((it.x - position.x).value) < 48 && abs((it.y - position.y).value) < 48
        } ?: position
        groups.getOrPut(anchor) { mutableListOf() }.add(pin)
    }
    return groups.values.map { group -> PublicMarker(group.first().approximatePoint, group.map { it.caseId }) }
}

@Composable
internal fun MapOverlayScope.PublicCaseMarkers(
    state: MapState,
    pins: List<PublicCasePin>,
    onSelect: (List<String>) -> Unit,
) {
    var markers by remember(state, pins) { mutableStateOf(emptyList<PublicMarker>()) }
    // The overlay tracks camera motion. Regroup after it settles, without projecting every case on every frame.
    LaunchedEffect(state, pins) {
        snapshotFlow { if (state.isCameraMoving) null else state.viewport }.filterNotNull().collect { view ->
            markers = publicMarkers(pins) { point ->
                state.screenLocationFromPosition(Position(point.lon, point.lat))?.takeIf {
                    it.x in 0.dp..view.size.width && it.y in 0.dp..view.size.height
                }
            }
        }
    }
    for (marker in markers) {
        val count = marker.ids.size
        val label = stringResource(Res.string.nearby_marker_count, count)
        Box(
            Modifier.placedAt(Position(marker.point.lon, marker.point.lat))
                .size(48.dp).semantics { contentDescription = label }
                .clickable(role = Role.Button) { onSelect(marker.ids) }
                .padding(if (count > 1) 4.dp else 13.dp)
                .background(Color(0xFF1D5D6F), CircleShape).border(2.dp, Color.White, CircleShape),
            contentAlignment = Alignment.Center,
        ) {
            if (count > 1) BasicText(count.toString(), style = TextStyle(color = Color.White, fontSize = 14.sp))
        }
    }
}

@Composable
internal fun MapCredits() {
    val contributors = stringResource(Res.string.nearby_osm_credit)
    BasicText(
        buildAnnotatedString {
            withLink(LinkAnnotation.Url("https://www.maptiler.com/copyright/")) { append("© MapTiler") }
            append(" · ")
            withLink(LinkAnnotation.Url("https://www.openstreetmap.org/copyright")) { append(contributors) }
        },
        Modifier.testTag("map_credits"),
        style = TextStyle(color = Color(0xFF1D5D6F), fontSize = 14.sp),
    )
}
