package animalsos.cases

import animalsos.wire.items
import animalsos.wire.nextCursor
import animalsos.wire.string
import kotlin.time.Instant
import kotlinx.serialization.json.JsonObject

internal interface CaseChatApi {
    suspend fun chatAccess(target: CaseChatTarget): CaseChatAccess?
    suspend fun messages(target: CaseChatTarget, cursor: String? = null, afterCursor: String? = null): CaseMessagesPage
    suspend fun sendMessage(target: CaseChatTarget, command: CaseMessageCommand): CaseMessage
}

internal data class CaseChatTarget(val ownerId: String, val caseId: String, val reporter: Boolean)

// A reporter can read their permitted history with no current assignment.
internal data class CaseChatAccess(val assignmentId: String?, val assignmentOnHold: Boolean = false)

internal val CaseDetail.reporterChatAccess: CaseChatAccess
    get() = CaseChatAccess(assignmentId, assignmentOnHold)

internal data class CaseMessage(
    val id: String,
    val senderId: String,
    val assignmentId: String,
    val text: String,
    val sentAt: Instant,
) {
    override fun toString(): String = "CaseMessage"
}

internal data class CaseMessagesPage(
    val items: List<CaseMessage>,
    val nextCursor: String?,
    val afterCursor: String,
) {
    override fun toString(): String = "CaseMessagesPage"
}

internal class CaseMessageCommand(
    val assignmentId: String,
    val clientMessageId: String,
    val requestKey: String,
    val text: String,
) {
    init {
        require(messageText(text) == text)
    }

    override fun toString(): String = "CaseMessageCommand"
}

internal const val CaseMessageLimit = 2000

internal fun messageLength(text: String): Int = text.count { !it.isLowSurrogate() }

internal fun messageText(text: String): String? =
    text.trim().takeIf { messageLength(it) in 1..CaseMessageLimit }

internal fun JsonObject.toCaseMessagesPage(): CaseMessagesPage {
    require(keys == setOf("items", "next_cursor", "after_cursor"))
    return CaseMessagesPage(
        items { toCaseMessage() },
        nextCursor(),
        string("after_cursor").also { require(it.length in 1..1024) },
    )
}

internal fun JsonObject.toCaseMessage(): CaseMessage {
    require(keys == setOf("id", "sender_id", "assignment_id", "plain_text", "sent_at"))
    return CaseMessage(
        id = caseUuid(string("id")),
        senderId = caseUuid(string("sender_id")),
        assignmentId = caseUuid(string("assignment_id")),
        text = string("plain_text").also { require(messageLength(it) in 1..CaseMessageLimit) },
        sentAt = Instant.parse(string("sent_at")),
    )
}
