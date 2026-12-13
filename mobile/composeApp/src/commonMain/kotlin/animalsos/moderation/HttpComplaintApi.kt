package animalsos.moderation

import animalsos.cases.caseUuid
import animalsos.network.ApiTransport
import animalsos.wire.string
import io.ktor.http.HttpMethod
import io.ktor.http.HttpStatusCode
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put

internal class HttpComplaintApi(
    private val transport: ApiTransport,
) : ComplaintApi {
    override suspend fun submitComplaint(owner: String, subject: ComplaintSubject, reason: ComplaintReason?, explanation: String?, key: String) {
        val id = caseUuid(subject.id)
        val path = when (subject) {
            is ComplaintSubject.Target -> "/reports"
            is ComplaintSubject.Appeal -> "/reports/$id/appeal"
        }
        val body = buildJsonObject {
            if (subject is ComplaintSubject.Target) {
                put("target_type", subject.type.wire)
                put("target_id", id)
                put("reason", requireNotNull(reason).wire)
            } else require(reason == null && !explanation.isNullOrBlank())
            explanation?.let {
                require(it.isNotBlank() && it.count { c -> !c.isLowSurrogate() } <= 1000)
                put("explanation", it)
            }
        }
        transport.authenticatedForOwner(caseUuid(owner)) { token ->
            transport.request(path, method = HttpMethod.Post, expectedStatus = HttpStatusCode.Created,
                body = body, token = token, idempotencyKey = caseUuid(key)) { receipt ->
                require(receipt.keys == setOf("id", "status"))
                caseUuid(receipt.string("id"))
                require(receipt.string("status") in setOf("pending_review", "resolved", "dismissed"))
            }
        }
    }
}
