package animalsos.responder

import animalsos.media.photos
import animalsos.cases.caseUuid
import animalsos.cases.caseVersion
import animalsos.cases.items
import animalsos.cases.nextCursor
import animalsos.cases.nullableObject
import animalsos.cases.nullableString
import animalsos.cases.primitive
import animalsos.cases.string
import animalsos.cases.toPoint
import animalsos.drafts.DraftAnimal
import animalsos.drafts.DraftObservation
import animalsos.drafts.DraftSituation
import animalsos.drafts.DraftUrgency
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonNull
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.boolean
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.int
import kotlinx.serialization.json.jsonArray
import kotlinx.serialization.json.jsonPrimitive
import kotlinx.serialization.json.long
import kotlinx.serialization.json.put
import kotlin.time.Instant

internal fun ResponderApplication.toApplicationBody(): JsonObject = buildJsonObject {
    put("display_name", displayName)
    put("organization_name", organization)
    put("verification_contact", buildJsonObject {
        put("type", contact.type.wire)
        put("value", contact.value)
    })
    put("region_id", caseUuid(regionId))
    putArea(area)
    put("animal_types", animals.map { it.wire }.toWireArray())
    put("requested_capabilities", capabilities.map { it.wire }.toWireArray())
    put("availability", availability.wire)
}

internal fun ResponderProfilePatch.toProfilePatchBody(): JsonObject = buildJsonObject {
    area?.let { putArea(it) }
    availability?.let { put("availability", it.wire) }
    newCasePush?.let { enabled ->
        put("notification_preferences", buildJsonObject { put("new_case_push", enabled) })
    }
}

internal fun JsonObject.toProfile(expectedOwner: String): ResponderProfile {
    require(keys - "ordinary_access" == profileFields)
    require(caseUuid(string("id")) == expectedOwner)
    val status = VerificationStatus.entries.decode(string("verification_status")) { it.wire }
    val preferences = getValue("notification_preferences") as JsonObject
    require(preferences.keys == setOf("new_case_push"))
    return ResponderProfile(
        ownerId = expectedOwner,
        status = status,
        displayName = nullableString("display_name"),
        organization = nullableString("organization_name"),
        contact = nullableObject("verification_contact")?.let {
            require(it.keys == setOf("type", "value"))
            val type = ContactType.entries.decode(it.string("type")) { type -> type.wire }
            requireNotNull(ResponderContact.create(type, it.string("value")))
        },
        regionId = nullableString("region_id")?.let(::caseUuid),
        approvedArea = area(),
        proposedArea = nullableObject("requested_area")?.let {
            require(it.keys == setOf("id", "area_center", "radius_m"))
            ResponderAreaProposal(caseUuid(it.string("id")), requireNotNull(it.area()))
        },
        animals = enumSet("animal_types", DraftAnimal.entries) { it.wire },
        requestedCapabilities = enumSet("requested_capabilities", ResponderCapability.entries) { it.wire },
        approvedCapabilities = enumSet("approved_capabilities", ResponderCapability.entries) { it.wire },
        availability = ResponderAvailability.entries.decode(string("availability")) { it.wire },
        newCasePush = preferences.primitive("new_case_push").boolean,
        ordinaryAccess = get("ordinary_access")?.jsonPrimitive?.boolean ?: false,
    ).also { profile ->
        if (status == VerificationStatus.NotApplied) {
            require(profile.displayName == null && profile.organization == null && profile.contact == null)
            require(profile.proposedArea == null && profile.requestedCapabilities.isEmpty() && profile.approvedCapabilities.isEmpty())
            if (!profile.ordinaryAccess) {
                require(profile.regionId == null && profile.approvedArea == null && profile.animals.isEmpty())
                require(profile.availability == ResponderAvailability.Paused)
            }
        } else {
            require(profile.regionId != null && profile.contact != null && !profile.displayName.isNullOrBlank())
            require(profile.animals.isNotEmpty() && profile.requestedCapabilities.isNotEmpty())
        }
        if (status == VerificationStatus.Pending) {
            require(profile.proposedArea != null)
            if (!profile.ordinaryAccess) require(profile.approvedArea == null)
        }
        if (profile.ordinaryAccess) {
            require(profile.status != VerificationStatus.Suspended && profile.regionId != null && profile.approvedArea != null)
        }
        if (status == VerificationStatus.Approved) require(profile.approvedArea != null)
    }
}

internal fun JsonObject.toEligibleCasesPage(): EligibleCasesPage {
    require(keys == setOf("scope", "items", "next_cursor") && string("scope") == "eligible")
    return EligibleCasesPage(items { toEligibleCase() }, nextCursor())
}

internal fun JsonObject.toEligibleCase(): EligibleCase {
    require(keys == eligibleCaseFields)
    require(string("status") == "open")
    Instant.parse(string("observed_at"))
    Instant.parse(string("updated_at"))
    val version = caseVersion(primitive("version").long)
    val publicPoint = nullableObject("approximate_point")?.validatedPoint()
    val distance = if (getValue("approximate_distance_m") == JsonNull) {
        null
    } else {
        primitive("approximate_distance_m").int.also { require(it >= 0 && publicPoint != null) }
    }
    return EligibleCase(
        id = caseUuid(string("id")),
        animal = DraftAnimal.entries.decode(string("animal_type")) { it.wire },
        situation = DraftSituation.entries.decode(string("situation")) { it.wire },
        district = nullableString("district"),
        approximateDistanceMeters = distance,
        photos = photos(placeholders = true),
        observations = enumSet("observations", DraftObservation.entries) { it.wire },
        urgency = DraftUrgency.entries.decode(string("urgency")) { it.wire },
        version = version,
    )
}

private fun JsonObject.area(): ResponderArea? {
    val center = nullableObject("area_center")
    if (center == null) {
        require(getValue("radius_m") == JsonNull)
        return null
    }
    return ResponderArea(center.validatedPoint(), primitive("radius_m").int)
}

private fun JsonObject.validatedPoint() = toPoint().also { require(keys == setOf("lat", "lon")) }

private fun kotlinx.serialization.json.JsonObjectBuilder.putArea(area: ResponderArea) {
    put("area_center", buildJsonObject {
        put("lat", area.center.lat)
        put("lon", area.center.lon)
    })
    put("radius_m", area.radiusMeters)
}

private fun List<String>.toWireArray() = JsonArray(sorted().map { JsonPrimitive(it) })

private fun <T> List<T>.decode(value: String, wire: (T) -> String): T = first { wire(it) == value }

private fun <T> JsonObject.enumSet(name: String, values: List<T>, wire: (T) -> String): Set<T> {
    val items = getValue(name).jsonArray
    require(items.size <= 16)
    return items.map {
        val raw = it.jsonPrimitive
        require(raw.isString)
        values.decode(raw.content, wire)
    }.toSet().also { require(it.size == items.size) }
}

private val profileFields = setOf(
    "id", "verification_status", "display_name", "organization_name", "verification_contact", "region_id",
    "area_center", "radius_m", "animal_types", "requested_capabilities", "approved_capabilities",
    "availability", "notification_preferences", "requested_area",
)

internal val eligibleCaseFields = setOf(
    "id", "animal_type", "situation", "status", "observed_at", "updated_at", "approximate_point", "district",
    "observations", "urgency", "version", "approximate_distance_m", "media_placeholders",
)
