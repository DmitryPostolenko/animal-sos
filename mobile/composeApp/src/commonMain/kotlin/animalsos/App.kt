package animalsos

import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.staticCompositionLocalOf
import animalsos.location.LocationProvider
import animalsos.location.ManualOnlyLocationProvider
import animalsos.map.MapPreviewMode
import animalsos.media.LocalPhotoSupport
import animalsos.moderation.LocalComplaints
import animalsos.navigation.AppNavigation
import animalsos.navigation.LocalExternalNavigation
import animalsos.navigation.rememberExternalNavigation
import animalsos.report.LocalLocationProvider
import animalsos.time.LocalDisplayTick
import animalsos.time.displayTick
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow

internal val LocalAppForeground = staticCompositionLocalOf<StateFlow<Boolean>> { MutableStateFlow(true) }

@Composable
fun App(
    controller: AppController,
    mapMode: MapPreviewMode = MapPreviewMode.Demo,
    locationProvider: LocationProvider = ManualOnlyLocationProvider,
    nearbyMapMode: MapPreviewMode = mapMode,
) {
    CompositionLocalProvider(
        LocalPhotoSupport provides controller.photos,
        LocalLocationProvider provides locationProvider,
        LocalComplaints provides controller.complaints,
        LocalAppForeground provides controller.appForeground,
        LocalDisplayTick provides displayTick(controller.appForeground),
        LocalExternalNavigation provides rememberExternalNavigation(),
    ) {
        AppNavigation(controller, mapMode, nearbyMapMode)
    }
}
