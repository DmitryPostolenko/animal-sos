package animalsos.notifications

import animalsos.cases.CaseStatus
import kotlin.time.Instant

internal interface InboxApi {
    suspend fun notification(ownerId: String, notificationId: String): InboxEntry
    suspend fun notifications(ownerId: String, cursor: String?): InboxPage
    suspend fun markNotificationRead(ownerId: String, notificationId: String)
    suspend fun notificationCaseRoute(ownerId: String, caseId: String, type: NotificationType): InboxCaseRoute
}

internal enum class InboxCaseRoute { Reporter, Responder }

internal data class InboxPage(val items: List<InboxEntry>, val nextCursor: String?)

internal data class InboxEntry(
    val id: String,
    val type: NotificationType,
    val caseId: String?,
    val reportId: String?,
    val createdAt: Instant,
    val isRead: Boolean,
    val reportReply: ReportReply?,
    val warning: AccountWarning? = null,
    val eligibilityCaseStatus: CaseStatus? = null,
)

internal enum class NotificationType(val wire: String) {
    EligibleCaseOpened("eligible_case_opened"),
    EligibleCaseReopened("eligible_case_reopened"),
    ResponderAssigned("responder_assigned"),
    CaseMessageReceived("case_message_received"),
    CaseLocationChanged("case_location_changed"),
    CaseStatusChanged("case_status_changed"),
    ResponderReleased("responder_released"),
    NoCandidates("no_candidates"),
    NoResponse("no_response"),
    ResponderVerificationDecided("responder_verification_decided"),
    ReportReply("report_reply"),
    AccountWarning("account_warning");

    val isEligibilityNotice: Boolean
        get() = this == EligibleCaseOpened || this == EligibleCaseReopened
}

internal enum class AccountWarning(val wire: String) {
    Safety("moderation.safety_warning"), Privacy("moderation.privacy_warning"), Conduct("moderation.conduct_warning"),
}

internal enum class ReportReply(val wire: String) {
    Received("reports.received"),
    ReviewComplete("reports.review_complete"),
    ActionTaken("reports.action_taken"),
    Dismissed("reports.dismissed"),
}
