package animalsos.map

import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.saveable.LocalSaveableStateRegistry
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.unit.dp
import animalsos.location.GeoPoint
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
import org.maplibre.spatialk.geojson.Point
import org.maplibre.spatialk.geojson.Position
import org.maplibre.spatialk.geojson.wrapped

enum class MapPreviewMode { Demo, StyleFailure }

enum class MapStatus { Loading, Ready, Unavailable }

@Composable
fun AnimalMap(
    point: GeoPoint?,
    mode: MapPreviewMode,
    onPointSelected: (GeoPoint) -> Unit,
    onStatusChanged: (MapStatus) -> Unit,
    modifier: Modifier = Modifier,
    recenterPoint: GeoPoint? = null,
) {
    // Do not let saved UI state retain exact map positions.
    CompositionLocalProvider(LocalSaveableStateRegistry provides null) {
        val style = when (mode) {
            MapPreviewMode.Demo -> demoStyle
            MapPreviewMode.StyleFailure -> failedStyle
        }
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
        }
        LaunchedEffect(recenterPoint) {
            if (recenterPoint != null) {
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

        val selectPoint: (ClickEvent) -> ClickResult = select@{ event ->
            if (status != MapStatus.Ready) return@select ClickResult.Pass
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
                callbacks {
                    click { onEvent(selectPoint) }
                    longClick { onEvent(selectPoint) }
                }
            },
        )
    }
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
