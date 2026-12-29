package animalsos.cases

import animalsos.auth.DocumentVersions

import animalsos.drafts.Draft
import animalsos.drafts.DraftAnimal
import animalsos.drafts.DraftObservation
import animalsos.drafts.DraftSituation
import animalsos.location.GeoPoint
import kotlin.time.Instant

internal class ObservationReceiptExpired : Exception()

internal interface CaseApi : CaseLifecycleApi, ReporterEdits {
    suspend fun configuration(): CaseConfiguration
    suspend fun publish(draft: Draft): CaseDetail
    suspend fun nearby(
        viewport: CaseViewport? = null, cursor: String? = null, filters: NearbyFilters = NearbyFilters(),
    ): CasesPage
    suspend fun reported(ownerId: String, cursor: String? = null): ReportedCasesPage
    suspend fun detail(caseId: String, ownerId: String? = null): CaseDetail
    suspend fun possibleDuplicates(animal: DraftAnimal, point: GeoPoint, cursor: String? = null): CasesPage
    suspend fun setFollow(caseId: String, ownerId: String, following: Boolean, key: String?)
    suspend fun addObservation(
        caseId: String, ownerId: String, key: String, observation: CaseObservation,
        maySend: () -> Boolean = { true },
    )
    suspend fun regions(cursor: String? = null): RegionsPage
    suspend fun contacts(regionId: String, cursor: String? = null): ContactsPage
}

internal data class CaseConfiguration(
    val reportsEnabled: Boolean,
    val ugcRulesVersion: String,
    val mediaUploadEnabled: Boolean = false,
    val documents: DocumentVersions? = null,
    val geocoding: animalsos.report.GeocodingConfig? = null,
)

internal typealias CaseViewport = animalsos.location.GeoBounds

internal enum class CaseStatus(val wire: String) {
    Open("open"),
    Accepted("accepted"),
    InProgress("in_progress"),
    Completed("completed"),
    Cancelled("cancelled"),
    Unknown("unknown"),
}

internal val publicStatuses = listOf(CaseStatus.Open, CaseStatus.Accepted, CaseStatus.InProgress)

internal data class NearbyFilters(
    val animal: DraftAnimal? = null,
    val status: CaseStatus? = null,
    val situation: DraftSituation? = null,
) {
    init {
        require(status == null || status in publicStatuses)
    }

    val empty: Boolean get() = animal == null && status == null && situation == null
}

internal enum class CaseResponseState(val wire: String) {
    NotEvaluated("not_evaluated"),
    NoCandidates("no_candidates"),
    WaitingForAcceptance("waiting_for_acceptance"),
    Assigned("assigned"),
    Closed("closed"),
}

internal enum class CoordinationReview(val wire: String) {
    RestrictedReview("restricted_review"),
    AssignmentHold("assignment_hold"),
}

internal data class CaseSummary(
    val id: String,
    val animalType: DraftAnimal,
    val situation: DraftSituation,
    val status: CaseStatus,
    val observedAt: Instant,
    val updatedAt: Instant,
    val approximatePoint: GeoPoint?,
    val district: String?,
)

internal data class CaseDetail(
    val summary: CaseSummary,
    val description: String? = null,
    val exactPoint: GeoPoint? = null,
    val version: Long? = null,
    val privateLandmark: String? = null,
    val closure: ClosedCaseSummary? = null,
    val outcomeNote: String? = null,
    val assignmentId: String? = null,
    val assignedResponderId: String? = null,
    val reporterIsNearby: Boolean? = null,
    val hasReporterPhone: Boolean = false,
    val regionId: String? = null,
    val responseState: CaseResponseState? = null,
    val photos: List<animalsos.media.Photo> = emptyList(),
    val coordinationReview: CoordinationReview? = null,
) {
    val matchingState: CaseResponseState?
        get() = responseState.takeIf { summary.status == CaseStatus.Open && coordinationReview == null }

    val contactRegionId: String?
        get() = when (matchingState) {
            CaseResponseState.NoCandidates, CaseResponseState.WaitingForAcceptance -> regionId
            else -> null
        }

    val assignmentOnHold: Boolean get() = coordinationReview == CoordinationReview.AssignmentHold

    override fun toString(): String = "CaseDetail"
}

internal data class CasesPage(val items: List<CaseSummary>, val nextCursor: String?)

// Keep operator review out of public summaries and the nearby cache.
internal data class ReportedCase(val summary: CaseSummary, val coordinationReview: CoordinationReview?) {
    override fun toString(): String = "ReportedCase"
}

internal data class ReportedCasesPage(val items: List<ReportedCase>, val nextCursor: String?)

internal data class CaseObservation(
    val observedAt: Instant,
    val privateNote: String,
    val observations: Set<DraftObservation> = emptySet(),
) {
    override fun toString(): String = "CaseObservation"
}

internal data class RegionsPage(val items: List<ServiceRegion>, val nextCursor: String?)

internal data class ContactsPage(val items: List<RegionalContact>, val nextCursor: String?)

internal data class ServiceRegion(
    val id: String,
    val name: String,
    val enabled: Boolean,
    val timezone: String,
)

internal data class RegionalContact(
    val id: String,
    val name: String,
    val organizationName: String?,
    val phone: String?,
    val url: String?,
    val hours: List<OperatingHoursInterval>,
    val isExpired: Boolean,
    val expiresAt: Instant,
    val isOperator: Boolean = false,
) {
    fun isCurrentAt(now: Instant): Boolean = !isExpired && now < expiresAt

    override fun toString(): String = "RegionalContact"
}

internal data class OperatingHoursInterval(val dayOfWeek: Int, val opensAt: String, val closesAt: String)
