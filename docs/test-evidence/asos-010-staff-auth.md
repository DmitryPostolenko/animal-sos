# ASOS-010 staff authentication evidence

Date: 2026-11-07.

## Environment

- Base commit: `6953c6d03f878d7c7cc233711fe8bbdb08fcd21a`.
- macOS arm64, Docker Engine 29.8.0 and Docker Compose v5.5.1.
- PostgreSQL 18.6, PostGIS 3.6.4, Mailpit 1.33.0 and Chromium from Playwright 1.64.1.
- All accounts and setup proofs were synthetic. Mail delivery stayed in Mailpit.

## Checks

```sh
make sqlc-generate COMPOSE_PROJECT_NAME=animal-sos-asos010-check
make test-backend COMPOSE_PROJECT_NAME=animal-sos-asos010-unit
make contract-check COMPOSE_PROJECT_NAME=animal-sos-asos010-unit
make admin-check COMPOSE_PROJECT_NAME=animal-sos-asos-010-ui
```

The Go tests, TypeScript check, admin bundle and NGINX config passed. The TOTP
tests use the final six digits of the SHA-1 vectors from [RFC 6238, Appendix B](https://www.rfc-editor.org/rfc/rfc6238#appendix-B).
The OpenAPI checker validates 114 operations, 66 fixtures and 42 inline examples.

## Browser flow

An isolated Compose stack used admin port 13400, API port 18480 and Mailpit
port 18425. Chromium opened the admin shell at the configured localhost origin.
The browser confirmed anonymous and pre-MFA denial, the pending cookie
attributes, a real Mailpit code, TOTP enrollment, ten recovery codes and
protected audit access. A reload restored the full session. Sign-out removed
the session cookie and subsequent protected reads returned 401. The probe kept
the email code, factor, recovery codes and cookies in memory.

## Staff and mobile regression

```sh
ANIMAL_SOS_API_PORT=18481 ANIMAL_SOS_ADMIN_PORT=13401 ANIMAL_SOS_MAILPIT_PORT=18426 \
  make test-staff-auth COMPOSE_PROJECT_NAME=animal-sos-asos010-integration
```

Passed on a clean PostgreSQL volume through the admin reverse proxy. The probe
ran the actual bootstrap CLI and checked unknown and repeated bootstrap denial.
It exercised a real Mailpit code, pending rotation, one-time TOTP and recovery
proofs, encrypted setup storage, origin and CSRF checks, step-up expiry and the
last-admin guard. Concurrent grants produced one change and a stable replay.
Scoped audit filters and cursors denied cross-region and cross-actor access.
Revoked roles and account suspension invalidated old sessions even after
access was granted again. Logout cleared the full cookie.

The existing mobile auth integration passed all six scenarios against the
staff-aware API with migration 0003 applied. This confirms that the shared
email and rate-limit changes preserve the mobile login and refresh paths.

## Limits

The checks exercise a synthetic bootstrap account and the local admin shell.
Provisioning a real initial account and running a production environment
require separate setup. Role operations and step-up are API flows. The browser
shell exposes sign-in, session grants, audit and sign-out.
