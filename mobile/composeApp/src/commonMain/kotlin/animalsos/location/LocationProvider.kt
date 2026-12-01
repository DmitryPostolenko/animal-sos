package animalsos.location

fun interface LocationProvider {
    suspend fun currentLocation(): LocationResult
}

sealed interface LocationResult {
    data class Found(val point: GeoPoint, val accuracyMeters: Double? = null) : LocationResult
    data object Unavailable : LocationResult
}

object ManualOnlyLocationProvider : LocationProvider {
    override suspend fun currentLocation(): LocationResult = LocationResult.Unavailable
}
