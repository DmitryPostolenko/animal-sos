package animalsos.drafts

import animalsos.report.LocationSelection

enum class DraftState {
    Draft,
    Submitting,
    RetryNeeded,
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
)

internal fun Draft.withoutLocationError(): Draft =
    if (location.showValidationError) copy(location = location.copy(showValidationError = false)) else this
