package animalsos.drafts

import animalsos.report.LocationSelection

enum class DraftState {
    Draft,
    Submitting,
    RetryNeeded,
    Conflict,
}

enum class DraftAnimal(val wire: String) {
    Dog("dog"),
    Cat("cat"),
    Bird("bird"),
    WildMammal("wild_mammal"),
    Reptile("reptile"),
    Other("other"),
    Unknown("unknown"),
}

enum class DraftSituation(val wire: String) {
    Injured("injured"),
    RoadAccident("road_accident"),
    Ill("ill"),
    Trapped("trapped"),
    ImmediateDanger("in_immediate_danger"),
    SuspectedCruelty("suspected_cruelty"),
    Deceased("deceased"),
    Other("other"),
    Unknown("unknown"),
}

enum class DraftUrgency(val wire: String) {
    Unknown("unknown"),
    Standard("standard"),
    Urgent("urgent"),
}

enum class DraftObservation(val wire: String) {
    NotMoving("not_moving"),
    CannotStand("cannot_stand"),
    NearTraffic("near_traffic"),
    Trapped("trapped"),
    VisibleInjury("visible_injury"),
    Unknown("unknown"),
}

data class Draft(
    val clientRequestId: String,
    val ownerId: String?,
    val location: LocationSelection,
    val description: String,
    val observedAtEpochMillis: Long,
    val lastActivityEpochMillis: Long,
    val state: DraftState = DraftState.Draft,
    val requiresReview: Boolean = false,
    val animalType: DraftAnimal = DraftAnimal.Unknown,
    val situation: DraftSituation = DraftSituation.Unknown,
    val urgency: DraftUrgency = DraftUrgency.Unknown,
    val observations: Set<DraftObservation> = emptySet(),
    val privateLandmark: String = "",
    val reporterIsNearby: Boolean = false,
    val ugcRulesVersion: String? = null,
    val observationIsDefault: Boolean = false,
)

internal fun Draft.withoutLocationError(): Draft =
    if (location.showValidationError) copy(location = location.copy(showValidationError = false)) else this
