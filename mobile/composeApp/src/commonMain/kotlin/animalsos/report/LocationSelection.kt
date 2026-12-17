package animalsos.report

import animalsos.location.GeoPoint
import animalsos.location.LocationResult

enum class LocationSource(val wire: String) { Manual("manual"), Gps("gps"), Address("address") }

data class LocationSelection(
    val latitudeText: String = "",
    val longitudeText: String = "",
    val confirmedPoint: GeoPoint? = null,
    val showValidationError: Boolean = false,
    val source: LocationSource = LocationSource.Manual,
    val accuracyMeters: Double? = null,
) {
    val point: GeoPoint? = parsePoint()

    val isConfirmed: Boolean
        get() = confirmedPoint != null && confirmedPoint == point

    fun editLatitude(text: String): LocationSelection =
        copy(latitudeText = text, confirmedPoint = null, showValidationError = false,
            source = LocationSource.Manual, accuracyMeters = null)

    fun editLongitude(text: String): LocationSelection =
        copy(longitudeText = text, confirmedPoint = null, showValidationError = false,
            source = LocationSource.Manual, accuracyMeters = null)

    fun select(point: GeoPoint): LocationSelection = LocationSelection(
        latitudeText = point.lat.toString(),
        longitudeText = point.lon.toString(),
    )

    internal fun selectAddress(point: GeoPoint): LocationSelection = select(point).copy(source = LocationSource.Address)

    fun select(fix: LocationResult.Found): LocationSelection = select(fix.point).copy(
        source = LocationSource.Gps, accuracyMeters = fix.accuracyMeters,
    )

    fun confirm(): LocationSelection =
        copy(confirmedPoint = point, showValidationError = point == null)

    private fun parsePoint(): GeoPoint? {
        val lat = latitudeText.toCoordinate() ?: return null
        val lon = longitudeText.toCoordinate() ?: return null
        return GeoPoint.create(lat, lon)
    }
}

private val decimalCoordinate = Regex("""[+-]?(?:[0-9]+(?:\.[0-9]*)?|\.[0-9]+)(?:[eE][+-]?[0-9]+)?""")

private fun String.toCoordinate(): Double? {
    val normalized = trim().replace(',', '.')
    return normalized.takeIf(decimalCoordinate::matches)?.toDoubleOrNull()
}
