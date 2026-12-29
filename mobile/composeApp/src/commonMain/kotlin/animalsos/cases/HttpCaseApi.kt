package animalsos.cases

import animalsos.report.toGeocodingConfig
import animalsos.auth.AuthApiError
import animalsos.auth.DocumentVersions
import animalsos.drafts.Draft
import animalsos.drafts.DraftAnimal
import animalsos.location.GeoPoint
import animalsos.network.ApiTransport
import animalsos.wire.items
import animalsos.wire.nextCursor
import animalsos.wire.primitive
import animalsos.wire.string
import io.ktor.http.HttpMethod
import io.ktor.http.HttpStatusCode
import kotlin.math.roundToInt
import kotlin.time.Instant
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.boolean
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.contentOrNull
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import kotlinx.serialization.json.put

internal class CaseSessionFailure(val retryAfterSeconds: Long?) : Exception()

internal class HttpCaseApi(
    private val transport: ApiTransport,
    lifecycle: CaseLifecycleApi,
) : CaseApi, CaseLifecycleApi by lifecycle {
    override suspend fun configuration(): CaseConfiguration = transport.request("/config") { json ->
        val terms = json["terms_version"]?.jsonPrimitive?.contentOrNull
        val privacy = json["privacy_version"]?.jsonPrimitive?.contentOrNull
        CaseConfiguration(
            reportsEnabled = json.getValue("flags").jsonObject.primitive("reports_enabled").boolean,
            mediaUploadEnabled = json.getValue("flags").jsonObject["media_upload_enabled"]?.jsonPrimitive?.boolean == true,
            ugcRulesVersion = json.string("ugc_rules_version").also { require(it.isNotBlank()) },
            documents = if (terms != null && privacy != null) DocumentVersions(terms, privacy) else null,
            geocoding = json.toGeocodingConfig(),
        )
    }

    // Refresh and case writes can both report IDEMPOTENCY_KEY_REUSED. Keep case
    // problems inside the result until the session generation has been checked.
    private suspend fun <T : Any> authenticatedWrite(ownerId: String, send: suspend (String) -> T): T {
        val result = try {
            transport.authenticatedForOwner(ownerId) { token ->
                try {
                    Result.success(send(token))
                } catch (problem: AuthApiError) {
                    if (problem.status == 401) throw problem // Allow the provider to rotate and retry.
                    Result.failure(problem)
                }
            }
        } catch (problem: AuthApiError) {
            // Even a rate limit during refresh says nothing about an earlier
            // publication. Keep the retry delay without unlocking that draft.
            if (problem.status == 401) throw problem
            throw CaseSessionFailure(problem.retryAfterSeconds)
        }
        return result.getOrThrow()
    }

    override suspend fun publish(draft: Draft): CaseDetail {
        val ownerId = caseUuid(requireNotNull(draft.ownerId))
        val clientRequestId = caseUuid(draft.clientRequestId)
        val body = draft.createRequest(clientRequestId)
        return authenticatedWrite(ownerId) { token ->
            transport.request(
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
        return transport.request("/cases", query = query) { json ->
            CasesPage(json.items { toPublicSummary() }, json.nextCursor())
        }
    }

    override suspend fun reported(ownerId: String, cursor: String?): ReportedCasesPage {
        val expectedOwner = caseUuid(ownerId)
        return transport.authenticatedForOwner(expectedOwner) { token ->
            transport.request("/me/cases", mapOf("scope" to "reported", "cursor" to cursor), token = token) { json ->
                require(json.string("scope") == "reported")
                ReportedCasesPage(
                    items = json.items {
                        requireOwner(expectedOwner)
                        ReportedCase(toSummary(), coordinationReview())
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
            return transport.request("/cases/$id") { json ->
                CaseDetail(summary = json.toPublicSummary().also { require(it.id == id) })
            }
        }
        val expectedOwner = caseUuid(ownerId)
        return transport.authenticatedForOwner(expectedOwner) { token ->
            transport.request("/cases/$id", token = token) { json ->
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
        return transport.request("/cases/possible-duplicates", query) { json ->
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
        authenticatedWrite(owner) { token ->
            transport.requestResponse(
                "/cases/$id/follow",
                method = if (following) HttpMethod.Post else HttpMethod.Delete,
                expectedStatus = HttpStatusCode.NoContent,
                token = token,
                idempotencyKey = idempotencyKey,
            )
            Unit
        }
    }

    override suspend fun addObservation(
        caseId: String, ownerId: String, key: String, observation: CaseObservation,
        maySend: () -> Boolean,
    ) {
        val id = caseUuid(caseId)
        val owner = caseUuid(ownerId)
        val operationId = caseUuid(key)
        val body = buildJsonObject {
            put("observed_at", observation.observedAt.toString())
            put("observations", JsonArray(observation.observations.map { it.wire }.sorted().map { JsonPrimitive(it) }))
            observation.privateNote.takeIf { it.isNotEmpty() }?.let { put("private_note", it) }
        }
        authenticatedWrite(owner) { token ->
            // Session rotation can suspend or repeat this block after a 401.
            if (!maySend()) throw ObservationReceiptExpired()
            transport.request(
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
        transport.request("/regions", mapOf("cursor" to cursor)) { json ->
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
        return transport.request("/regional-contacts", mapOf("region_id" to id, "cursor" to cursor)) { json ->
            ContactsPage(json.items { toRegionalContact(id) }, json.nextCursor())
        }
    }

    override suspend fun editCase(
        ownerId: String, caseId: String, version: Long, key: String, edit: ReporterEdit,
    ): CaseDetail {
        val owner = caseUuid(ownerId)
        val id = caseUuid(caseId)
        return transport.authenticatedForOwner(owner) { token ->
            transport.request(
                "/cases/$id", method = HttpMethod.Patch, token = token, version = caseVersion(version),
                idempotencyKey = caseUuid(key), body = edit.toPatch(),
            ) { it.toOwnerDetail(owner).also { result -> require(result.summary.id == id) } }
        }
    }
}
