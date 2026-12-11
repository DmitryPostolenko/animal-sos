package animalsos.map

import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.saveable.LocalSaveableStateRegistry
import androidx.compose.runtime.snapshotFlow
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.unit.dp
import animalsos.location.GeoBounds
import animalsos.location.GeoPoint
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put
import kotlinx.serialization.json.jsonPrimitive
import org.maplibre.compose.camera.CameraPosition
import org.maplibre.compose.expressions.dsl.const
import org.maplibre.compose.interaction.ClickEvent
import org.maplibre.compose.interaction.ClickResult
import org.maplibre.compose.interaction.MapInteractions
import org.maplibre.compose.layers.CircleLayer
import org.maplibre.compose.map.MaplibreMap
import org.maplibre.compose.map.StyleLoadState
import org.maplibre.compose.map.rememberMapState
import org.maplibre.compose.sources.GeoJsonData
import org.maplibre.compose.sources.rememberGeoJsonSource
import org.maplibre.compose.style.BaseStyle
import org.maplibre.compose.util.VisibleBounds
import org.maplibre.spatialk.geojson.BoundingBox
import org.maplibre.spatialk.geojson.Point
import org.maplibre.spatialk.geojson.Position
import org.maplibre.spatialk.geojson.Feature
import org.maplibre.spatialk.geojson.FeatureCollection
import org.maplibre.spatialk.geojson.wrapped

enum class MapPreviewMode { Demo, StyleFailure, Manual }

enum class MapStatus { Loading, Ready, Unavailable }

data class PublicCasePin(val caseId: String, val approximatePoint: GeoPoint)

@Composable
fun AnimalMap(
    point: GeoPoint?,
    mode: MapPreviewMode,
    onPointSelected: ((GeoPoint) -> Unit)? = null,
    onStatusChanged: (MapStatus) -> Unit,
    modifier: Modifier = Modifier,
    recenterPoint: GeoPoint? = null,
    publicPins: List<PublicCasePin> = emptyList(),
    onPublicPinSelected: (String) -> Unit = {},
    recenterRequest: Int = 0,
    onViewportChanged: ((GeoBounds?) -> Unit)? = null,
    initialBounds: GeoBounds? = null,
) {
    // Do not let saved UI state retain exact map positions.
    CompositionLocalProvider(LocalSaveableStateRegistry provides null) {
        val style = when (mode) {
            MapPreviewMode.Demo -> demoStyle
            MapPreviewMode.StyleFailure -> failedStyle
            MapPreviewMode.Manual -> return@CompositionLocalProvider
        }
        val pins = remember(publicPins) {
            FeatureCollection(publicPins.map { pin ->
                Feature(
                    geometry = Point(longitude = pin.approximatePoint.lon, latitude = pin.approximatePoint.lat),
                    properties = buildJsonObject { put("case_id", pin.caseId) },
                )
            })
        }
        val pinFeatures by rememberUpdatedState(pins)
        val selectPublicPin by rememberUpdatedState(onPublicPinSelected)
        val state = rememberMapState(baseStyle = style, initialCameraPosition = demoCamera) {
            if (point != null) {
                val source = rememberGeoJsonSource(
                    GeoJsonData.Features(Point(longitude = point.lon, latitude = point.lat)),
                )
                CircleLayer(
                    id = "selected-point",
                    source = source,
                    color = const(Color(0xFFB3261E)),
                    radius = const(8.dp),
                    strokeColor = const(Color.White),
                    strokeWidth = const(2.dp),
                )
            }
            if (pinFeatures.isNotEmpty()) {
                val source = rememberGeoJsonSource(GeoJsonData.Features(pinFeatures))
                CircleLayer(
                    id = "public-cases",
                    source = source,
                    color = const(Color(0xFF1D5D6F)),
                    radius = const(8.dp),
                    strokeColor = const(Color.White),
                    strokeWidth = const(2.dp),
                    hitPadding = 10.dp,
                    onClick = { features ->
                        val caseId = features.firstOrNull()?.properties?.get("case_id")?.jsonPrimitive?.content
                        if (caseId == null) {
                            ClickResult.Pass
                        } else {
                            selectPublicPin(caseId)
                            ClickResult.Consume
                        }
                    },
                )
            }
        }
        var restoreBounds by remember { mutableStateOf(initialBounds) }
        LaunchedEffect(recenterPoint, recenterRequest) {
            val bounds = restoreBounds
            restoreBounds = null
            if (bounds != null) {
                val box = BoundingBox(
                    southwest = Position(bounds.west, bounds.south),
                    northeast = Position(bounds.east, bounds.north),
                )
                state.setCameraPosition(state.cameraForBounds(box))
            } else if (recenterPoint != null) {
                state.setCameraPosition(
                    state.cameraPosition.copy(
                        center = Position(longitude = recenterPoint.lon, latitude = recenterPoint.lat),
                    ),
                )
            }
        }
        val status = when (state.style.loadState) {
            StyleLoadState.Ready -> MapStatus.Ready
            is StyleLoadState.Failed -> MapStatus.Unavailable
            else -> MapStatus.Loading
        }
        val reportStatus by rememberUpdatedState(onStatusChanged)
        LaunchedEffect(status) { reportStatus(status) }

        if (onViewportChanged != null) {
            val reportViewport by rememberUpdatedState(onViewportChanged)
            DisposableEffect(state) { onDispose { reportViewport(null) } }
            LaunchedEffect(state, status) {
                snapshotFlow {
                    if (status == MapStatus.Ready && !state.isCameraMoving) {
                        state.viewport?.takeIf { it.size.width > 0.dp && it.size.height > 0.dp }
                            ?.visibleBounds?.toSearchBounds()
                    } else null
                }.collect { reportViewport(it) }
            }
        }

        val selectPoint: (ClickEvent) -> ClickResult = select@{ event ->
            if (status != MapStatus.Ready || onPointSelected == null) return@select ClickResult.Pass
            val position = event.position?.wrapped() ?: return@select ClickResult.Pass
            val selection = GeoPoint.create(lat = position.latitude, lon = position.longitude)
                ?: return@select ClickResult.Pass
            onPointSelected(selection)
            ClickResult.Consume
        }
        MaplibreMap(
            modifier = modifier,
            state = state,
            interactions = MapInteractions {
                if (onPointSelected != null) {
                    callbacks {
                        click { onEvent(selectPoint) }
                        longClick { onEvent(selectPoint) }
                    }
                }
            },
        )
    }
}

private fun VisibleBounds.toSearchBounds(): GeoBounds? {
    if (!west.isFinite() || !east.isFinite() || east <= west || east - west >= 360.0 ||
        south !in -90.0..90.0 || north !in -90.0..90.0 || south >= north) {
        return null
    }
    // MapLibre uses continuous longitudes. A single public bbox cannot cross the antimeridian.
    val box = toBoundingBox()
    return GeoBounds.create(box.west, box.south, box.east, box.north)
}

private val demoCamera = CameraPosition(
    center = Position(longitude = 23.32, latitude = 42.70),
    zoom = 12.0,
)

// DEMO only: synthetic grid lines for checking gestures, unrelated to actual streets or terrain.
private val demoStyle = BaseStyle.Json(
    """
    {
      "version": 8,
      "name": "Animal SOS DEMO",
      "sources": {
        "demo-grid": {
          "type": "geojson",
          "data": {
            "type": "Feature",
            "properties": {},
            "geometry": {
              "type": "MultiLineString",
              "coordinates": [
                [[23.26, 42.68], [23.38, 42.68]],
                [[23.26, 42.70], [23.38, 42.70]],
                [[23.26, 42.72], [23.38, 42.72]],
                [[23.29, 42.65], [23.29, 42.75]],
                [[23.32, 42.65], [23.32, 42.75]],
                [[23.35, 42.65], [23.35, 42.75]]
              ]
            }
          }
        }
      },
      "layers": [
        {"id": "demo-background", "type": "background", "paint": {"background-color": "#e6efe9"}},
        {"id": "demo-lines", "type": "line", "source": "demo-grid",
         "paint": {"line-color": "#80a398", "line-width": 2}}
      ]
    }
    """.trimIndent(),
)

// The native style loader reports this malformed fixture through StyleLoadState.Failed.
private val failedStyle = BaseStyle.Json("{")
