package animalsos

import androidx.compose.runtime.Composable
import animalsos.map.MapPreviewMode
import animalsos.report.LocationPicker

@Composable
fun App(mapMode: MapPreviewMode = MapPreviewMode.Demo) {
    LocationPicker(mapMode = mapMode)
}
