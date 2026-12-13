package animalsos.cases

import animalsos.responder.AssignedCase
import animalsos.responder.AssignmentEntry
import animalsos.responder.AssignmentList
import animalsos.responder.AssignmentView
import animalsos.responder.AssignmentsPage
import animalsos.responder.eligibleCaseFields
import animalsos.responder.toEligibleCase
import animalsos.wire.items
import animalsos.wire.nextCursor
import animalsos.wire.nullableObject
import animalsos.wire.nullableString
import animalsos.wire.string
import kotlin.time.Instant
import kotlinx.serialization.json.JsonObject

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
        val phone = nullableString("reporter_phone")?.also { require(validReporterPhone(it)) }
        val reporterId = caseUuid(string("reporter_id"))
        AssignmentView(detail.summary.toAssignmentEntry(), AssignedCase(detail, phone, reporterId))
    } else if (keys == eligibleCaseFields) {
        AssignmentView(toSummary().toAssignmentEntry(), eligible = toEligibleCase())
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
    val closure = toClosure()
    return AssignmentEntry(closure.id, closure.status, closure = closure)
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
