package animalsos.location

interface LocationProvider {
    fun currentLocation(): LocationResult
}

sealed interface LocationResult {
    data class Found(val point: GeoPoint) : LocationResult
    data object Unavailable : LocationResult
}

object ManualOnlyLocationProvider : LocationProvider {
    override fun currentLocation(): LocationResult = LocationResult.Unavailable
}
