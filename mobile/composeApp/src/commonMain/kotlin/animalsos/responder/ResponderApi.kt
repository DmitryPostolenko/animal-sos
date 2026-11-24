package animalsos.responder

import animalsos.drafts.DraftAnimal
import animalsos.drafts.DraftObservation
import animalsos.drafts.DraftSituation
import animalsos.drafts.DraftUrgency
import animalsos.location.GeoPoint

internal interface ResponderApi {
    suspend fun profile(ownerId: String): ResponderProfile
    suspend fun apply(ownerId: String, key: String, application: ResponderApplication): ResponderProfile
    suspend fun update(ownerId: String, key: String, changes: ResponderProfilePatch): ResponderProfile
    suspend fun eligibleCases(ownerId: String, cursor: String? = null): EligibleCasesPage
}

internal enum class VerificationStatus(val wire: String) {
    NotApplied("not_applied"),
    Pending("pending_review"),
    Approved("approved"),
    Rejected("rejected"),
    Suspended("suspended");

    val mayApply: Boolean get() = this == NotApplied || this == Rejected
    val mayUpdate: Boolean get() = this == Pending || this == Approved
}

internal enum class ResponderAvailability(val wire: String) {
    Available("available"),
    Paused("paused"),
}

internal enum class ResponderCapability(val wire: String) {
    BasicAssistance("basic_assistance"),
    Transport("transport"),
    WildlifeHandling("wildlife_handling"),
    VeterinaryCare("veterinary_care"),
}

internal enum class ContactType(val wire: String) {
    Email("email"),
    Phone("phone"),
}

internal data class ResponderContact(val type: ContactType, val value: String) {
    override fun toString(): String = "ResponderContact"

    companion object {
        private val phone = Regex("""\+[1-9][0-9]{6,14}""")
        private val email = Regex("""[^\s@]+@[^\s@]+""")

        fun create(type: ContactType, input: String): ResponderContact? {
            val text = input.trim()
            val pattern = if (type == ContactType.Email) email else phone
            return text.takeIf { it.length in 1..254 && pattern.matches(it) }
                ?.let { ResponderContact(type, it) }
        }
    }
}

internal data class ResponderArea(val center: GeoPoint, val radiusMeters: Int) {
    init {
        require(radiusMeters in 1_000..50_000)
    }

    override fun toString(): String = "ResponderArea"

    companion object {
        private val radiusPattern = Regex("""[0-9]{1,2}(\.[0-9]{1,3})?""")

        fun create(lat: String, lon: String, radiusKm: String): ResponderArea? {
            val latitude = lat.trim().replace(',', '.').toDoubleOrNull() ?: return null
            val longitude = lon.trim().replace(',', '.').toDoubleOrNull() ?: return null
            val radiusText = radiusKm.trim().replace(',', '.')
            if (!radiusPattern.matches(radiusText)) return null
            val (whole, fraction) = radiusText.split('.').let { it.first() to it.getOrElse(1) { "" } }
            val radius = whole.toInt() * 1_000 + fraction.padEnd(3, '0').toInt()
            if (radius !in 1_000..50_000) return null
            val point = GeoPoint.create(latitude, longitude) ?: return null
            return ResponderArea(point, radius)
        }
    }
}

internal data class ResponderAreaProposal(val id: String, val area: ResponderArea)

internal data class ResponderApplication(
    val displayName: String,
    val organization: String?,
    val contact: ResponderContact,
    val regionId: String,
    val area: ResponderArea,
    val animals: Set<DraftAnimal>,
    val capabilities: Set<ResponderCapability>,
    val availability: ResponderAvailability,
) {
    override fun toString(): String = "ResponderApplication"
}

internal data class ResponderProfile(
    val ownerId: String,
    val status: VerificationStatus,
    val displayName: String? = null,
    val organization: String? = null,
    val contact: ResponderContact? = null,
    val regionId: String? = null,
    val approvedArea: ResponderArea? = null,
    val proposedArea: ResponderAreaProposal? = null,
    val animals: Set<DraftAnimal> = emptySet(),
    val requestedCapabilities: Set<ResponderCapability> = emptySet(),
    val approvedCapabilities: Set<ResponderCapability> = emptySet(),
    val availability: ResponderAvailability = ResponderAvailability.Paused,
    val newCasePush: Boolean = false,
) {
    val mayLoadCases: Boolean
        get() = status == VerificationStatus.Approved && availability == ResponderAvailability.Available

    override fun toString(): String = "ResponderProfile"
}

internal data class ResponderProfilePatch(
    val area: ResponderArea? = null,
    val availability: ResponderAvailability? = null,
    val newCasePush: Boolean? = null,
) {
    init {
        require(area != null || availability != null || newCasePush != null)
    }
}

internal data class EligibleCase(
    val id: String,
    val animal: DraftAnimal,
    val situation: DraftSituation,
    val district: String?,
    val approximateDistanceMeters: Int?,
    val observations: Set<DraftObservation>,
    val urgency: DraftUrgency,
)

internal data class EligibleCasesPage(val items: List<EligibleCase>, val nextCursor: String?)
