package animalsos.notifications

import animalsos.cases.caseUuid
import animalsos.cases.items
import animalsos.cases.nextCursor
import animalsos.cases.nullableString
import animalsos.cases.string
import kotlinx.serialization.json.JsonObject
import kotlin.time.Instant

internal fun JsonObject.toInboxPage(): InboxPage {
    require(keys == setOf("items", "next_cursor"))
    return InboxPage(items { toInboxEntry() }, nextCursor())
}

internal fun JsonObject.toInboxEntry(): InboxEntry {
    require(keys == inboxFields || keys == inboxFields + "account_warning_key")
    val type = NotificationType.entries.single { it.wire == string("type") }
    val caseId = nullableString("case_id")?.let(::caseUuid)
    val reportId = nullableString("report_id")?.let(::caseUuid)
    val reply = nullableString("report_reply_key")?.let { key -> ReportReply.entries.single { it.wire == key } }
    val warning = if (containsKey("account_warning_key")) nullableString("account_warning_key")?.let { key ->
        AccountWarning.entries.single { it.wire == key }
    } else null
    require((type == NotificationType.AccountWarning) == (warning != null))
    when (type) {
        NotificationType.ReportReply -> require(caseId == null && reportId != null && reply != null)
        NotificationType.AccountWarning, NotificationType.ResponderVerificationDecided -> require(caseId == null && reportId == null && reply == null)
        else -> require(reportId == null && reply == null)
    }
    val readAt = nullableString("read_at")?.let(::inboxInstant)
    return InboxEntry(caseUuid(string("id")), type, caseId, reportId, inboxInstant(string("created_at")), readAt != null, reply, warning)
}

private fun inboxInstant(value: String): Instant {
    require(value.endsWith('Z'))
    return Instant.parse(value)
}

private val inboxFields = setOf("id", "type", "case_id", "report_id", "created_at", "read_at", "report_reply_key")
