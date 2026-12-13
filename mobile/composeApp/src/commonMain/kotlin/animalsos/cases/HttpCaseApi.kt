package animalsos.cases

import animalsos.auth.DocumentVersions

import animalsos.moderation.ComplaintApi
import animalsos.moderation.ComplaintSubject
import animalsos.moderation.ComplaintReason
import animalsos.media.photos
import animalsos.auth.AuthApiError
import animalsos.auth.SessionRepository
import animalsos.auth.parseObject
import animalsos.drafts.Draft
import animalsos.drafts.DraftAnimal
import animalsos.drafts.DraftSituation
import animalsos.location.GeoPoint
import animalsos.notifications.InboxApi
import animalsos.notifications.InboxCaseRoute
import animalsos.notifications.InboxPage
import animalsos.notifications.NotificationType
import animalsos.notifications.toInboxEntry
import animalsos.notifications.toInboxPage
import animalsos.push.DeviceApi
import animalsos.responder.AssignmentList
import animalsos.responder.AssignmentView
import animalsos.responder.AssignmentsPage
import animalsos.responder.CaseAssignmentApi
import animalsos.responder.EligibleCasesPage
import animalsos.responder.ResponderApi
import animalsos.responder.ResponderApplication
import animalsos.responder.ResponderProfile
import animalsos.responder.ResponderProfilePatch
import animalsos.responder.releaseReason
import animalsos.responder.supportsInbox
import animalsos.responder.toApplicationBody
import animalsos.responder.toEligibleCasesPage
import animalsos.responder.toProfile
import animalsos.responder.toProfilePatchBody
import io.ktor.client.HttpClient
import io.ktor.client.plugins.timeout
import io.ktor.client.request.accept
import io.ktor.client.request.bearerAuth
import io.ktor.client.request.header
import io.ktor.client.request.parameter
import io.ktor.client.request.request
import io.ktor.client.request.setBody
import io.ktor.client.statement.HttpResponse
import io.ktor.client.statement.bodyAsText
import io.ktor.http.ContentType
import io.ktor.http.HttpHeaders
import io.ktor.http.HttpMethod
import io.ktor.http.HttpStatusCode
import io.ktor.http.contentType
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonNull
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.boolean
import kotlinx.serialization.json.contentOrNull
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.double
import kotlinx.serialization.json.int
import kotlinx.serialization.json.jsonArray
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import kotlinx.serialization.json.long
import kotlinx.serialization.json.longOrNull
import kotlinx.serialization.json.put
import kotlin.math.roundToInt
import kotlin.time.Instant
import kotlin.uuid.Uuid

internal class HttpCaseApi(
    private val client: HttpClient,
    private val baseUrl: String,
    private val sessions: SessionRepository,
) : CaseApi, ResponderApi, CaseAssignmentApi, CaseChatApi, CaseBlockApi, ComplaintApi, InboxApi, DeviceApi {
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
        sessions.authenticatedForOwner(caseUuid(owner)) { token ->
            request(path, method = HttpMethod.Post, expectedStatus = HttpStatusCode.Created,
                body = body, token = token, idempotencyKey = caseUuid(key)) { receipt ->
                require(receipt.keys == setOf("id", "status"))
                caseUuid(receipt.string("id"))
                require(receipt.string("status") in setOf("pending_review", "resolved", "dismissed"))
            }
        }
    }

    override suspend fun registerDevice(owner: String, installation: String, platform: String, token: String, locale: String): String =
        sessions.authenticatedForOwner(caseUuid(owner)) { access ->
            request("/devices", method = HttpMethod.Post, token = access, body = buildJsonObject {
                put("device_id", caseUuid(installation))
                put("platform", platform)
                put("provider_token", token)
                put("locale", locale)
            }) { json ->
                require(json.keys == setOf("id", "device_id", "platform", "locale", "state", "updated_at"))
                require(json.string("device_id") == installation && json.string("platform") == platform &&
                    json.string("locale") == locale && json.string("state") == "active")
                caseUuid(json.string("id"))
            }
        }

    override suspend fun removeDevice(owner: String, binding: String) {
        sessions.authenticatedForOwner(caseUuid(owner)) { token ->
            requestResponse("/devices/${caseUuid(binding)}", method = HttpMethod.Delete,
                expectedStatus = HttpStatusCode.NoContent, token = token)
        }
    }

    override suspend fun notification(ownerId: String, notificationId: String) =
        sessions.authenticatedForOwner(caseUuid(ownerId)) { token ->
            val id = caseUuid(notificationId)
            request("/notifications/$id", token = token,
                requestHeaders = mapOf("X-Animal-SOS-Include-Case-Status" to "true"),
            ) { json -> json.toInboxEntry().also { require(it.id == id) } }
        }

    override suspend fun notifications(ownerId: String, cursor: String?): InboxPage =
        sessions.authenticatedForOwner(caseUuid(ownerId)) { token ->
            request("/notifications", query = mapOf("cursor" to cursor), token = token) { it.toInboxPage() }
        }

    override suspend fun markNotificationRead(ownerId: String, notificationId: String) {
        val id = caseUuid(notificationId)
        sessions.authenticatedForOwner(caseUuid(ownerId)) { token ->
            requestResponse("/notifications/$id/read", method = HttpMethod.Post, expectedStatus = HttpStatusCode.NoContent,
                token = token)
        }
    }

    override suspend fun notificationCaseRoute(ownerId: String, caseId: String, type: NotificationType): InboxCaseRoute {
        val owner = caseUuid(ownerId)
        val id = caseUuid(caseId)
        return sessions.authenticatedForOwner(owner) { token ->
            val route = request("/cases/$id", token = token) { json ->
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

    override suspend fun block(ownerId: String, targetId: String, key: String) {
        val owner = caseUuid(ownerId)
        val target = caseUuid(targetId)
        val requestKey = caseUuid(key)
        require(owner != target)
        sessions.authenticatedForOwner(owner) { token ->
            request(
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
        sessions.authenticatedForOwner(owner) { token ->
            requestResponse(
                "/blocks/$target", method = HttpMethod.Delete, token = token,
                expectedStatus = HttpStatusCode.NoContent, idempotencyKey = requestKey,
            )
        }
    }

    override suspend fun configuration(): CaseConfiguration = request("/config") { json ->
        val terms = json["terms_version"]?.jsonPrimitive?.contentOrNull
        val privacy = json["privacy_version"]?.jsonPrimitive?.contentOrNull
        CaseConfiguration(
            reportsEnabled = json.getValue("flags").jsonObject.primitive("reports_enabled").boolean,
            mediaUploadEnabled = json.getValue("flags").jsonObject["media_upload_enabled"]?.jsonPrimitive?.boolean == true,
            ugcRulesVersion = json.string("ugc_rules_version").also { require(it.isNotBlank()) },
            documents = if (terms != null && privacy != null) DocumentVersions(terms, privacy) else null,
        )
    }

    override suspend fun publish(draft: Draft): CaseDetail {
        val ownerId = caseUuid(requireNotNull(draft.ownerId))
        val clientRequestId = caseUuid(draft.clientRequestId)
        val body = draft.createRequest(clientRequestId)
        return sessions.authenticatedForOwner(ownerId) { token ->
            request(
                "/cases",
                method = HttpMethod.Post,
                expectedStatus = HttpStatusCode.Created,
                body = body,
                token = token,
                idempotencyKey = clientRequestId,
            ) { it.toOwnerDetail(ownerId) }
        }
    }

    override suspend fun nearby(viewport: CaseViewport?, cursor: String?, filters: NearbyFilters): CasesPage {
        val bbox = viewport?.run { listOf(west, south, east, north).joinToString(",") }
        val query = mapOf(
            "bbox" to bbox,
            "cursor" to cursor,
            "animal_type" to filters.animal?.wire,
            "status" to filters.status?.wire,
            "situation" to filters.situation?.wire,
        )
        return request("/cases", query = query) { json ->
            CasesPage(json.items { toPublicSummary() }, json.nextCursor())
        }
    }

    override suspend fun reported(ownerId: String, cursor: String?): CasesPage {
        val expectedOwner = caseUuid(ownerId)
        return sessions.authenticatedForOwner(expectedOwner) { token ->
            request("/me/cases", mapOf("scope" to "reported", "cursor" to cursor), token = token) { json ->
                require(json.string("scope") == "reported")
                CasesPage(
                    items = json.items {
                        requireOwner(expectedOwner)
                        toSummary()
                    },
                    nextCursor = json.nextCursor(),
                )
            }
        }
    }

    override suspend fun detail(caseId: String, ownerId: String?): CaseDetail {
        val id = caseUuid(caseId)
        if (ownerId == null) {
            // Even a signed-in client must use an anonymous request for the public projection.
            return request("/cases/$id") { json ->
                CaseDetail(summary = json.toPublicSummary().also { require(it.id == id) })
            }
        }
        val expectedOwner = caseUuid(ownerId)
        return sessions.authenticatedForOwner(expectedOwner) { token ->
            request("/cases/$id", token = token) { json ->
                json.toOwnerDetail(expectedOwner).also { require(it.summary.id == id) }
            }
        }
    }

    override suspend fun possibleDuplicates(animal: DraftAnimal, point: GeoPoint, cursor: String?): CasesPage {
        // Keep precise draft coordinates out of the request URL.
        val near = listOf(point.lon, point.lat).joinToString(",") { coordinate ->
            ((coordinate * 500).roundToInt() * 2 / 1000.0).toString()
        }
        val query = mapOf("animal_type" to animal.wire, "near" to near, "cursor" to cursor)
        return request("/cases/possible-duplicates", query) { json ->
            val candidates = json.items {
                toPublicSummary().also {
                    require(it.animalType == animal && it.status == CaseStatus.Open && it.approximatePoint != null)
                }
            }
            CasesPage(candidates, json.nextCursor())
        }
    }

    override suspend fun setFollow(caseId: String, ownerId: String, following: Boolean, key: String?) {
        val id = caseUuid(caseId)
        val owner = caseUuid(ownerId)
        val idempotencyKey = if (following) caseUuid(requireNotNull(key)) else null
        sessions.authenticatedForOwner(owner) { token ->
            requestResponse(
                "/cases/$id/follow",
                method = if (following) HttpMethod.Post else HttpMethod.Delete,
                expectedStatus = HttpStatusCode.NoContent,
                token = token,
                idempotencyKey = idempotencyKey,
            )
            Unit
        }
    }

    override suspend fun addObservation(caseId: String, ownerId: String, key: String, observation: CaseObservation) {
        val id = caseUuid(caseId)
        val owner = caseUuid(ownerId)
        val operationId = caseUuid(key)
        val body = buildJsonObject {
            put("observed_at", observation.observedAt.toString())
            put("observations", JsonArray(observation.observations.map { it.wire }.sorted().map { JsonPrimitive(it) }))
            observation.privateNote.takeIf { it.isNotEmpty() }?.let { put("private_note", it) }
        }
        sessions.authenticatedForOwner(owner) { token ->
            request(
                "/cases/$id/observations",
                method = HttpMethod.Post,
                expectedStatus = HttpStatusCode.Created,
                body = body,
                token = token,
                idempotencyKey = operationId,
            ) { receipt ->
                require(receipt.keys == setOf("id", "case_id", "created_at"))
                require(caseUuid(receipt.string("case_id")) == id)
                caseUuid(receipt.string("id"))
                Instant.parse(receipt.string("created_at"))
            }
        }
    }

    override suspend fun regions(cursor: String?): RegionsPage =
        request("/regions", mapOf("cursor" to cursor)) { json ->
            RegionsPage(
                items = json.items {
                    ServiceRegion(
                        id = caseUuid(string("id")),
                        name = string("name"),
                        enabled = primitive("enabled").boolean,
                        timezone = string("timezone"),
                    )
                },
                nextCursor = json.nextCursor(),
            )
        }

    override suspend fun contacts(regionId: String, cursor: String?): ContactsPage {
        val id = caseUuid(regionId)
        return request("/regional-contacts", mapOf("region_id" to id, "cursor" to cursor)) { json ->
            ContactsPage(json.items { toRegionalContact(id) }, json.nextCursor())
        }
    }

    override suspend fun profile(ownerId: String): ResponderProfile {
        val owner = caseUuid(ownerId)
        return sessions.authenticatedForOwner(owner) { token ->
            request("/me/responder-profile", token = token) { it.toProfile(owner) }
        }
    }

    override suspend fun apply(ownerId: String, key: String, application: ResponderApplication): ResponderProfile {
        val owner = caseUuid(ownerId)
        val command = caseUuid(key)
        val body = application.toApplicationBody()
        return sessions.authenticatedForOwner(owner) { token ->
            request(
                "/responders/application",
                method = HttpMethod.Post,
                expectedStatus = HttpStatusCode.Created,
                body = body,
                token = token,
                idempotencyKey = command,
            ) { it.toProfile(owner) }
        }
    }

    override suspend fun update(ownerId: String, key: String, changes: ResponderProfilePatch): ResponderProfile {
        val owner = caseUuid(ownerId)
        val command = caseUuid(key)
        val body = changes.toProfilePatchBody()
        return sessions.authenticatedForOwner(owner) { token ->
            request(
                "/me/responder-profile",
                method = HttpMethod.Patch,
                body = body,
                token = token,
                idempotencyKey = command,
            ) { it.toProfile(owner) }
        }
    }

    override suspend fun eligibleCases(ownerId: String, cursor: String?): EligibleCasesPage {
        val owner = caseUuid(ownerId)
        return sessions.authenticatedForOwner(owner) { token ->
            request(
                "/responder/cases",
                query = mapOf("scope" to "eligible", "cursor" to cursor),
                token = token,
            ) { it.toEligibleCasesPage() }
        }
    }

    override suspend fun assignments(ownerId: String, list: AssignmentList, cursor: String?): AssignmentsPage {
        val owner = caseUuid(ownerId)
        val path = when (list) {
            AssignmentList.Active -> "/responder/cases"
            AssignmentList.Accepted -> "/me/cases"
        }
        return sessions.authenticatedForOwner(owner) { token ->
            request(path, query = mapOf("scope" to list.wire, "cursor" to cursor), token = token) {
                it.toAssignmentsPage(owner, list)
            }
        }
    }

    override suspend fun assignment(ownerId: String, caseId: String): AssignmentView {
        val id = caseUuid(caseId)
        val owner = caseUuid(ownerId)
        return sessions.authenticatedForOwner(owner) { token ->
            request("/cases/$id", token = token) { it.toAssignmentView(owner, id) }
        }
    }

    override suspend fun claim(ownerId: String, caseId: String, version: Long, key: String): AssignmentView {
        val id = caseUuid(caseId)
        val owner = caseUuid(ownerId)
        val command = caseUuid(key)
        return sessions.authenticatedForOwner(owner) { token ->
            request(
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
        return sessions.authenticatedForOwner(owner) { token ->
            val response = requestResponse(
                "/cases/$id/release", method = HttpMethod.Post, expectedStatus = HttpStatusCode.OK,
                token = token, body = body, idempotencyKey = command, version = caseVersion(version),
                alternateStatus = HttpStatusCode.NoContent,
            )
            val view = if (response.status == HttpStatusCode.NoContent) null else decode(response) {
                AssignmentView(it.toSafeAssignmentEntry().also { entry -> require(entry.id == id) })
            }
            ReleaseReceipt(view)
        }.view
    }

    private class ReleaseReceipt(val view: AssignmentView?)

    override suspend fun chatAccess(target: CaseChatTarget): CaseChatAccess? {
        if (target.reporter) return CaseChatAccess(detail(target.caseId, target.ownerId).assignmentId)
        val assignmentId = assignment(target.ownerId, target.caseId).participant?.detail?.assignmentId ?: return null
        return CaseChatAccess(assignmentId)
    }

    override suspend fun messages(target: CaseChatTarget, cursor: String?, afterCursor: String?): CaseMessagesPage {
        require(cursor == null || afterCursor == null)
        val id = caseUuid(target.caseId)
        return sessions.authenticatedForOwner(caseUuid(target.ownerId)) { token ->
            request(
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
        return sessions.authenticatedForOwner(owner) { token ->
            request(
                "/cases/$id/messages", method = HttpMethod.Post, expectedStatus = HttpStatusCode.Created,
                body = body, token = token, idempotencyKey = caseUuid(command.requestKey),
            ) {
                it.toCaseMessage().also { message ->
                    require(message.assignmentId == assignment && message.senderId == owner && message.text == command.text)
                }
            }
        }
    }

    override suspend fun events(caseId: String, ownerId: String?, cursor: String?): CaseEventsPage {
        val id = caseUuid(caseId)
        val path = "/cases/$id/events"
        val query = mapOf("cursor" to cursor)
        if (ownerId == null) {
            return request(path, query) { it.toCaseEventsPage().also { page -> require(!page.privateView) } }
        }
        return sessions.authenticatedForOwner(caseUuid(ownerId)) { token ->
            request(path, query, token = token) { it.toCaseEventsPage() }
        }
    }

    override suspend fun editCase(
        ownerId: String, caseId: String, version: Long, key: String, edit: ReporterEdit,
    ): CaseDetail {
        val owner = caseUuid(ownerId)
        val id = caseUuid(caseId)
        return sessions.authenticatedForOwner(owner) { token ->
            request(
                "/cases/$id", method = HttpMethod.Patch, token = token, version = caseVersion(version),
                idempotencyKey = caseUuid(key), body = edit.toPatch(),
            ) { it.toOwnerDetail(owner).also { result -> require(result.summary.id == id) } }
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
        return sessions.authenticatedForOwner(owner) { token ->
            val response = requestResponse(
                "/cases/$id/${action.path}", method = HttpMethod.Post, token = token,
                expectedStatus = if (review) HttpStatusCode.Accepted else HttpStatusCode.OK,
                alternateStatus = HttpStatusCode.Accepted.takeIf { action is CaseAction.Cancel },
                idempotencyKey = command, version = caseVersion(version), body = action.toBody(),
            )
            decode(response) { json ->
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

    internal suspend fun <T> request(
        path: String,
        query: Map<String, String?> = emptyMap(),
        method: HttpMethod = HttpMethod.Get,
        expectedStatus: HttpStatusCode = HttpStatusCode.OK,
        body: JsonObject? = null,
        token: String? = null,
        idempotencyKey: String? = null,
        version: Long? = null,
        requestHeaders: Map<String, String> = emptyMap(),
        timeoutMillis: Long? = null,
        decode: (JsonObject) -> T,
    ): T {
        val response = requestResponse(path, query, method, expectedStatus, body, token, idempotencyKey, version,
            requestHeaders = requestHeaders, timeoutMillis = timeoutMillis,
        )
        return decode(response, decode)
    }

    private suspend fun <T> decode(response: HttpResponse, parse: (JsonObject) -> T): T {
        val payload = response.bodyAsText()
        return try {
            parse(parseObject(payload))
        } catch (_: Exception) {
            throw CaseResponseError()
        }
    }

    internal suspend fun requestResponse(
        path: String,
        query: Map<String, String?> = emptyMap(),
        method: HttpMethod,
        expectedStatus: HttpStatusCode,
        body: JsonObject? = null,
        token: String? = null,
        idempotencyKey: String? = null,
        version: Long? = null,
        alternateStatus: HttpStatusCode? = null,
        requestHeaders: Map<String, String> = emptyMap(),
        timeoutMillis: Long? = null,
    ): HttpResponse {
        val response = client.request("$baseUrl/api/v1$path") {
            this.method = method
            if (timeoutMillis != null) timeout {
                requestTimeoutMillis = timeoutMillis
                socketTimeoutMillis = timeoutMillis
            }
            accept(ContentType.Application.Json)
            header(HttpHeaders.CacheControl, "no-store")
            query.forEach { (name, value) -> parameter(name, value) }
            token?.let { bearerAuth(it) }
            idempotencyKey?.let { header("Idempotency-Key", it) }
            version?.let { header(HttpHeaders.IfMatch, "\"$it\"") }
            requestHeaders.forEach { (name, value) -> header(name, value) }
            if (body != null) {
                contentType(ContentType.Application.Json)
                setBody(body.toString())
            }
        }
        val status = response.status.value
        if (status != expectedStatus.value && status != alternateStatus?.value) {
            if (status in 200..299) throw CaseResponseError()
            val payload = response.bodyAsText()
            val error = runCatching { parseObject(payload).getValue("error").jsonObject }.getOrNull()
            val code = runCatching { error?.nullableString("code") }.getOrNull()
                ?.takeIf(errorCodePattern::matches)
            val retry = response.headers[HttpHeaders.RetryAfter]?.toLongOrNull()?.takeIf { it > 0 }
                ?: runCatching { error?.primitive("retry_after_seconds")?.longOrNull }.getOrNull()?.takeIf { it > 0 }
            throw AuthApiError(status, code, retry)
        }
        return response
    }
}

private val errorCodePattern = Regex("[A-Z][A-Z0-9_]{0,63}")

internal val publicCaseFields = setOf(
    "id", "animal_type", "situation", "status", "observed_at", "updated_at", "approximate_point", "district",
)

private val locationSources = setOf("gps", "manual", "address")

private val operatingTimePattern = Regex("([01][0-9]|2[0-3]):[0-5][0-9]")

internal fun caseUuid(value: String): String {
    require(value.length == 36)
    return Uuid.parse(value).toString()
}

private fun Draft.createRequest(clientRequestId: String): JsonObject {
    require(location.isConfirmed)
    val point = requireNotNull(location.confirmedPoint)
    val rulesVersion = requireNotNull(ugcRulesVersion)
    require(rulesVersion.isNotBlank())

    return buildJsonObject {
        put("client_request_id", clientRequestId)
        put("animal_type", animalType.wire)
        put("situation", situation.wire)
        put("urgency", urgency.wire)
        put("observations", JsonArray(observations.map { it.wire }.sorted().map { JsonPrimitive(it) }))
        put("observed_at", Instant.fromEpochMilliseconds(observedAtEpochMillis).toString())
        put("location", buildJsonObject {
            put("lat", point.lat)
            put("lon", point.lon)
            put("source", location.source.wire)
            location.accuracyMeters?.let { put("accuracy_m", it) }
            put("confirmed", true)
        })
        put("private_landmark", privateLandmark.takeIf { it.isNotEmpty() })
        put("description", description.takeIf { it.isNotEmpty() })
        put("reporter_is_nearby", reporterIsNearby)
        put("ugc_rules_version", rulesVersion)
    }
}

internal fun JsonObject.toPublicSummary(): CaseSummary {
    require(keys == publicCaseFields)
    return toSummary().also {
        require(it.status != CaseStatus.Completed && it.status != CaseStatus.Cancelled)
    }
}

internal fun JsonObject.toSummary(): CaseSummary {
    val animal = string("animal_type")
    val situation = string("situation")
    val status = string("status")
    return CaseSummary(
        id = caseUuid(string("id")),
        animalType = DraftAnimal.entries.firstOrNull { it.wire == animal } ?: DraftAnimal.Unknown,
        situation = DraftSituation.entries.firstOrNull { it.wire == situation } ?: DraftSituation.Unknown,
        status = CaseStatus.entries.firstOrNull { it.wire == status } ?: CaseStatus.Unknown,
        observedAt = Instant.parse(string("observed_at")),
        updatedAt = Instant.parse(string("updated_at")),
        approximatePoint = nullableObject("approximate_point")?.let {
            require(it.keys == setOf("lat", "lon"))
            it.toPoint()
        },
        district = nullableString("district"),
    )
}

private fun JsonObject.requireOwner(expectedOwner: String) {
    require(caseUuid(string("reporter_id")) == expectedOwner)
}

private fun JsonObject.toOwnerDetail(expectedOwner: String): CaseDetail {
    requireOwner(expectedOwner)
    val detail = toParticipantDetail().copy(
        hasReporterPhone = "reporter_phone" in this && nullableString("reporter_phone") != null,
        assignedResponderId = nullableObject("assignment")?.let { assignment ->
            caseUuid(assignment.string("responder_id")).also { require(it != expectedOwner) }
        },
    )
    if (detail.summary.status != CaseStatus.Completed) return detail
    return detail.copy(outcomeNote = nullableString("outcome_note"))
}

internal fun caseVersion(value: Long): Long = value.also { require(it in 1L..9_007_199_254_740_991L) }

internal fun JsonObject.toParticipantDetail(): CaseDetail {
    val responseState = string("response_state")
    val summary = toSummary()
    return CaseDetail(
        summary = summary,
        description = nullableString("description"),
        exactPoint = nullableObject("location")?.toExactPoint(),
        version = caseVersion(primitive("version").long),
        privateLandmark = nullableString("private_landmark"),
        reporterIsNearby = this["reporter_is_nearby"]?.jsonPrimitive?.boolean,
        closure = if (summary.status.terminal) toClosure() else null,
        assignmentId = nullableObject("assignment")?.let {
            require(summary.status.assigned)
            caseUuid(it.string("id"))
        },
        regionId = caseUuid(string("region_id")),
        photos = photos(),
        responseState = CaseResponseState.entries.first { it.wire == responseState },
    )
}

private fun JsonObject.toRegionalContact(expectedRegion: String): RegionalContact {
    require(caseUuid(string("region_id")) == expectedRegion)
    val verification = string("verification_status")
    require(verification == "current" || verification == "expired")
    return RegionalContact(
        id = caseUuid(string("id")),
        name = string("name"),
        organizationName = nullableString("organization_name"),
        phone = nullableString("phone"),
        url = nullableString("url"),
        hours = getValue("hours").jsonArray.map { it.jsonObject.toOperatingHoursInterval() },
        isExpired = verification == "expired",
        isOperator = this["category"] != null && string("category") == "operator",
        expiresAt = Instant.parse(string("expires_at")),
    )
}

private fun JsonObject.toOperatingHoursInterval(): OperatingHoursInterval {
    val day = primitive("day_of_week").int
    val opens = string("opens_at")
    val closes = string("closes_at")
    require(day in 1..7)
    require(operatingTimePattern.matches(opens))
    require(closes == "24:00" || operatingTimePattern.matches(closes))
    require(closes > opens)
    return OperatingHoursInterval(day, opens, closes)
}

internal fun JsonObject.toPoint(): GeoPoint = GeoPoint(primitive("lat").double, primitive("lon").double)

private fun JsonObject.toExactPoint(): GeoPoint {
    require(string("source") in locationSources)
    if (getValue("accuracy_m") != JsonNull) {
        val accuracy = primitive("accuracy_m").double
        require(accuracy.isFinite() && accuracy >= 0)
    }
    return toPoint()
}

internal fun JsonObject.primitive(name: String): JsonPrimitive = getValue(name).jsonPrimitive.also {
    require(it != JsonNull && !it.isString)
}

internal fun JsonObject.string(name: String): String = requireNotNull(nullableString(name))

internal fun JsonObject.nullableString(name: String): String? {
    val value = getValue(name).jsonPrimitive
    if (value == JsonNull) return null
    require(value.isString)
    return value.content
}

internal fun JsonObject.nullableObject(name: String): JsonObject? = getValue(name).let {
    if (it == JsonNull) null else it.jsonObject
}

internal fun JsonObject.nextCursor(): String? = nullableString("next_cursor")?.also {
    require(it.length in 1..1024)
}

internal fun <T> JsonObject.items(decode: JsonObject.() -> T): List<T> {
    val items = getValue("items").jsonArray
    require(items.size <= 100)
    return items.map { it.jsonObject.decode() }
}
