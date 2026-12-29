// Generated from contracts/openapi.yaml by openapi-typescript. Do not edit.
export type paths = Record<string, never>;
export type webhooks = Record<string, never>;
export interface components {
    schemas: {
        StaffCaseSummaryPage: {
            items: components["schemas"]["StaffCaseSummary"][];
            next_cursor: components["schemas"]["PageCursor"] | null;
        };
        StaffCaseSummary: {
            review_pending?: boolean;
            id: components["schemas"]["UUID"];
            region_id: components["schemas"]["UUID"];
            animal_type: components["schemas"]["AnimalType"];
            situation: components["schemas"]["Situation"];
            status: components["schemas"]["CaseStatus"];
            urgency: components["schemas"]["CaseUrgency"];
            version: components["schemas"]["CaseVersion"];
            assigned: boolean;
            stale: boolean;
            updated_at: components["schemas"]["Timestamp"];
        };
        /** Format: uuid */
        UUID: string;
        /** @enum {string} */
        AnimalType: "dog" | "cat" | "bird" | "wild_mammal" | "reptile" | "other" | "unknown";
        /** @enum {string} */
        Situation: "injured" | "road_accident" | "ill" | "trapped" | "in_immediate_danger" | "suspected_cruelty" | "deceased" | "other" | "unknown";
        /** @enum {string} */
        CaseStatus: "open" | "accepted" | "in_progress" | "completed" | "cancelled";
        /** @enum {string} */
        CaseUrgency: "unknown" | "standard" | "urgent";
        /** @description Positive monotonically increasing aggregate revision; use the decimal value in a quoted If-Match header. */
        CaseVersion: number;
        /**
         * Format: date-time
         * @description UTC instant.
         */
        Timestamp: string;
        /** @description Opaque cursor bound to filters and current access scope. */
        PageCursor: string;
        /** @description Regional staff case detail, separately audited and purpose-bound. No phone, media URL or message body is embedded. */
        StaffCase: {
            review_requests?: components["schemas"]["StaffCaseReviewRequest"][];
            id: components["schemas"]["UUID"];
            animal_type: components["schemas"]["AnimalType"];
            situation: components["schemas"]["Situation"];
            status: components["schemas"]["CaseStatus"];
            observed_at: components["schemas"]["Timestamp"];
            updated_at: components["schemas"]["Timestamp"];
            approximate_point: components["schemas"]["ApproximatePoint"] | null;
            district: string | null;
            version: components["schemas"]["CaseVersion"];
            region_id: components["schemas"]["UUID"];
            observations: components["schemas"]["Observations"];
            urgency: components["schemas"]["CaseUrgency"];
            response_state: components["schemas"]["CaseResponseState"];
            location: components["schemas"]["ExactLocation"] | null;
            location_updated_at: components["schemas"]["Timestamp"] | null;
            private_landmark: string | null;
            description: string | null;
            reporter_is_nearby: boolean;
            assignment: components["schemas"]["CaseAssignment"] | null;
            media: components["schemas"]["MediaState"][];
            closed_at: components["schemas"]["Timestamp"] | null;
            outcome: components["schemas"]["CaseOutcome"] | null;
            outcome_note: string | null;
            cancel_reason: components["schemas"]["CaseCancelReason"] | null;
            /** @description Null when the linked case is unavailable under the caller's current grant. */
            related_case_id: components["schemas"]["UUID"] | null;
            /** @description Null when the linked case is unavailable under the caller's current grant. */
            duplicate_of_case_id: components["schemas"]["UUID"] | null;
            reporter_id: components["schemas"]["UUID"] | null;
            visibility: components["schemas"]["CaseVisibility"];
            moderation_state: components["schemas"]["CaseModerationState"];
            dispatch_generation: number;
        } & (unknown & unknown & unknown & unknown);
        StaffCaseReviewRequest: {
            id: components["schemas"]["UUID"];
            /** @enum {string} */
            type: "cancel_requested" | "reopen_requested";
            reason: string;
            note: string | null;
            created_at: components["schemas"]["Timestamp"];
        };
        /** @description Server-derived public WGS84 point on the regional privacy grid or an approved coarser grid. */
        ApproximatePoint: {
            lat: number;
            lon: number;
        };
        Observations: components["schemas"]["Observation"][];
        /** @enum {string} */
        Observation: "not_moving" | "cannot_stand" | "near_traffic" | "trapped" | "visible_injury" | "unknown";
        /**
         * @description After the first evaluation of the current dispatch wave, an open case reflects whether an eligible responder is currently available. Waiting for acceptance does not imply delivery, response or arrival.
         * @enum {string}
         */
        CaseResponseState: "not_evaluated" | "no_candidates" | "waiting_for_acceptance" | "assigned" | "closed";
        ExactLocation: {
            lat: number;
            lon: number;
            /** @enum {string} */
            source: "gps" | "manual" | "address";
            accuracy_m: number | null;
        };
        CaseAssignment: {
            id: components["schemas"]["UUID"];
            responder_id: components["schemas"]["UUID"];
            responder_display_name: string | null;
            organization_id: components["schemas"]["UUID"] | null;
            started_at: components["schemas"]["Timestamp"];
        };
        MediaState: {
            id: components["schemas"]["UUID"];
            processing_state: components["schemas"]["MediaProcessingState"];
            moderation_state: components["schemas"]["MediaModerationState"];
            sensitivity: components["schemas"]["MediaSensitivity"];
        };
        /** @enum {string} */
        MediaProcessingState: "uploading" | "queued" | "processing" | "ready" | "failed" | "deleted";
        /** @enum {string} */
        MediaModerationState: "pending" | "allowed_restricted" | "blocked";
        /** @enum {string} */
        MediaSensitivity: "unknown" | "non_graphic" | "sensitive" | "extreme" | "prohibited";
        /** @enum {string} */
        CaseOutcome: "assistance_provided" | "handed_over" | "not_found" | "resolved_without_intervention" | "deceased" | "other";
        /** @enum {string} */
        CaseCancelReason: "duplicate" | "mistake" | "withdrawn" | "policy_violation" | "other";
        /** @enum {string} */
        CaseVisibility: "listed" | "restricted" | "hidden";
        /** @enum {string} */
        CaseModerationState: "normal" | "under_review" | "blocked";
        /** @enum {string} */
        PublicCaseStatus: "open" | "accepted" | "in_progress";
        CaseEventList: {
            /** @constant */
            view: "private";
            items: components["schemas"]["CaseEvent"][];
            next_cursor: components["schemas"]["PageCursor"] | null;
        };
        CaseEvent: {
            id: components["schemas"]["UUID"];
            type: components["schemas"]["CaseEventType"];
            created_at: components["schemas"]["Timestamp"];
            actor_label: string | null;
            outcome: components["schemas"]["CaseOutcome"] | null;
            observation: components["schemas"]["CaseEventObservation"] | null;
        } & unknown;
        /**
         * @description No-candidate, no-response and stalled coordination events are available in the staff timeline.
         * @enum {string}
         */
        CaseEventType: "created" | "assigned" | "departed" | "arrived" | "animal_located" | "animal_secured" | "location_updated" | "case_updated" | "observations_added" | "specialist_requested" | "handover_recorded" | "assignment_released" | "completed" | "cancelled" | "reopened" | "moderation_changed" | "cancel_requested" | "reopen_requested" | "no_candidates" | "no_response" | "stalled";
        CaseEventObservation: {
            observations: components["schemas"]["Observations"];
            observed_at: components["schemas"]["Timestamp"];
            private_note: string | null;
        };
        StaffAssignmentCandidatePage: {
            items: {
                responder_id: components["schemas"]["UUID"];
                display_name: string | null;
            }[];
            next_cursor: components["schemas"]["PageCursor"] | null;
        };
        StaffCaseAssignRequest: {
            responder_id: components["schemas"]["UUID"];
            reason: components["schemas"]["StaffReason"];
            /**
             * @description Explicitly replace the current assignment in one transaction. Requires a different eligible responder.
             * @default false
             */
            replace_active_assignment?: boolean;
        };
        /** @description Trimmed plain text, 1 to 500 code points. Record an operational reason without personal data. */
        StaffReason: string;
        StaffCaseCompare: {
            target_case_id: components["schemas"]["UUID"];
            reason: components["schemas"]["StaffReason"];
        };
        StaffCaseComparison: {
            source: components["schemas"]["StaffCase"];
            target: components["schemas"]["StaffCase"];
        };
        StaffCaseMergeRequest: {
            target_case_id: components["schemas"]["UUID"];
            target_version: components["schemas"]["CaseVersion"];
            reason: components["schemas"]["StaffReason"];
        };
        StaffCasePrompt: {
            task_id: components["schemas"]["UUID"];
            recipient: components["schemas"]["StaffCaseParticipant"];
            reason: components["schemas"]["StaffReason"];
        };
        /** @enum {string} */
        StaffCaseParticipant: "reporter" | "current_assignee";
        StaffPostedOutreach: {
            id: components["schemas"]["UUID"];
            /** @enum {string} */
            state: "posted";
            created_at: components["schemas"]["Timestamp"];
        };
        StaffCaseOutreach: {
            task_id: components["schemas"]["UUID"] | null;
            version: number;
            recipients: components["schemas"]["StaffCaseParticipant"][];
            messages: {
                recipient: components["schemas"]["StaffCaseParticipant"];
                /** @enum {string} */
                type: "operator_reminder" | "operator_contact";
                created_at: components["schemas"]["Timestamp"];
                reply: components["schemas"]["OutreachReply"] | null;
            }[];
        };
        /** @enum {string} */
        OutreachReply: "still_active" | "need_help";
        StaffCaseProgressRequest: {
            event: components["schemas"]["CaseProgressEvent"];
            reason: components["schemas"]["StaffReason"];
        };
        /** @enum {string} */
        CaseProgressEvent: "departed" | "arrived" | "animal_located" | "animal_secured" | "specialist_requested" | "handover_recorded";
        StaffCaseCancelRequest: {
            cancel_reason: components["schemas"]["CaseCancelReason"];
            reason: components["schemas"]["StaffReason"];
        };
        StaffCaseCompleteRequest: {
            outcome: components["schemas"]["CaseOutcome"];
            /** @description Plain text outcome note; must contain non-whitespace text after trimming. */
            outcome_note: string;
            reason: components["schemas"]["StaffReason"];
        };
        StaffCaseMessagesRequest: {
            reason: components["schemas"]["StaffReason"];
            after_cursor?: components["schemas"]["PageCursor"];
            /** @default 30 */
            limit?: number;
        };
        CaseMessageList: {
            items: components["schemas"]["CaseMessage"][];
            next_cursor: components["schemas"]["PageCursor"] | null;
            after_cursor: components["schemas"]["PageCursor"];
        };
        CaseMessage: {
            id: components["schemas"]["UUID"];
            sender_id: components["schemas"]["UUID"];
            plain_text: string;
            sent_at: components["schemas"]["Timestamp"];
            assignment_id: components["schemas"]["UUID"];
        };
        StaffMediaAccessRequest: {
            /** @enum {string} */
            rendition: "processed";
            reason: components["schemas"]["StaffReason"];
        } | {
            /** @enum {string} */
            rendition: "original";
            reason: components["schemas"]["StaffReason"];
            /** @constant */
            acknowledge_warning: true;
        };
        StaffMediaAccess: {
            media_id: components["schemas"]["UUID"];
            /** @enum {string} */
            rendition: "processed" | "original";
            /** @description Short-lived grant passed only in the X-Staff-Media-Grant header. */
            stream_grant: components["schemas"]["OpaqueToken"];
            expires_at: components["schemas"]["Timestamp"];
            /** @enum {string} */
            content_type: "image/jpeg" | "image/png";
        };
        /** @description Opaque base64url credential. Treat as sensitive. */
        OpaqueToken: string;
        StaffMediaReviewItemPage: {
            items: components["schemas"]["StaffMediaReviewItem"][];
            next_cursor: components["schemas"]["PageCursor"] | null;
        };
        StaffMediaReviewItem: {
            id: components["schemas"]["UUID"];
            case_id: components["schemas"]["UUID"];
            region_id: components["schemas"]["UUID"];
            processing_state: components["schemas"]["MediaProcessingState"];
            moderation_state: components["schemas"]["MediaModerationState"];
            sensitivity: components["schemas"]["MediaSensitivity"];
            created_at: components["schemas"]["Timestamp"];
        };
        StaffOperationsSummary: {
            failed_jobs: number;
            /** @description Notification delivery jobs in ready, running, retrying or failed state, including future work. */
            undelivered_notifications: number;
            /** @description Earliest ready or retrying deadline across all job kinds, including future work. */
            oldest_pending_job_due_at: components["schemas"]["Timestamp"] | null;
            notification_backlog: {
                observed_at: components["schemas"]["Timestamp"];
                /** @description Count of notification_delivery jobs ready or retrying at observed_at. Includes due outbox and push jobs, even if the worker will discard them. Pending jobs are due at available_at and expired leases at lease_until. Excludes active leases, future deadlines and terminal states. */
                due_jobs: number;
                /** @description Whole seconds since the earliest deadline among due_jobs, zero if none. */
                oldest_overdue_seconds: number;
                /** @description Inclusive rehearsal depth threshold in jobs. */
                warning_jobs: number;
                /** @description Inclusive rehearsal age threshold in seconds. */
                warning_seconds: number;
                /** @description True when due_jobs reaches warning_jobs or oldest_overdue_seconds reaches warning_seconds. */
                warning: boolean;
            };
        };
    };
    responses: never;
    parameters: never;
    requestBodies: never;
    headers: never;
    pathItems: never;
}
export type $defs = Record<string, never>;
export type operations = Record<string, never>;

export type Wire = components["schemas"];
