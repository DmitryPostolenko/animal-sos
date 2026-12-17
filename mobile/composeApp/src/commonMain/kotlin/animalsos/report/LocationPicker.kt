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
import androidx.compose.foundation.layout.heightIn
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
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.selected
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.style.TextAlign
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
import kotlinx.coroutines.CoroutineStart
import kotlinx.coroutines.Job
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.launch
import org.jetbrains.compose.resources.stringResource

private val Ink = Color(0xFF1D5D6F)
private val Body = Color(0xFF37474F)
private val Error = Color(0xFF9E3030)

internal val LocalLocationProvider = staticCompositionLocalOf<LocationProvider> { ManualOnlyLocationProvider }

@Composable
fun LocationPicker(
    mapMode: MapPreviewMode,
    selection: LocationSelection,
    onEditLatitude: (String) -> Unit,
    onEditLongitude: (String) -> Unit,
    onSelectPoint: (GeoPoint) -> Unit,
    onConfirmPoint: () -> Unit,
    locationProvider: LocationProvider = LocalLocationProvider.current,
    onContacts: (() -> Unit)? = null,
    onDeviceLocation: (LocationResult.Found) -> Unit = { onSelectPoint(it.point) },
    addressLookup: @Composable (cancelDeviceLocation: () -> Unit) -> Unit = {},
    details: @Composable () -> Unit = {},
) {
    var mapStatus by remember { mutableStateOf(MapStatus.Loading) }
    var locationUnavailable by remember { mutableStateOf(false) }
    val scope = rememberCoroutineScope()
    var locationJob by remember { mutableStateOf<Job?>(null) }
    val applyDeviceLocation by rememberUpdatedState(onDeviceLocation)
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
            modifier = Modifier.semantics { heading() },
            style = TextStyle(color = Ink, fontSize = 26.sp, fontWeight = FontWeight.Bold),
        )
        addressLookup { locationJob?.cancel(); focus.clearFocus() }
        if (mapMode == MapPreviewMode.Manual) {
            BasicText(stringResource(Res.string.map_manual_notice), style = TextStyle(color = Body, fontSize = 14.sp))
        } else {
            if (mapMode !is MapPreviewMode.Configured || mapMode.rehearsal) {
                BasicText(
                    stringResource(Res.string.map_demo_notice),
                    style = TextStyle(color = Body, fontSize = 14.sp),
                )
            }
            if (mapStatus != MapStatus.Unavailable) {
                AnimalMap(
                    point = selection.point,
                    recenterPoint = selection.confirmedPoint
                        ?: selection.point.takeIf { selection.source == LocationSource.Address },
                    mode = mapMode,
                    onPointSelected = {
                        locationJob?.cancel()
                        onSelectPoint(it)
                    },
                    onStatusChanged = { mapStatus = it },
                    modifier = Modifier.fillMaxWidth().height(210.dp).testTag("animal_map"),
                )
            }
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
        }
        if (mapMode != MapPreviewMode.Manual || locationProvider !== ManualOnlyLocationProvider) {
            val label = if (locationJob == null) Res.string.use_current_location else Res.string.location_searching
            ActionButton(stringResource(label), "use_location", enabled = locationJob == null) {
                focus.clearFocus()
                locationUnavailable = false
                scope.launch(start = CoroutineStart.LAZY) {
                    try {
                        val result = locationProvider.currentLocation()
                        ensureActive()
                        when (result) {
                            is LocationResult.Found -> applyDeviceLocation(result)
                            LocationResult.Unavailable -> locationUnavailable = true
                        }
                    } finally {
                        locationJob = null
                    }
                }.also { job ->
                    locationJob = job
                    job.start()
                }
            }
        }
        if (locationUnavailable) {
            BasicText(
                stringResource(Res.string.location_unavailable),
                modifier = Modifier.testTag("location_unavailable"),
                style = TextStyle(color = Body, fontSize = 14.sp),
            )
        }
        if (onContacts != null && (mapStatus == MapStatus.Unavailable || locationUnavailable)) {
            ActionButton(stringResource(Res.string.help_contacts), "draft_location_contacts", onContacts)
        }
        CoordinateField(
            label = stringResource(Res.string.latitude),
            value = selection.latitudeText,
            tag = "latitude_input",
            onValueChange = {
                locationJob?.cancel()
                onEditLatitude(it)
            },
        )
        CoordinateField(
            label = stringResource(Res.string.longitude),
            value = selection.longitudeText,
            tag = "longitude_input",
            onValueChange = {
                locationJob?.cancel()
                onEditLongitude(it)
            },
        )
        if (selection.showValidationError) {
            BasicText(
                stringResource(Res.string.invalid_coordinates),
                modifier = Modifier.testTag("coordinate_error"),
                style = TextStyle(color = Error, fontSize = 14.sp),
            )
        }
        ActionButton(stringResource(Res.string.confirm_location), "confirm_location") {
            locationJob?.cancel()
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
        details()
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
    AccessibleButton(text, tag, enabled, onClick = onClick)
}

@Composable
internal fun NavigationButton(text: String, tag: String, isSelected: Boolean, onClick: () -> Unit) {
    AccessibleButton(text, tag, enabled = true, isSelected = isSelected, onClick = onClick)
}

@Composable
private fun AccessibleButton(
    text: String,
    tag: String,
    enabled: Boolean,
    isSelected: Boolean? = null,
    onClick: () -> Unit,
) {
    val shape = RoundedCornerShape(12.dp)
    val outlined = isSelected == false
    val fill = when {
        !enabled -> Color(0xFF5A6D73)
        outlined -> Color.White
        else -> Ink
    }
    val selection = if (isSelected == null) Modifier else Modifier.semantics { selected = isSelected }
    Box(
        modifier = Modifier.fillMaxWidth().heightIn(min = 48.dp)
            .background(fill, shape)
            .then(if (outlined) Modifier.border(1.dp, Ink, shape) else Modifier)
            .clickable(enabled = enabled, role = if (isSelected == null) Role.Button else Role.Tab, onClick = onClick)
            .then(selection)
            .testTag(tag)
            .padding(horizontal = 8.dp, vertical = 8.dp),
        contentAlignment = Alignment.Center,
    ) {
        BasicText(
            text,
            style = TextStyle(
                color = if (outlined) Ink else Color.White, fontSize = 16.sp,
                fontWeight = FontWeight.Bold, textAlign = TextAlign.Center,
            ),
            modifier = Modifier.fillMaxWidth(),
        )
    }
}
