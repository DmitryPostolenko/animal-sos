package animalsos.navigation

import androidx.compose.runtime.Composable
import androidx.compose.runtime.staticCompositionLocalOf
import animalsos.location.GeoPoint

internal fun interface ExternalNavigation {
    fun openDirections(destination: GeoPoint): Boolean
}

internal val LocalExternalNavigation = staticCompositionLocalOf<ExternalNavigation> {
    ExternalNavigation { false }
}

@Composable
internal expect fun rememberExternalNavigation(): ExternalNavigation
