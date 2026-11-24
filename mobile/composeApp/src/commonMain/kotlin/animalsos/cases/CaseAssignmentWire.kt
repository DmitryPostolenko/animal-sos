package animalsos.cases

import animalsos.responder.AssignedCase
import animalsos.responder.AssignmentEntry
import animalsos.responder.AssignmentList
import animalsos.responder.AssignmentView
import animalsos.responder.AssignmentsPage
import animalsos.responder.eligibleCaseFields
import animalsos.responder.toEligibleCase
import kotlinx.serialization.json.JsonObject
import kotlin.time.Instant

internal fun JsonObject.toAssignmentsPage(ownerId: String, list: AssignmentList): AssignmentsPage {
    require(keys == setOf("scope", "items", "next_cursor") && string("scope") == list.wire)
    val entries = items {
        if (list == AssignmentList.Accepted && keys == closedCaseFields) {
            toClosedAssignmentEntry()
        } else {
            verifyAssignee(ownerId)
            toSummary().toAssignmentEntry()
        }
    }
    return AssignmentsPage(entries, nextCursor())
}

internal fun JsonObject.toAssignmentView(ownerId: String, caseId: String): AssignmentView {
    val view = if (keys == participantFields) {
        verifyAssignee(ownerId)
        val detail = toParticipantDetail()
        val phone = nullableString("reporter_phone")?.also { require(phonePattern.matches(it)) }
        AssignmentView(detail.summary.toAssignmentEntry(), AssignedCase(detail, phone))
    } else {
        AssignmentView(toSafeAssignmentEntry())
    }
    require(view.entry.id == caseId)
    return view
}

internal fun JsonObject.toSafeAssignmentEntry(): AssignmentEntry = when (keys) {
    publicCaseFields -> toPublicSummary().toAssignmentEntry()
    eligibleCaseFields -> {
        toEligibleCase()
        toSummary().toAssignmentEntry()
    }
    closedCaseFields -> toClosedAssignmentEntry()
    else -> error("Unexpected case projection")
}

private fun JsonObject.verifyAssignee(ownerId: String) {
    require(keys == participantFields)
    require(caseUuid(string("reporter_id")) != ownerId)
    require(string("status") in activeAssignmentStatuses && string("response_state") == "assigned")
    val assignment = requireNotNull(nullableObject("assignment"))
    require(assignment.keys == assignmentFields)
    require(caseUuid(assignment.string("responder_id")) == ownerId)
    caseUuid(assignment.string("id"))
    Instant.parse(assignment.string("started_at"))
}

private fun JsonObject.toClosedAssignmentEntry(): AssignmentEntry {
    val status = CaseStatus.entries.first { it.wire == string("status") }
    require(status == CaseStatus.Completed || status == CaseStatus.Cancelled)
    Instant.parse(string("closed_at"))
    require((nullableString("outcome") != null) == (status == CaseStatus.Completed))
    require((nullableString("cancel_reason") != null) == (status == CaseStatus.Cancelled))
    return AssignmentEntry(caseUuid(string("id")), status)
}

private fun CaseSummary.toAssignmentEntry() = AssignmentEntry(id, status, this)

private val participantFields = publicCaseFields + setOf(
    "version", "region_id", "observations", "urgency", "response_state", "location", "location_updated_at",
    "private_landmark", "description", "reporter_is_nearby", "assignment", "media", "closed_at", "outcome",
    "outcome_note", "cancel_reason", "related_case_id", "duplicate_of_case_id", "reporter_phone", "reporter_id",
)
private val assignmentFields = setOf("id", "responder_id", "responder_display_name", "organization_id", "started_at")
private val closedCaseFields = setOf("id", "status", "closed_at", "outcome", "cancel_reason")
private val activeAssignmentStatuses = setOf(CaseStatus.Accepted.wire, CaseStatus.InProgress.wire)
private val phonePattern = Regex("""\+[1-9][0-9]{1,14}""")
