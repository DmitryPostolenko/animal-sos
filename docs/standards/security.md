# Security and privacy

Follow INV-08/09/10 and specification §3, §8, §9 and §10.

## Secrets and data

Do not commit or log credentials, OTPs, session or purchase tokens, service
account keys, signed URLs, raw photos, EXIF/GPS data, exact points, chat text
or contacts. Use synthetic fixtures marked DEMO. Logs use safe technical IDs.

Client MapTiler and Firebase configuration is distinct from server credentials,
but review its contents and purpose explicitly before committing it. The initial
ignore rules are conservative; document the reason for any adjustment during
integration. Server keys never go in mobile or admin bundles. Separate dev,
staging and production.

## Authorization

Use HMAC for OTPs, with expiry, limits and neutral responses. Use opaque sessions,
refresh rotation, retry and reuse semantics, and secure storage. The server
checks the current account state, role, region scope and object access. A client
PATCH does not grant permissions. Staff actions use MFA, cookies, CSRF protection
and audit. Critical actions require fresh authentication.

## Private projections

A public response excludes private text, exact points, photos, phone numbers
and exact distance. Public spatial filters and clusters do not use exact points.
Private responses use no-store. Check current access on every request and on
idempotency replay. Past participation does not grant indefinite access.

## Media and UGC

Private quarantine → content and limit checks → immutable processed object.
A presigned upload does not prove that a file exists. Strip EXIF after normalizing
orientation. The worker rechecks deletion and blocks before finalizing.
An ordinary short-lived GET stays valid for its TTL. Serve extreme media and
staff views only through an authorized backend stream, with access checked on
every request. Reports and blocks must not silently stop coordination.

## Deletion and backups

Revoke sessions and devices immediately. Handle the active assignment and
operator handoff atomically. Retention and cleanup cover events, media, outbox
and local cache. Restore applies the current deletion and revocation journal.
Disable outbound messages until verification. A database backup does not
restore deleted R2 objects.

## Purchases and disclosures

A purchase does not change visibility, urgency, assignment or eligibility.
Client success does not prove revenue. Pending and cancelled are distinct from
success. Public disclosures reflect the SDKs and data actually used. The legal
defaults in the specification are not an approved policy. Monthly support stays
off until its separate gate is met.
