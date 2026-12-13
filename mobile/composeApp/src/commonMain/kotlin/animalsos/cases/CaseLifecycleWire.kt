package animalsos.cases

import animalsos.drafts.DraftObservation
import animalsos.wire.items
import animalsos.wire.nextCursor
import animalsos.wire.nullableObject
import animalsos.wire.nullableString
import animalsos.wire.string
import kotlin.time.Instant
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.jsonArray
import kotlinx.serialization.json.jsonPrimitive
import kotlinx.serialization.json.put

internal val CaseAction.path: String
    get() = when (this) {
        is CaseAction.Progress -> "progress"
        is CaseAction.Complete -> "complete"
        is CaseAction.Cancel -> "cancel"
        is CaseAction.RequestReopening -> "reopen-request"
    }

internal fun CaseAction.toBody(): JsonObject = buildJsonObject {
    when (this@toBody) {
        is CaseAction.Progress -> put("event", type.wire)
        is CaseAction.Complete -> {
            put("outcome", outcome.wire)
            put("outcome_note", note.text)
        }
        is CaseAction.Cancel -> {
            put("cancel_reason", reason.wire)
            note?.let { put("note", it.text) }
        }
        is CaseAction.RequestReopening -> {
            put("reason", reason.wire)
            put("note", note.text)
        }
    }
}

internal fun JsonObject.toCaseReviewReceipt(caseId: String, type: CaseReviewType): CaseReviewReceipt {
    require(keys == setOf("id", "case_id", "type", "state", "created_at"))
    require(caseUuid(string("case_id")) == caseId && string("type") == type.wire && string("state") == "queued")
    return CaseReviewReceipt(caseUuid(string("id")), type, Instant.parse(string("created_at")))
}

internal fun JsonObject.toClosure(): ClosedCaseSummary {
    val status = CaseStatus.entries.first { it.wire == string("status") }
    val outcome = nullableString("outcome")?.let(::caseOutcome)
    val reason = nullableString("cancel_reason")?.let { value ->
        CaseCancelReason.entries.firstOrNull { it.wire == value } ?: CaseCancelReason.Unknown
    }
    require(status.terminal)
    require((outcome != null) == (status == CaseStatus.Completed))
    require((reason != null) == (status == CaseStatus.Cancelled))
    return ClosedCaseSummary(caseUuid(string("id")), status, Instant.parse(string("closed_at")), outcome, reason)
}

internal fun JsonObject.toCaseEventsPage(): CaseEventsPage {
    require(keys == setOf("view", "items", "next_cursor"))
    val privateView = when (string("view")) {
        "private" -> true
        "safe" -> false
        else -> error("Unexpected timeline projection")
    }
    return CaseEventsPage(items { toCaseEvent(privateView) }, nextCursor(), privateView)
}

private fun JsonObject.toCaseEvent(privateView: Boolean): CaseTimelineEvent {
    val safeFields = setOf("id", "type", "created_at")
    require(keys == if (privateView) safeFields + setOf("actor_label", "outcome", "observation") else safeFields)
    val wireType = string("type")
    val type = CaseEventType.entries.firstOrNull { it.wire == wireType } ?: CaseEventType.Unknown
    val event = CaseTimelineEvent(caseUuid(string("id")), type, Instant.parse(string("created_at")))
    if (!privateView) {
        require(type in safeEventTypes)
        return event
    }
    val observation = nullableObject("observation")?.toCaseObservation()
    require(observation == null || type == CaseEventType.ObservationsAdded)
    return event.copy(
        actorLabel = nullableString("actor_label")?.also { require(it.isNotBlank()) },
        outcome = nullableString("outcome")?.let(::caseOutcome),
        observation = observation,
    )
}

private fun JsonObject.toCaseObservation(): CaseObservation {
    require(keys == setOf("observations", "observed_at", "private_note"))
    val wireValues = getValue("observations").jsonArray.map { it.jsonPrimitive.content }.toSet()
    return CaseObservation(
        observedAt = Instant.parse(string("observed_at")),
        privateNote = nullableString("private_note").orEmpty(),
        observations = DraftObservation.entries.filter { it.wire in wireValues }.toSet(),
    )
}

private fun caseOutcome(value: String): CaseOutcome =
    CaseOutcome.entries.firstOrNull { it.wire == value } ?: CaseOutcome.Unknown

private val safeEventTypes = setOf(
    CaseEventType.Created, CaseEventType.Assigned, CaseEventType.Departed, CaseEventType.Arrived,
    CaseEventType.AssignmentReleased, CaseEventType.Completed, CaseEventType.Cancelled, CaseEventType.Reopened,
    CaseEventType.Unknown,
)
