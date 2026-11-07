package animalsos.report

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicText
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import animalsos.location.GeoPoint
import animalsos.location.LocationProvider
import animalsos.location.LocationResult
import animalsos.location.ManualOnlyLocationProvider
import animalsos.map.AnimalMap
import animalsos.map.MapPreviewMode
import animalsos.map.MapStatus
import animalsos.resources.*
import org.jetbrains.compose.resources.stringResource

private val Ink = Color(0xFF1D5D6F)
private val Body = Color(0xFF37474F)
private val Error = Color(0xFF9E3030)

@Composable
fun LocationPicker(
    mapMode: MapPreviewMode,
    selection: LocationSelection,
    onEditLatitude: (String) -> Unit,
    onEditLongitude: (String) -> Unit,
    onSelectPoint: (GeoPoint) -> Unit,
    onConfirmPoint: () -> Unit,
    locationProvider: LocationProvider = ManualOnlyLocationProvider,
) {
    var mapStatus by remember { mutableStateOf(MapStatus.Loading) }
    var locationUnavailable by remember { mutableStateOf(false) }
    val focus = LocalFocusManager.current
    Column(
        modifier = Modifier.fillMaxSize()
            .background(Color(0xFFF8F9F3))
            .imePadding()
            .verticalScroll(rememberScrollState())
            .padding(20.dp)
            .testTag("location_picker"),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        BasicText(
            stringResource(Res.string.location_title),
            style = TextStyle(color = Ink, fontSize = 26.sp, fontWeight = FontWeight.Bold),
        )
        BasicText(
            stringResource(Res.string.map_demo_notice),
            style = TextStyle(color = Body, fontSize = 14.sp),
        )
        AnimalMap(
            point = selection.point,
            recenterPoint = selection.confirmedPoint,
            mode = mapMode,
            onPointSelected = onSelectPoint,
            onStatusChanged = { mapStatus = it },
            modifier = Modifier.fillMaxWidth().height(210.dp).testTag("animal_map"),
        )
        val mapMessage = when (mapStatus) {
            MapStatus.Loading -> Res.string.map_loading
            MapStatus.Ready -> Res.string.map_ready
            MapStatus.Unavailable -> Res.string.map_unavailable
        }
        BasicText(
            stringResource(mapMessage),
            modifier = Modifier.testTag("map_status"),
            style = TextStyle(color = if (mapStatus == MapStatus.Unavailable) Error else Body, fontSize = 14.sp),
        )
        ActionButton(stringResource(Res.string.use_current_location), "use_location") {
            when (val result = locationProvider.currentLocation()) {
                is LocationResult.Found -> {
                    locationUnavailable = false
                    onSelectPoint(result.point)
                }
                LocationResult.Unavailable -> locationUnavailable = true
            }
        }
        if (locationUnavailable) {
            BasicText(
                stringResource(Res.string.location_unavailable),
                modifier = Modifier.testTag("location_unavailable"),
                style = TextStyle(color = Body, fontSize = 14.sp),
            )
        }
        CoordinateField(
            label = stringResource(Res.string.latitude),
            value = selection.latitudeText,
            tag = "latitude_input",
            onValueChange = onEditLatitude,
        )
        CoordinateField(
            label = stringResource(Res.string.longitude),
            value = selection.longitudeText,
            tag = "longitude_input",
            onValueChange = onEditLongitude,
        )
        if (selection.showValidationError) {
            BasicText(
                stringResource(Res.string.invalid_coordinates),
                modifier = Modifier.testTag("coordinate_error"),
                style = TextStyle(color = Error, fontSize = 14.sp),
            )
        }
        ActionButton(stringResource(Res.string.confirm_location), "confirm_location") {
            focus.clearFocus()
            onConfirmPoint()
        }
        if (selection.isConfirmed) {
            BasicText(
                stringResource(Res.string.location_confirmed),
                modifier = Modifier.testTag("location_confirmed"),
                style = TextStyle(color = Ink, fontSize = 16.sp, fontWeight = FontWeight.Bold),
            )
        }
        BasicText(
            stringResource(Res.string.foundation_message),
            style = TextStyle(color = Body, fontSize = 14.sp),
        )
    }
}

@Composable
private fun CoordinateField(label: String, value: String, tag: String, onValueChange: (String) -> Unit) {
    val focus = LocalFocusManager.current
    Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
        BasicText(label, style = TextStyle(color = Body, fontSize = 14.sp, fontWeight = FontWeight.Bold))
        BasicTextField(
            value = value,
            onValueChange = onValueChange,
            singleLine = true,
            textStyle = TextStyle(color = Body, fontSize = 18.sp),
            keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Ascii, autoCorrectEnabled = false, imeAction = ImeAction.Done),
            keyboardActions = KeyboardActions(onDone = { focus.clearFocus() }),
            modifier = Modifier.fillMaxWidth()
                .background(Color.White, RoundedCornerShape(10.dp))
                .border(1.dp, Ink, RoundedCornerShape(10.dp))
                .padding(14.dp)
                .semantics { contentDescription = label }
                .testTag(tag),
        )
    }
}

@Composable
internal fun ActionButton(text: String, tag: String, onClick: () -> Unit) {
    ActionButton(text, tag, enabled = true, onClick = onClick)
}

@Composable
internal fun ActionButton(text: String, tag: String, enabled: Boolean, onClick: () -> Unit) {
    Box(
        modifier = Modifier.fillMaxWidth().height(48.dp)
            .background(if (enabled) Ink else Color(0xFF5A6D73), RoundedCornerShape(12.dp))
            .clickable(enabled = enabled, role = Role.Button, onClick = onClick)
            .testTag(tag),
        contentAlignment = Alignment.Center,
    ) {
        BasicText(text, style = TextStyle(color = Color.White, fontSize = 16.sp, fontWeight = FontWeight.Bold))
    }
}
