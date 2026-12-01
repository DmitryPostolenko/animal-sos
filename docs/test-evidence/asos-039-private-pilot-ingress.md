# ASOS-039 private pilot ingress checks

Date: 2026-12-01. Base: `4b63523`. macOS arm64, Docker Compose 5.7.1,
local PostgreSQL/PostGIS and Mailpit, and an Android API 36 emulator.
Use the [private pilot runbook](../runbooks/private-pilot.md) to reproduce
the routing and revision checks.

## Compose and HTTPS

- The rendered production overlay mapped only Caddy to host loopback on
  ports 18088 and 18089. The API, admin and database had no published ports.
  The production Compose stack also ran locally with synthetic data. The
  worker and API started after the disposable journal directory was assigned
  the required owner and permissions. The tester and operator smoke checks
  passed on separate loopback ports.
- The isolated dev rehearsal ran the same Caddy site routes behind a local
  TLS proxy. A client with the test CA read the API config over HTTPS.
  Clients using default trust rejected the test certificate.
  The loopback readiness probe passed through the API proxy and failed when
  the synthetic API stopped.
- The tester listener returned 404 for the root, the exact staff API prefix
  and a staff sign-in path, the account-deletion webpage, readiness and the
  Mailpit probe path. The separate loopback Mailpit TLS listener returned
  a valid message-search response with the test CA. The operator listener
  served its dashboard and the account-deletion webpage on a separate port.
- Review the real tailnet grants, port restrictions and certificate from
  invited and uninvited devices before live acceptance.

## Policy export and Android

- Four synthetic source editions exported to 12 UTF-8 text files and a single
  revision manifest. Export preserved subsection titles, table contents and
  link destinations. Scratch copies of the four original draft layouts with
  synthetic values kept the effective date, including the Ukrainian version
  line written with an em dash. Unresolved placeholders, a mislabeled section,
  separator-only bodies and revisions inconsistent across editions were
  rejected before output.
- The three revisions in the HTTPS API response matched the export. A replay
  with a stale Terms revision failed the check.
- The locally signed release contained all 12 exported texts. Android's
  default TLS stack rejected the untrusted rehearsal CA on the emulator.
- A separate test copy used the rehearsal DNS mapping and trusted only the
  test CA for the fixture hostname and emulator host IP. The API traffic
  traversed both Caddy layers. The test read the synthetic email through the
  separate Compose TLS listener. It compared the full rendered policy text to
  the bundled assets across all four languages, verified sign-in, renewed identity policy acceptance and
  published a synthetic case after Community Rules acceptance. The first
  pass recorded one open case and one acceptance for the fixture version pair.
- GitHub Actions and external provider keys were unnecessary for the checks.
  Live hostname, operator and tester access, distribution signing and
  physical-device acceptance remain open.
