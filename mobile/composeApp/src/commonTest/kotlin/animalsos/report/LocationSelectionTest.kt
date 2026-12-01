package animalsos.report

import animalsos.location.GeoPoint
import animalsos.location.LocationResult
import animalsos.location.ManualOnlyLocationProvider
import kotlinx.coroutines.test.runTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNull
import kotlin.test.assertTrue

class LocationSelectionTest {
    @Test
    fun validManualCoordinatesRequireExplicitConfirmation() {
        val selection = LocationSelection()
            .editLatitude(" 12,5 ")
            .editLongitude("-130.25")
        val point = GeoPoint(lat = 12.5, lon = -130.25)

        assertEquals(point, selection.point)
        assertFalse(selection.isConfirmed)
        assertNull(selection.confirmedPoint)
        assertTrue(selection.confirm().isConfirmed)
        assertEquals(point, selection.confirm().confirmedPoint)
    }

    @Test
    fun invalidManualCoordinatesCannotBeConfirmed() {
        for (text in listOf("", " ", "north", "1,2.3", "1,2,3", "NaN", "Infinity", "91")) {
            val selection = LocationSelection().editLatitude(text).editLongitude("120").confirm()

            assertNull(selection.point)
            assertFalse(selection.isConfirmed)
            assertNull(selection.confirmedPoint)
            assertTrue(selection.showValidationError)
        }
    }

    @Test
    fun editingEitherFieldClearsConfirmationAndKeepsTheOtherInput() {
        val confirmed = LocationSelection().editLatitude("12").editLongitude("120").confirm()
        val invalidEdit = confirmed.editLatitude("north")
        val validEdit = confirmed.editLongitude("121")

        assertNull(invalidEdit.confirmedPoint)
        assertEquals("120", invalidEdit.longitudeText)
        assertTrue(invalidEdit.confirm().showValidationError)
        assertNull(validEdit.confirmedPoint)
        assertEquals("12", validEdit.latitudeText)
        assertEquals(GeoPoint(lat = 12.0, lon = 121.0), validEdit.confirm().confirmedPoint)
    }

    @Test
    fun selectingMapPointReplacesCoordinatesAndClearsConfirmation() {
        val confirmed = LocationSelection().select(GeoPoint(lat = 12.0, lon = 120.0)).confirm()
        val nextPoint = GeoPoint(lat = 0.000001, lon = -140.0)
        val selection = confirmed.select(nextPoint)

        assertEquals(nextPoint, selection.point)
        assertNull(selection.confirmedPoint)
        assertFalse(selection.isConfirmed)
        assertEquals(nextPoint, selection.confirm().confirmedPoint)
    }

    @Test
    fun gpsSelectionRequiresConfirmationAndManualChangesDiscardProvenance() {
        val fix = LocationResult.Found(GeoPoint(0.0052, 0.0057), 7.5)
        val selection = LocationSelection().select(fix)
        assertFalse(selection.isConfirmed)
        val confirmed = selection.confirm()
        assertEquals(fix.point, confirmed.confirmedPoint)
        assertEquals(LocationSource.Gps, confirmed.source)
        assertEquals(7.5, confirmed.accuracyMeters)
        for (manual in listOf(confirmed.editLatitude("0.0053"), confirmed.editLongitude("0.0058"), confirmed.select(fix.point))) {
            assertFalse(manual.isConfirmed)
            assertEquals(LocationSource.Manual, manual.source)
            assertNull(manual.accuracyMeters)
        }
    }

    @Test
    fun unavailableDeviceLocationStillAllowsManualConfirmation() = runTest {
        assertEquals(LocationResult.Unavailable, ManualOnlyLocationProvider.currentLocation())
        val selection = LocationSelection().editLatitude("-12").editLongitude("125").confirm()

        assertEquals(GeoPoint(lat = -12.0, lon = 125.0), selection.confirmedPoint)
    }
}
