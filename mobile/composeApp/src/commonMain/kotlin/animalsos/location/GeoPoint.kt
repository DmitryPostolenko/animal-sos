package animalsos.location

data class GeoPoint(val lat: Double, val lon: Double) {
    init {
        require(isValid(lat, lon)) { "Invalid geographic coordinates" }
    }

    companion object {
        fun create(lat: Double, lon: Double): GeoPoint? =
            if (isValid(lat, lon)) GeoPoint(lat, lon) else null

        private fun isValid(lat: Double, lon: Double): Boolean =
            lat.isFinite() && lon.isFinite() && lat in -90.0..90.0 && lon in -180.0..180.0
    }
}
