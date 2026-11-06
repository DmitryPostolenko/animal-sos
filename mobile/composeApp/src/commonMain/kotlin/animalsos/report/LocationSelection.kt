package animalsos.report

import animalsos.location.GeoPoint

data class LocationSelection(
    val latitudeText: String = "",
    val longitudeText: String = "",
    val confirmedPoint: GeoPoint? = null,
    val showValidationError: Boolean = false,
) {
    val point: GeoPoint? = parsePoint()

    val isConfirmed: Boolean
        get() = confirmedPoint != null && confirmedPoint == point

    fun editLatitude(text: String): LocationSelection =
        copy(latitudeText = text, confirmedPoint = null, showValidationError = false)

    fun editLongitude(text: String): LocationSelection =
        copy(longitudeText = text, confirmedPoint = null, showValidationError = false)

    fun select(point: GeoPoint): LocationSelection = LocationSelection(
        latitudeText = point.lat.toString(),
        longitudeText = point.lon.toString(),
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
