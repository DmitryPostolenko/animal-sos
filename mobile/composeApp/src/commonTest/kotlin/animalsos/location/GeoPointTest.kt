package animalsos.location

import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertNull

class GeoPointTest {
    @Test
    fun acceptsBoundariesAndKeepsLatitudeAndLongitudeInOrder() {
        assertEquals(GeoPoint(lat = -90.0, lon = 180.0), GeoPoint.create(-90.0, 180.0))
        assertEquals(GeoPoint(lat = 90.0, lon = -180.0), GeoPoint.create(90.0, -180.0))
    }

    @Test
    fun rejectsOutOfRangeAndNonFiniteCoordinates() {
        for ((lat, lon) in listOf(
            -90.01 to 0.0,
            90.01 to 0.0,
            0.0 to -180.01,
            0.0 to 180.01,
            Double.NaN to 0.0,
            0.0 to Double.NaN,
            Double.POSITIVE_INFINITY to 0.0,
            0.0 to Double.NEGATIVE_INFINITY,
        )) {
            assertNull(GeoPoint.create(lat, lon))
        }
        assertFailsWith<IllegalArgumentException> { GeoPoint(lat = 91.0, lon = 0.0) }
    }
}
