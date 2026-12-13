package animalsos.cases

import animalsos.network.ApiTransport
import animalsos.responder.CaseAssignmentApi
import io.ktor.http.HttpMethod
import io.ktor.http.HttpStatusCode
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put

internal class HttpCaseChatApi(
    private val transport: ApiTransport,
    private val cases: CaseApi,
    private val assignments: CaseAssignmentApi,
) : CaseChatApi {
    override suspend fun chatAccess(target: CaseChatTarget): CaseChatAccess? {
        if (target.reporter) return CaseChatAccess(cases.detail(target.caseId, target.ownerId).assignmentId)
        val assignmentId = assignments.assignment(target.ownerId, target.caseId).participant?.detail?.assignmentId ?: return null
        return CaseChatAccess(assignmentId)
    }

    override suspend fun messages(target: CaseChatTarget, cursor: String?, afterCursor: String?): CaseMessagesPage {
        require(cursor == null || afterCursor == null)
        val id = caseUuid(target.caseId)
        return transport.authenticatedForOwner(caseUuid(target.ownerId)) { token ->
            transport.request(
                "/cases/$id/messages", mapOf("cursor" to cursor, "after_cursor" to afterCursor, "limit" to "30"),
                token = token,
            ) { it.toCaseMessagesPage() }
        }
    }

    override suspend fun sendMessage(target: CaseChatTarget, command: CaseMessageCommand): CaseMessage {
        val id = caseUuid(target.caseId)
        val owner = caseUuid(target.ownerId)
        val assignment = caseUuid(command.assignmentId)
        val body = buildJsonObject {
            put("client_message_id", caseUuid(command.clientMessageId))
            put("assignment_id", assignment)
            put("plain_text", command.text)
        }
        return transport.authenticatedForOwner(owner) { token ->
            transport.request(
                "/cases/$id/messages", method = HttpMethod.Post, expectedStatus = HttpStatusCode.Created,
                body = body, token = token, idempotencyKey = caseUuid(command.requestKey),
            ) {
                it.toCaseMessage().also { message ->
                    require(message.assignmentId == assignment && message.senderId == owner && message.text == command.text)
                }
            }
        }
    }
}
