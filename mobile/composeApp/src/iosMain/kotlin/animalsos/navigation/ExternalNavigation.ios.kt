package animalsos.navigation

import androidx.compose.runtime.Composable
import animalsos.location.GeoPoint
import kotlinx.cinterop.ExperimentalForeignApi
import kotlinx.cinterop.cValue
import platform.CoreLocation.CLLocationCoordinate2D
import platform.MapKit.MKLaunchOptionsDirectionsModeDriving
import platform.MapKit.MKLaunchOptionsDirectionsModeKey
import platform.MapKit.MKMapItem
import platform.MapKit.MKPlacemark

@Composable
internal actual fun rememberExternalNavigation(): ExternalNavigation = AppleMapsNavigation

@OptIn(ExperimentalForeignApi::class)
private object AppleMapsNavigation : ExternalNavigation {
    override fun openDirections(destination: GeoPoint): Boolean {
        val coordinate = cValue<CLLocationCoordinate2D> {
            latitude = destination.lat
            longitude = destination.lon
        }
        val placemark = MKPlacemark(coordinate = coordinate)
        return MKMapItem(placemark = placemark).openInMapsWithLaunchOptions(
            mapOf<Any?, Any?>(MKLaunchOptionsDirectionsModeKey to MKLaunchOptionsDirectionsModeDriving),
        )
    }
}
