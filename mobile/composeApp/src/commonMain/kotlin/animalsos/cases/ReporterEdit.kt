package animalsos.cases

import animalsos.location.GeoPoint
import kotlinx.serialization.json.JsonNull
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put

internal interface ReporterEdits {
    suspend fun editCase(ownerId: String, caseId: String, version: Long, key: String, edit: ReporterEdit): CaseDetail
}

internal sealed interface ReporterEdit {
    class Move(val point: GeoPoint) : ReporterEdit
    class Nearby(val value: Boolean) : ReporterEdit
    class SharePhone(val assignmentId: String, val phone: String) : ReporterEdit {
        init { require(validReporterPhone(phone)) }
    }
    data object ClearPhone : ReporterEdit
}

private val phoneFormat = Regex("""[+][1-9][0-9]{1,14}""")
internal fun validReporterPhone(value: String) = phoneFormat.matches(value)

internal fun ReporterEdit.allowed(detail: CaseDetail): Boolean {
    val status = detail.summary.status
    if (status != CaseStatus.Open && !status.assigned) return false
    return when (this) {
        is ReporterEdit.Move -> point != detail.exactPoint
        is ReporterEdit.Nearby -> value != detail.reporterIsNearby
        is ReporterEdit.SharePhone -> status.assigned && !detail.assignmentOnHold && assignmentId == detail.assignmentId
        ReporterEdit.ClearPhone -> detail.hasReporterPhone
    }
}

internal fun ReporterEdit.toPatch(): JsonObject = buildJsonObject {
    when (val edit = this@toPatch) {
        is ReporterEdit.Move -> put("location", buildJsonObject {
            put("lat", edit.point.lat)
            put("lon", edit.point.lon)
            put("source", "manual")
            put("confirmed", true)
        })
        is ReporterEdit.Nearby -> put("reporter_is_nearby", edit.value)
        is ReporterEdit.SharePhone -> put("contact_sharing", buildJsonObject {
            put("phone", edit.phone)
            put("assignment_id", caseUuid(edit.assignmentId))
            put("share_with_assignee", true)
        })
        ReporterEdit.ClearPhone -> put("contact_sharing", buildJsonObject {
            put("phone", JsonNull)
            put("share_with_assignee", false)
        })
    }
}
