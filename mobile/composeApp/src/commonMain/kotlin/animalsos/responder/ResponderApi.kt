package animalsos.responder

import animalsos.cases.CaseDetail
import animalsos.cases.CaseLifecycleApi
import animalsos.cases.CaseStatus
import animalsos.cases.CaseSummary
import animalsos.cases.ClosedCaseSummary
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

internal interface CaseAssignmentApi : CaseLifecycleApi {
    suspend fun assignments(ownerId: String, list: AssignmentList, cursor: String? = null): AssignmentsPage
    suspend fun assignment(ownerId: String, caseId: String): AssignmentView
    suspend fun claim(ownerId: String, caseId: String, version: Long, key: String): AssignmentView
    suspend fun release(ownerId: String, caseId: String, version: Long, key: String, reason: String): AssignmentView?
}

internal enum class AssignmentList(val wire: String) {
    Active("active"),
    Accepted("accepted"),
}

internal data class AssignmentEntry(
    val id: String,
    val status: CaseStatus,
    val summary: CaseSummary? = null,
    val closure: ClosedCaseSummary? = null,
)

internal data class AssignmentsPage(val items: List<AssignmentEntry>, val nextCursor: String?)

internal data class AssignmentView(
    val entry: AssignmentEntry,
    val participant: AssignedCase? = null,
    val eligible: EligibleCase? = null,
)

internal fun AssignmentView.supportsInbox(allowEligible: Boolean): Boolean =
    participant != null || entry.closure != null || (allowEligible && eligible != null)

internal data class AssignedCase(
    val detail: CaseDetail,
    val reporterPhone: String?,
    val reporterId: String? = null,
) {
    override fun toString(): String = "AssignedCase"
}

internal const val ReleaseReasonLimit = 1000

internal fun releaseReasonLength(input: String): Int = input.count { !it.isLowSurrogate() }

internal fun releaseReason(input: String): String? {
    val normalized = input.trim()
    return normalized.takeIf {
        releaseReasonLength(it) in 1..ReleaseReasonLimit && it.none { char -> char.isISOControl() && char !in "\n\r\t" }
    }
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
    val ordinaryAccess: Boolean = false,
) {
    val mayCoordinate: Boolean get() = ordinaryAccess || status == VerificationStatus.Approved
    val mayLoadCases: Boolean get() = mayCoordinate && availability == ResponderAvailability.Available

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
    val version: Long,
    val photos: List<animalsos.media.Photo> = emptyList(),
)

internal data class EligibleCasesPage(val items: List<EligibleCase>, val nextCursor: String?)
