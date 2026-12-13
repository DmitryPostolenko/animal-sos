package animalsos.cases

import animalsos.network.ApiTransport
import animalsos.wire.primitive
import animalsos.wire.string
import io.ktor.http.HttpMethod
import io.ktor.http.HttpStatusCode
import kotlinx.serialization.json.boolean
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.jsonArray
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.put

internal class HttpCaseBlockApi(
    private val transport: ApiTransport,
) : CaseBlockApi {
    override suspend fun block(ownerId: String, targetId: String, key: String) {
        val owner = caseUuid(ownerId)
        val target = caseUuid(targetId)
        val requestKey = caseUuid(key)
        require(owner != target)
        transport.authenticatedForOwner(owner) { token ->
            transport.request(
                "/blocks", method = HttpMethod.Post, token = token, idempotencyKey = requestKey,
                body = buildJsonObject { put("blocked_user_id", target) },
            ) { json ->
                require(json.keys == setOf("blocked", "affected_cases") && json.primitive("blocked").boolean)
                json.getValue("affected_cases").jsonArray.forEach { element ->
                    val item = element.jsonObject
                    require(item.keys == setOf("id", "status"))
                    caseUuid(item.string("id"))
                    val status = item.string("status")
                    require(CaseStatus.entries.any { it != CaseStatus.Unknown && it.wire == status })
                }
            }
        }
    }

    override suspend fun unblock(ownerId: String, targetId: String, key: String) {
        val owner = caseUuid(ownerId)
        val target = caseUuid(targetId)
        val requestKey = caseUuid(key)
        require(owner != target)
        transport.authenticatedForOwner(owner) { token ->
            transport.requestResponse(
                "/blocks/$target", method = HttpMethod.Delete, token = token,
                expectedStatus = HttpStatusCode.NoContent, idempotencyKey = requestKey,
            )
        }
    }
}
