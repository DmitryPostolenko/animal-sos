# Target ownership inventory

See [ADR 0014](../../../../docs/adr/0014-backend-context-boundaries.md) for definitions and current exceptions.

<!-- ownership-inventory:start -->
| Table | Owner |
| --- | --- |
| `case_assignments` | rescue |
| `case_events` | rescue |
| `case_follows` | rescue |
| `case_locations` | rescue |
| `case_media` | rescue |
| `case_messages` | rescue |
| `case_observations` | rescue |
| `case_private_details` | rescue |
| `case_response_observations` | rescue |
| `case_review_requests` | rescue |
| `case_transition_requests` | rescue |
| `cases` | rescue |
| `deletion_job_objects` | erasure |
| `deletion_jobs` | erasure |
| `geocoding_limits` | geo |
| `idempotency_records` | rescue |
| `identity_accounts` | participants |
| `identity_challenges` | participants |
| `identity_document_acceptances` | participants |
| `identity_families` | participants |
| `identity_rate_events` | participants |
| `identity_refresh_replays` | participants |
| `identity_sessions` | participants |
| `in_app_notifications` | delivery |
| `media_completion_keys` | rescue |
| `media_object_cleanup` | rescue |
| `media_upload_sessions` | rescue |
| `mobile_media_grants` | rescue |
| `moderation_notices` | moderation |
| `operator_tasks` | rescue |
| `outbound_push_jobs` | delivery |
| `outbox_jobs` | rescue |
| `privacy_journal_entries` | erasure |
| `push_devices` | delivery |
| `regional_contacts` | geo |
| `report_appeals` | moderation |
| `report_decisions` | moderation |
| `report_requests` | moderation |
| `reports` | moderation |
| `responder_profiles` | participants |
| `responder_request_keys` | participants |
| `responder_reviews` | participants |
| `service_regions` | geo |
| `staff_audit_events` | workforce |
| `staff_bootstrap` | workforce |
| `staff_directory_requests` | workforce |
| `staff_factors` | workforce |
| `staff_grants` | workforce |
| `staff_media_grants` | rescue |
| `staff_pending` | workforce |
| `staff_role_requests` | workforce |
| `staff_sessions` | workforce |
| `user_block_requests` | rescue |
| `user_blocks` | rescue |
<!-- ownership-inventory:end -->
