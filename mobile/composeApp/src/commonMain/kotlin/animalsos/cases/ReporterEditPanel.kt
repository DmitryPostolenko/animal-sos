package animalsos.cases

import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import animalsos.report.ActionButton
import animalsos.report.DraftField
import animalsos.report.LocationSelection
import animalsos.resources.*
import org.jetbrains.compose.resources.stringResource

// The parent keys this transient form to the reporter, case, version and assignment.
// Never restore a typed phone number or private destination across a change of grant.
@Composable
internal fun ReporterEditPanel(detail: CaseDetail, submit: (ReporterEdit) -> Unit) {
    var expanded by remember { mutableStateOf(false) }
    detail.reporterIsNearby?.let { nearby ->
        BrowserText(stringResource(if (nearby) Res.string.owner_nearby_yes else Res.string.owner_nearby_no))
    }
    if (!expanded) {
        ActionButton(stringResource(Res.string.edit_case), "case_edit") { expanded = true }
        return
    }
    var location by remember {
        mutableStateOf(detail.exactPoint?.let { LocationSelection().select(it) } ?: LocationSelection())
    }
    BrowserText(stringResource(Res.string.edit_destination))
    DraftField(Res.string.latitude, "case_edit_lat", location.latitudeText) {
        if (it.length <= 32) location = location.editLatitude(it)
    }
    DraftField(Res.string.longitude, "case_edit_lon", location.longitudeText) {
        if (it.length <= 32) location = location.editLongitude(it)
    }
    val point = location.point
    if (point == null) BrowserText(stringResource(Res.string.invalid_coordinates))
    ActionButton(stringResource(Res.string.confirm_destination), "case_edit_move",
        point != null && point != detail.exactPoint) {
        if (point != null) submit(ReporterEdit.Move(point))
    }
    detail.reporterIsNearby?.let { nearby ->
        val action = if (nearby) Res.string.edit_not_nearby else Res.string.edit_nearby
        ActionButton(stringResource(action), "case_edit_nearby") { submit(ReporterEdit.Nearby(!nearby)) }
    }
    detail.assignmentId?.takeUnless { detail.assignmentOnHold }?.let { assignment ->
        var phone by remember { mutableStateOf("") }
        BrowserText(stringResource(Res.string.edit_contact_scope))
        DraftField(Res.string.edit_phone, "case_edit_phone", phone) {
            if (it.length <= 24) phone = it
        }
        val number = phone.trim()
        ActionButton(stringResource(Res.string.edit_share), "case_edit_share", validReporterPhone(number)) {
            submit(ReporterEdit.SharePhone(assignment, number))
        }
    }
    if (detail.hasReporterPhone) {
        ActionButton(stringResource(Res.string.edit_clear), "case_edit_remove_phone") {
            submit(ReporterEdit.ClearPhone)
        }
    }
    ActionButton(stringResource(Res.string.draft_cancel), "case_edit_cancel") { expanded = false }
}
