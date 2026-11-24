package animalsos.cases

import animalsos.responder.AssignmentView
import kotlin.time.Instant

internal interface CaseLifecycleApi {
    suspend fun events(caseId: String, ownerId: String?, cursor: String? = null): CaseEventsPage
    suspend fun mutate(
        ownerId: String,
        caseId: String,
        version: Long,
        key: String,
        action: CaseAction,
        reporter: Boolean,
    ): CaseActionResult
}

internal enum class CaseOutcome(val wire: String) {
    AssistanceProvided("assistance_provided"),
    HandedOver("handed_over"),
    NotFound("not_found"),
    ResolvedWithoutIntervention("resolved_without_intervention"),
    Deceased("deceased"),
    Other("other"),
    Unknown("unknown"),
}

internal enum class CaseCancelReason(val wire: String) {
    Duplicate("duplicate"),
    Mistake("mistake"),
    Withdrawn("withdrawn"),
    PolicyViolation("policy_violation"),
    Other("other"),
    Unknown("unknown");

    val reporterMaySelect: Boolean get() = this != PolicyViolation && this != Unknown
}

internal enum class CaseReopenReason(val wire: String) {
    HelpStillNeeded("help_still_needed"),
    OutcomeIncorrect("outcome_incorrect"),
}

internal enum class CaseEventType(val wire: String, val assigneeMilestone: Boolean = false) {
    Created("created"),
    Assigned("assigned"),
    Departed("departed", true),
    Arrived("arrived", true),
    AnimalLocated("animal_located", true),
    AnimalSecured("animal_secured", true),
    LocationUpdated("location_updated"),
    CaseUpdated("case_updated"),
    ObservationsAdded("observations_added"),
    SpecialistRequested("specialist_requested", true),
    HandoverRecorded("handover_recorded", true),
    AssignmentReleased("assignment_released"),
    Completed("completed"),
    Cancelled("cancelled"),
    Reopened("reopened"),
    ModerationChanged("moderation_changed"),
    Unknown("unknown"),
}

internal enum class CaseReviewType(val wire: String) {
    Cancellation("cancel_requested"),
    Reopening("reopen_requested"),
}

internal sealed interface CaseAction {
    data class Progress(val type: CaseEventType) : CaseAction {
        init { require(type.assigneeMilestone) }
    }

    data class Complete(val outcome: CaseOutcome, val note: CaseActionNote) : CaseAction {
        init { require(outcome != CaseOutcome.Unknown) }
    }

    data class Cancel(val reason: CaseCancelReason, val note: CaseActionNote?) : CaseAction {
        init { require(reason.reporterMaySelect && (reason != CaseCancelReason.Other || note != null)) }
    }

    data class RequestReopening(val reason: CaseReopenReason, val note: CaseActionNote) : CaseAction
}

internal class CaseActionNote private constructor(val text: String) {
    override fun toString(): String = "CaseActionNote"

    companion object {
        const val Limit = 1000

        fun length(text: String): Int = text.count { !it.isLowSurrogate() }

        fun create(text: String): CaseActionNote? = text.trim().takeIf {
            length(it) in 1..Limit && it.none { char -> char.isISOControl() && char !in "\n\r\t" }
        }?.let(::CaseActionNote)
    }
}

internal sealed interface CaseActionResult {
    data class Reported(val detail: CaseDetail) : CaseActionResult
    data class Assigned(val view: AssignmentView) : CaseActionResult
    data class Review(val receipt: CaseReviewReceipt) : CaseActionResult
}

internal data class CaseReviewReceipt(val id: String, val type: CaseReviewType, val createdAt: Instant)

internal data class ClosedCaseSummary(
    val id: String,
    val status: CaseStatus,
    val closedAt: Instant,
    val outcome: CaseOutcome?,
    val cancelReason: CaseCancelReason?,
)

internal data class CaseTimelineEvent(
    val id: String,
    val type: CaseEventType,
    val at: Instant,
    val actorLabel: String? = null,
    val outcome: CaseOutcome? = null,
    val observation: CaseObservation? = null,
) {
    override fun toString(): String = "CaseTimelineEvent"
}

internal data class CaseEventsPage(
    val items: List<CaseTimelineEvent>,
    val nextCursor: String?,
    val privateView: Boolean,
)

internal val CaseStatus.assigned: Boolean get() = this == CaseStatus.Accepted || this == CaseStatus.InProgress
internal val CaseStatus.terminal: Boolean get() = this == CaseStatus.Completed || this == CaseStatus.Cancelled

internal fun CaseAction.available(status: CaseStatus, reporter: Boolean): Boolean = when (this) {
    is CaseAction.Progress -> !reporter && status.assigned
    is CaseAction.Complete -> if (reporter) status == CaseStatus.Open else status.assigned
    is CaseAction.Cancel -> reporter && (status == CaseStatus.Open || status.assigned)
    is CaseAction.RequestReopening -> reporter && status.terminal
}
