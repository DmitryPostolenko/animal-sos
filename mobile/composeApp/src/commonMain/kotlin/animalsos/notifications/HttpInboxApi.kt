package animalsos.notifications

import animalsos.auth.AuthApiError
import animalsos.cases.caseUuid
import animalsos.cases.toAssignmentView
import animalsos.cases.toOwnerDetail
import animalsos.network.ApiTransport
import animalsos.responder.supportsInbox
import animalsos.wire.string
import io.ktor.http.HttpMethod
import io.ktor.http.HttpStatusCode
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put

private val outreachHeaders = mapOf("X-Animal-SOS-Outreach" to "true")

internal class HttpInboxApi(
    private val transport: ApiTransport,
) : InboxApi {
    override suspend fun notification(ownerId: String, notificationId: String) =
        transport.authenticatedForOwner(caseUuid(ownerId)) { token ->
            val id = caseUuid(notificationId)
            transport.request("/notifications/$id", token = token,
                requestHeaders = outreachHeaders + ("X-Animal-SOS-Include-Case-Status" to "true"),
            ) { json -> json.toInboxEntry().also { require(it.id == id) } }
        }

    override suspend fun notifications(ownerId: String, cursor: String?): InboxPage =
        transport.authenticatedForOwner(caseUuid(ownerId)) { token ->
            transport.request("/notifications", query = mapOf("cursor" to cursor), token = token,
                requestHeaders = outreachHeaders,
            ) { it.toInboxPage() }
        }

    override suspend fun replyToOutreach(ownerId: String, notificationId: String, reply: OutreachReply) {
        val id = caseUuid(notificationId)
        transport.authenticatedForOwner(caseUuid(ownerId)) { token ->
            transport.requestResponse("/notifications/$id/reply", method = HttpMethod.Post,
                expectedStatus = HttpStatusCode.NoContent, token = token,
                body = buildJsonObject { put("reply", reply.wire) },
            )
        }
    }

    override suspend fun markNotificationRead(ownerId: String, notificationId: String) {
        val id = caseUuid(notificationId)
        transport.authenticatedForOwner(caseUuid(ownerId)) { token ->
            transport.requestResponse("/notifications/$id/read", method = HttpMethod.Post, expectedStatus = HttpStatusCode.NoContent,
                token = token)
        }
    }

    override suspend fun notificationCaseRoute(ownerId: String, caseId: String, type: NotificationType): InboxCaseRoute {
        val owner = caseUuid(ownerId)
        val id = caseUuid(caseId)
        return transport.authenticatedForOwner(owner) { token ->
            val route = transport.request("/cases/$id", token = token) { json ->
                if (json["reporter_id"] != null && caseUuid(json.string("reporter_id")) == owner) {
                    require(json.toOwnerDetail(owner).summary.id == id)
                    InboxCaseRoute.Reporter
                } else {
                    val assignment = json.toAssignmentView(owner, id)
                    InboxCaseRoute.Responder.takeIf { assignment.supportsInbox(type.isEligibilityNotice) }
                }
            }
            // A public projection is still accessible by map, but does not renew inbox access.
            route ?: throw AuthApiError(404, null, null)
        }
    }
}
