package animalsos.location

/** A non-wrapping geographic rectangle in longitude/latitude order. */
data class GeoBounds(val west: Double, val south: Double, val east: Double, val north: Double) {
    init {
        require(isValid(west, south, east, north)) { "Invalid geographic bounds" }
    }

    companion object {
        fun create(west: Double, south: Double, east: Double, north: Double): GeoBounds? =
            if (isValid(west, south, east, north)) GeoBounds(west, south, east, north) else null

        private fun isValid(west: Double, south: Double, east: Double, north: Double): Boolean =
            west in -180.0..180.0 && east in -180.0..180.0 && west < east &&
                south in -90.0..90.0 && north in -90.0..90.0 && south < north
    }
}
