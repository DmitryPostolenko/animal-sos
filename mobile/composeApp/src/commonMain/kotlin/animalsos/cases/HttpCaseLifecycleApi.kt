package animalsos.cases

import animalsos.network.ApiTransport
import io.ktor.http.HttpMethod
import io.ktor.http.HttpStatusCode

internal class HttpCaseLifecycleApi(
    private val transport: ApiTransport,
) : CaseLifecycleApi {
    override suspend fun events(caseId: String, ownerId: String?, cursor: String?): CaseEventsPage {
        val id = caseUuid(caseId)
        val path = "/cases/$id/events"
        val query = mapOf("cursor" to cursor)
        if (ownerId == null) {
            return transport.request(path, query) { it.toCaseEventsPage().also { page -> require(!page.privateView) } }
        }
        return transport.authenticatedForOwner(caseUuid(ownerId)) { token ->
            transport.request(path, query, token = token) { it.toCaseEventsPage() }
        }
    }

    override suspend fun mutate(
        ownerId: String, caseId: String, version: Long, key: String, action: CaseAction, reporter: Boolean,
    ): CaseActionResult {
        val owner = caseUuid(ownerId)
        val id = caseUuid(caseId)
        val command = caseUuid(key)
        val review = action is CaseAction.RequestReopening
        require(if (reporter) action !is CaseAction.Progress else action is CaseAction.Progress || action is CaseAction.Complete)
        return transport.authenticatedForOwner(owner) { token ->
            val response = transport.requestResponse(
                "/cases/$id/${action.path}", method = HttpMethod.Post, token = token,
                expectedStatus = if (review) HttpStatusCode.Accepted else HttpStatusCode.OK,
                alternateStatus = HttpStatusCode.Accepted.takeIf { action is CaseAction.Cancel },
                idempotencyKey = command, version = caseVersion(version), body = action.toBody(),
            )
            transport.decode(response) { json ->
                when {
                    response.status == HttpStatusCode.Accepted -> CaseActionResult.Review(
                        json.toCaseReviewReceipt(id, if (review) CaseReviewType.Reopening else CaseReviewType.Cancellation),
                    )
                    reporter -> CaseActionResult.Reported(json.toOwnerDetail(owner).also { require(it.summary.id == id) })
                    else -> CaseActionResult.Assigned(json.toAssignmentView(owner, id).also {
                        if (action is CaseAction.Complete) require(it.participant == null && it.entry.closure != null)
                    })
                }
            }
        }
    }
}
