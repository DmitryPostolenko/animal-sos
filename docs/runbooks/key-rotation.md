# Credential rotation

Identify the affected environment and exact credential. Record the secret
reference, issuance time, consumers and incident owner. Work from an approved
environment-specific secret store. Never include actual key values, provider
responses containing credentials, raw proof material or signed URLs in logs or
tickets. Do not mix staging, development and production keys.

## Provider and database credentials

1. For an exposure, restrict access and revoke the compromised credential as
   soon as containment allows. Pause affected delivery or writes where needed.
   Preserve the current database, independent journal and access audit.
2. Issue a scoped replacement. Check permitted actions and, where the service
   supports overlap during a planned rotation, leave the old credential valid
   only until every authorized consumer has switched.
3. Replace the mounted file with the expected owner and mode. Recreate the
   affected containers so they read the replacement file. For a database
   password, change the actual PostgreSQL role password in a controlled
   maintenance window and update `database-url` for each consumer. Replaying
   the current migration job leaves an existing role password unchanged.
4. Verify internal readiness and a scoped operation in the approved test
   environment. Verify that the old provider credential is revoked after
   rollout. Leave unaffected consumers and environment credentials alone.

| Credential | Consumers and checks |
| --- | --- |
| Runtime PostgreSQL password and URL | API, worker, media worker and admin bootstrap use the runtime role. Confirm the restricted role can serve normal reads and writes. Keep the database administrator and its migration password separate. |
| SMTP credentials | API. Verify TLS and the correct sender before testing one authorized sign-in proof. |
| Firebase service account | Push worker. Keep normal inbox processing enabled. Verify delivery and invalidation on an authorized signed device. |
| R2 credentials | API and media worker. Verify restricted bucket permissions and private access with an approved test object. Old presigned URLs may fail after signing credential revocation. Preserve media and cleanup records. |
| Map client key | Treat shipped keys as public. Apply provider restrictions, quotas and environment separation. Verify the replacement on the relevant app versions before routine retirement and retain the list/manual fallback. Keep any server credential separate. |

## Application and recovery keys

The current application reads one value per key at startup. Plan a maintenance
window and test the effect on stored state in a disposable environment before a
planned change. If an application key was exposed, treat its persistent
dependencies as part of the incident and keep affected surfaces isolated until
an authorized recovery is ready.

| Key | Effect to handle |
| --- | --- |
| `AUTH_OTP_KEY` | Outstanding mobile, staff and deletion challenges and old rate-limit digests will no longer match. A repeated consumed refresh attempt can revoke its session family. Let valid proofs expire during a planned rotation and verify fresh sign-in and safe reauthentication. |
| `AUTH_REPLAY_KEY` | Recorded refresh retry ciphertext needs the old key until its one-minute retry window closes. Verify normal refresh and reauthentication after the switch. |
| `STAFF_AUTH_KEY` | Staff MFA ciphertext and recovery proofs, CSRF, staff request digests and protected media grants depend on the key. Keep a validated migration or authorized staff reenrollment path before changing it. Fresh sessions alone cannot recover encrypted MFA factors. |
| `CASE_CREATE_KEY` | Permanent case draft matching and case request digests use this key. Other case, responder and moderation requests also use it. A file swap can break retries even after short-lived HTTP keys expire. Require a tested compatibility or migration plan. |
| `MEDIA_REQUEST_KEY` | Upload request and completion digests use this key. Drain or reconcile outstanding upload sessions and verify authenticated retries. |
| `PUSH_DEVICE_KEY` | API registration and worker decryption share this key. Existing encrypted device registrations require migration or a coordinated re-registration. Verify access on the current devices before resuming push. |
| `DELETION_JOURNAL_KEY` | All retained records and authenticated cutoffs depend on this key. Keep old recovery material under independent escrow, inventory the matching generations and verify a restore before retiring a generation. A direct swap can make the live journal and older backups unrecoverable. |
| Backup age identity | Switch the backup recipients to the new public key under the approved backup procedure. Retain escrowed old private identities for every retained archive that needs them and verify decryption in an isolated drill. |

If stateful rotation needs code or data migration, keep the affected runtime
key under controlled access while preparing a reviewed procedure. The
[backup and recovery runbook](backup-restore.md) describes independent escrow and
cutoff verification.
