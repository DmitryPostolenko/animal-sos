# Deletion and recovery journal

The requested-at and cleanup due timestamps are visible in the regional staff
queue. Account and case jobs use the same processing states. The worker
retries failed jobs and waits for private media cleanup before recording
completion. Check the cleanup worker and object-store access if a job remains
in processing. Inspect the job by its safe identifier.

## Public web entry

Keep the tester gateway and staff workspace separate from this site.
The tester URL continues to deny `/account-deletion`. The operator page
is useful for rehearsal only. Do not publish that host as the deletion URL.

The optional [deployment overlay](../../infra/compose.prod.deletion.yaml)
requires release and privacy approval. Include it after
`infra/compose.prod.yaml` in the same deployment project only when authorized.
Use the `deletion-gateway` target from [the web build](../../admin/Dockerfile).
It contains only the deletion entry and its JavaScript and stylesheet.
The [site configuration](../../infra/Caddyfile.deletion) imports the existing
API and staff sites unchanged. All three names require independent routing
checks. Maintain private access controls on the staff host.

- Set `ANIMAL_SOS_DELETION_HOST` to a dedicated public DNS name without
  a scheme, port or path. It must differ from the API and operator names.
  Confirm DNS, TLS and the approved host list before activation.
- Point `ANIMAL_SOS_DELETION_TEXT_DIR` at a directory outside the repository.
  Supply only approved public UTF-8 text readable by UID 65532. Check
  `privacy.txt` against the effective notice across the four supported
  editions. Include a monitored channel, response procedure and relevant
  languages in `deletion-help.txt`. Do not publish draft placeholders.
- Check `/privacy` and `/deletion-help` without cookies. Open
  `/account-deletion` signed out and verify the notice, retention explanation
  and support link. The web form is currently in English. Its two same-origin
  POST requests are `/api/v1/account-deletion/email/challenge` and
  `/api/v1/account-deletion/request`. Confirm a dedicated test address can
  receive mail through an approved sender before inviting real users.
- Verify that only explicit consent with a valid code returns a receipt.
  The receipt acknowledges intake. Check session revocation and track cleanup
  separately. A failed or interrupted submission can have an unknown outcome.
  If a code is missing, observe the resend interval before retrying. Use the
  published support channel if access to email is lost or status is unclear.
  Staff must follow approved identity checks, never ask for a code or password,
  and use the audited workflow. A support inquiry alone cannot authorize erasure.
- Confirm the root, admin, readiness, mailbox and other API routes are
  unavailable on this origin. If isolation or delivery fails, stop new rollout,
  withdraw the optional site and retain a monitored escalation channel. Preserve
  existing receipts and deletion work.

`make test-public-deletion` runs only a disposable local HTTP rehearsal on
an internal Docker network with synthetic text and Mailpit. It exercises
successful confirmation, a disconnected mail server and disabled email.
It does not establish public DNS, TLS, approved wording or staffed support.

## Restore an isolated database

Follow the [backup and isolated recovery runbook](backup-restore.md) to
seal a final cutoff and verify the independent journal before replay. The
worker requires the selected cutoff digest, explicit recovery mode and
SMTP and push disabled.
Check revocations and let the privacy and media cleanup workers drain pending
jobs before reopening inbound traffic or delivery. The restored DB and the
journal have independent lifecycles. Protect the journal directory and key.
Retain a durable journal copy that covers the full age of every retained
snapshot. Evict stale device bindings during reconciliation and require a
fresh registration when the same binding was later reused.

An authenticated intent is durable before the request transaction commits. When the
outcome of a commit is unknown, a verified retry uses the same journal record
and receipt. Recovery honors the durable intent. Legacy revocations are
replayed only when represented by authenticated records or already present in
the restored DB. Ordinary revocations are mirrored by the worker. A recovery
drill must establish journal completeness before opening traffic. When the
latest committed revocations cannot be certified, keep the target isolated.
