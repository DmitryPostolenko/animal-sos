package animalsos.responder

import animalsos.cases.CaseLifecycleApi
import animalsos.cases.caseUuid
import animalsos.cases.caseVersion
import animalsos.cases.toAssignmentView
import animalsos.cases.toAssignmentsPage
import animalsos.cases.toSafeAssignmentEntry
import animalsos.network.ApiTransport
import io.ktor.http.HttpMethod
import io.ktor.http.HttpStatusCode
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put

internal class HttpCaseAssignmentApi(
    private val transport: ApiTransport,
    lifecycle: CaseLifecycleApi,
) : CaseAssignmentApi, CaseLifecycleApi by lifecycle {
    override suspend fun assignments(ownerId: String, list: AssignmentList, cursor: String?): AssignmentsPage {
        val owner = caseUuid(ownerId)
        val path = when (list) {
            AssignmentList.Active -> "/responder/cases"
            AssignmentList.Accepted -> "/me/cases"
        }
        return transport.authenticatedForOwner(owner) { token ->
            transport.request(path, query = mapOf("scope" to list.wire, "cursor" to cursor), token = token) {
                it.toAssignmentsPage(owner, list)
            }
        }
    }

    override suspend fun assignment(ownerId: String, caseId: String): AssignmentView {
        val id = caseUuid(caseId)
        val owner = caseUuid(ownerId)
        return transport.authenticatedForOwner(owner) { token ->
            transport.request("/cases/$id", token = token) { it.toAssignmentView(owner, id) }
        }
    }

    override suspend fun claim(ownerId: String, caseId: String, version: Long, key: String): AssignmentView {
        val id = caseUuid(caseId)
        val owner = caseUuid(ownerId)
        val command = caseUuid(key)
        return transport.authenticatedForOwner(owner) { token ->
            transport.request(
                "/cases/$id/claim", method = HttpMethod.Post, token = token, idempotencyKey = command,
                version = caseVersion(version),
            ) { it.toAssignmentView(owner, id) }
        }
    }

    override suspend fun release(
        ownerId: String, caseId: String, version: Long, key: String, reason: String,
    ): AssignmentView? {
        val id = caseUuid(caseId)
        val owner = caseUuid(ownerId)
        val command = caseUuid(key)
        val body = buildJsonObject { put("reason", requireNotNull(releaseReason(reason))) }
        return transport.authenticatedForOwner(owner) { token ->
            val response = transport.requestResponse(
                "/cases/$id/release", method = HttpMethod.Post, expectedStatus = HttpStatusCode.OK,
                token = token, body = body, idempotencyKey = command, version = caseVersion(version),
                alternateStatus = HttpStatusCode.NoContent,
            )
            val view = if (response.status == HttpStatusCode.NoContent) null else transport.decode(response) {
                AssignmentView(it.toSafeAssignmentEntry().also { entry -> require(entry.id == id) })
            }
            ReleaseReceipt(view)
        }.view
    }

    private class ReleaseReceipt(val view: AssignmentView?)
}
