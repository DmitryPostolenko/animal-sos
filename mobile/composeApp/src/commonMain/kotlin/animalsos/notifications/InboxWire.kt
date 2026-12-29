package animalsos.notifications

import animalsos.cases.CaseStatus
import animalsos.cases.caseUuid
import animalsos.wire.items
import animalsos.wire.nextCursor
import animalsos.wire.nullableString
import animalsos.wire.string
import kotlin.time.Instant
import kotlinx.serialization.json.JsonObject

internal fun JsonObject.toInboxPage(): InboxPage {
    require(keys == setOf("items", "next_cursor"))
    return InboxPage(items { toInboxEntry() }, nextCursor())
}

internal fun JsonObject.toInboxEntry(): InboxEntry {
    require(keys.containsAll(inboxFields) && keys.all { it in inboxFields || it in optionalInboxFields })
    val type = NotificationType.entries.single { it.wire == string("type") }
    val caseId = nullableString("case_id")?.let(::caseUuid)
    val reportId = nullableString("report_id")?.let(::caseUuid)
    val reply = nullableString("report_reply_key")?.let { key -> ReportReply.entries.single { it.wire == key } }
    val warning = if (containsKey("account_warning_key")) nullableString("account_warning_key")?.let { key ->
        AccountWarning.entries.single { it.wire == key }
    } else null
    require((type == NotificationType.AccountWarning) == (warning != null))
    if (type.isOutreach) require(caseId != null)
    val outreachReply = if (containsKey("outreach_reply")) {
        require(type.isOutreach)
        val wire = string("outreach_reply")
        OutreachReply.entries.single { it.wire == wire }
    } else null
    when (type) {
        NotificationType.ReportReply -> require(caseId == null && reportId != null && reply != null)
        NotificationType.AccountWarning, NotificationType.ResponderVerificationDecided -> require(caseId == null && reportId == null && reply == null)
        else -> require(reportId == null && reply == null)
    }
    val status = if (containsKey("eligibility_case_status")) {
        require(type.isEligibilityNotice && caseId == null)
        val wire = string("eligibility_case_status")
        require(wire != CaseStatus.Open.wire)
        eligibilityStatuses.singleOrNull { it.wire == wire } ?: CaseStatus.Unknown
    } else null
    val readAt = nullableString("read_at")?.let(::inboxInstant)
    return InboxEntry(caseUuid(string("id")), type, caseId, reportId, inboxInstant(string("created_at")),
        readAt != null, reply, warning, status, outreachReply)
}

private fun inboxInstant(value: String): Instant {
    require(value.endsWith('Z'))
    return Instant.parse(value)
}

private val inboxFields = setOf("id", "type", "case_id", "report_id", "created_at", "read_at", "report_reply_key")

private val optionalInboxFields = setOf("account_warning_key", "eligibility_case_status", "outreach_reply")
private val eligibilityStatuses = setOf(CaseStatus.Accepted, CaseStatus.InProgress, CaseStatus.Completed, CaseStatus.Cancelled)
