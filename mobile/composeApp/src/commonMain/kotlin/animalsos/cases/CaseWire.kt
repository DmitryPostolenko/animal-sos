package animalsos.cases

import animalsos.drafts.Draft
import animalsos.drafts.DraftAnimal
import animalsos.drafts.DraftSituation
import animalsos.location.GeoPoint
import animalsos.media.photos
import animalsos.wire.nullableObject
import animalsos.wire.nullableString
import animalsos.wire.primitive
import animalsos.wire.string
import kotlin.time.Instant
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonNull
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.boolean
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.double
import kotlinx.serialization.json.int
import kotlinx.serialization.json.jsonArray
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import kotlinx.serialization.json.long
import kotlinx.serialization.json.put

internal val publicCaseFields = setOf(
    "id", "animal_type", "situation", "status", "observed_at", "updated_at", "approximate_point", "district",
)

private val locationSources = setOf("gps", "manual", "address")

private val operatingTimePattern = Regex("([01][0-9]|2[0-3]):[0-5][0-9]")

internal fun Draft.createRequest(clientRequestId: String): JsonObject {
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

internal fun JsonObject.requireOwner(expectedOwner: String) {
    require(caseUuid(string("reporter_id")) == expectedOwner)
}

internal fun JsonObject.coordinationReview(): CoordinationReview? {
    if ("coordination_review" !in this) return null
    val review = string("coordination_review")
    return CoordinationReview.entries.first { it.wire == review }
}

internal fun JsonObject.toOwnerDetail(expectedOwner: String): CaseDetail {
    requireOwner(expectedOwner)
    val detail = toParticipantDetail().copy(
        coordinationReview = coordinationReview(),
        hasReporterPhone = "reporter_phone" in this && nullableString("reporter_phone") != null,
        assignedResponderId = nullableObject("assignment")?.let { assignment ->
            caseUuid(assignment.string("responder_id")).also { require(it != expectedOwner) }
        },
    )
    if (detail.summary.status != CaseStatus.Completed) return detail
    return detail.copy(outcomeNote = nullableString("outcome_note"))
}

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

internal fun JsonObject.toRegionalContact(expectedRegion: String): RegionalContact {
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
