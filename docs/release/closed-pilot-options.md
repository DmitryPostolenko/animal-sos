# Closed Android pilot without new spend

Vendor terms checked on 2026-11-27. Bulgaria is the first pilot country.
Consider Ukraine only after separate approval of coverage, operating hours,
languages, contacts and data handling. iOS and App Store work are paused.
The [M0 checklist](m0-checklist.md) defines full milestone acceptance.

## Hosting and network access

| Option | What it can verify | Conditions |
| --- | --- | --- |
| Local Docker rehearsal | Synthetic end-to-end flows, failure recovery, load and operator training. | Use the development stack with Mailpit, offline map and local test adapters. The [local acceptance evidence](../test-evidence/m0-acceptance.md) records the results. Physical-device releases, remote access and production provider delivery still require their own evidence. |
| Existing host and private network | The preferred candidate for a small remote Android pilot if an approved, existing host and independent backup storage are available. | Reuse always-on capacity. Allow invited Android devices to reach the API over trusted HTTPS. Limit admin access to operators and keep PostgreSQL, the worker and health endpoints off the tester network. An existing private network or a self-hosted WireGuard gateway can avoid a new service subscription if the operator can supply reachability, DNS, trusted TLS and per-peer access. [WireGuard](https://www.wireguard.com/) |
| OCI Always Free | Fallback for a synthetic staging or recovery exercise if there is no suitable existing host. | Oracle typically requires a phone number and card. Compute is home-region only and subject to availability and idle reclamation. Oracle documents A1 Arm capacity equivalent to 2 OCPUs and 12 GB RAM in total. The checked-in [Compose stack](../../infra/compose.prod.yaml) pins PostgreSQL/PostGIS to `linux/amd64`, so A1 requires verified x86 emulation or a separately validated arm64 image change. The AMD micro shape has 1 GB RAM and 1/8 OCPU with burst capacity. Its suitability is unverified. Budget only Always Free resources, excluding 30-day trial credits, and keep backup and journal storage independent of the VM. [Oracle Free Tier](https://docs.oracle.com/en-us/iaas/Content/FreeTier/freetier.htm), [Always Free resources](https://docs.oracle.com/en-us/iaas/Content/FreeTier/freetier_topic-Always_Free_Resources.htm) |

Tailscale Personal is free for up to six users in one tailnet and is intended
for personal, non-commercial use. Confirm that the proposed pilot qualifies
before relying on it. The open-source plan requires an OSI-licensed project.
The discount for eligible registered nonprofits is 50% off list prices. For
an organization-run pilot, confirm the organization's applicable plan or use
an approved existing VPN. The time-limited business trial does not establish
a lasting no-spend route. [Pricing](https://tailscale.com/pricing),
[free plans and discounts](https://tailscale.com/docs/account/manage-plans/free-plans-discounts)

Tailscale Serve can provide tailnet-only HTTPS. Its certificate publishes the
hostname in public Certificate Transparency logs, so choose a neutral name.
The standard deployment expects DNS and public ACME for separate API and admin
hostnames. Adapt and verify private ingress before staging. Preserve the
distinct admin origin, tester and staff access rules, trusted proxy handling
and API rate limiting. Avoid a public endpoint for this route.
[Deployment](../runbooks/deployment.md),
[Tailscale Serve](https://tailscale.com/docs/features/tailscale-serve),
[Tailscale HTTPS](https://tailscale.com/docs/how-to/set-up-https-certificates)

## First private HTTPS test

Private HTTPS options checked on 2026-11-30. For a personal, non-commercial
test with up to six tailnet users, including the owner, use Tailscale Personal
and Serve on an existing Docker host. Serve provides a trusted HTTPS address
under `ts.net`. Each invited tester connects through the Tailscale Android
client. The owner confirms the host, test window, account owner and tester
count. The tester group reaches only the API ingress. Keep staff traffic on
a separate route with operator access.
[Tailscale pricing](https://tailscale.com/pricing),
[Serve](https://tailscale.com/docs/features/tailscale-serve),
[Android client](https://tailscale.com/docs/install/android)

For an organization-run pilot or a larger group, an existing VPN, Docker
host and domain can provide private HTTPS without a new subscription.
Use the domain to obtain a Let's Encrypt certificate through DNS-01 and
serve HTTPS on the private network. A new self-hosted WireGuard gateway
requires a reachable endpoint for peers. Confirm host and DNS access before
selecting this route.
[Let's Encrypt DNS-01](https://letsencrypt.org/docs/challenge-types/#dns-01-challenge)

## Android tester distribution

- **Before Play Console access.** An owner-approved signed APK can be shared
  directly with trusted testers. Firebase App Distribution can also deliver a
  signed APK at no charge on Spark, with a separate Firebase project and tester
  email invitations. Firebase removes releases after 150 days. Google says
  direct sideloading is outside the initial September 2026 enforcement phase,
  with broader Android developer verification planned for 2027. The separate
  Android Developer Console offers free limited distribution for eligible
  personal developers. It requires a payments profile with legal name and
  address and only accepts new package names. Google's detailed help lists
  50 authorized devices, while its plan overview lists 20. Confirm the actual
  limit and installation on intended devices before relying on this route.
  Decide signing and package identity
  before distribution, especially if testers will later update through Play.
  [Android signing](https://developer.android.com/studio/publish/app-signing),
  [developer verification](https://developer.android.com/developer-verification/guides/faq),
  [limited distribution](https://support.google.com/android-developer-console/answer/17131204?hl=en),
  [distribution plans](https://support.google.com/android-developer-console/answer/16640817?hl=en),
  [Firebase pricing](https://firebase.google.com/pricing),
  [Firebase distribution limits](https://firebase.google.com/docs/app-distribution/troubleshooting?platform=android)
- **Once Play Console access is available.** Use the internal track for initial
  QA with up to 100 invited testers. Use a closed track for the agreed cohort
  when the app and account are ready. Google Play requires a Google or
  Workspace account for testers and a one-time US$25 fee for a new developer
  account. Reusing an already-registered account can avoid that new expense.
  For personal accounts created after 2023-11-13, production access requires
  a closed test with at least 12 testers opted in continuously for 14 days,
  followed by an application for production access. Use country targeting on
  the closed track for Bulgaria where appropriate. Targeting follows each
  tester's Play account country and is unavailable on the internal track.
  Apply operational coverage in the API for both tracks.
  [Play registration](https://support.google.com/googleplay/android-developer/answer/6112435?hl=en),
  [testing tracks](https://support.google.com/googleplay/android-developer/answer/9845334?hl=en),
  [new personal account requirements](https://support.google.com/googleplay/android-developer/answer/14151465?hl=en),
  [country targeting](https://support.google.com/googleplay/android-developer/answer/7550024?hl=en)

## Providers and acceptance

The staging base configuration leaves reporting, SMTP, push and private media
off. Enable features only with approved policies, scopes and credentials.
[Deployment runbook](../runbooks/deployment.md),
[provider failure runbook](../runbooks/provider-failure.md)

| Dependency | No-new-spend condition |
| --- | --- |
| Sign-in email | Reuse an approved SMTP relay with implicit TLS and an authenticated sending domain. Brevo's free plan is one candidate, with 300 sends per day and SMTP port 465 available. Verify transactional activation and approved recipients. Delayed or queued messages can outlast an OTP. Mailpit serves synthetic local tests. [Free plan limits](https://help.brevo.com/hc/en-us/articles/208580669-FAQs-What-are-the-limits-of-the-Free-plan), [SMTP requirements](https://help.brevo.com/hc/en-us/articles/115000188150-Troubleshooting-Issues-with-Brevo-SMTP) |
| Private photos | Cloudflare R2 Standard includes 10 GB-month, 1 million Class A and 10 million Class B operations monthly. R2 requires subscription checkout and bills usage beyond the allowance. Treat it as a billing-enabled option and approve cost controls before activation. Keep the bucket private and run the access, deletion and recovery checks. Cases without photos can exercise the core flow while this gate is open. [R2 pricing](https://developers.cloudflare.com/r2/pricing/), [R2 setup](https://developers.cloudflare.com/r2/get-started/) |
| Android notifications | Firebase Cloud Messaging is available at no charge on Spark, which requires no payment method. Use a separate approved project and verify the signed Android build with authorized recipients. The core flow can use the in-app inbox before push is configured. [Firebase pricing](https://firebase.google.com/pricing) |
| Map tiles | MapTiler Free covers non-commercial use and commercial research and development within its limits. Keep attribution visible, confirm the pilot qualifies and manage tile use against the approved quota. The current app uses the offline demo map. Manual confirmation and contact/list access are fallbacks while real tiles and failure handling await device checks. [Cloud terms](https://www.maptiler.com/terms/cloud/), [Cloud pricing](https://www.maptiler.com/cloud/pricing/) |

No new spend assumes available host capacity and existing approved services or
usage within eligible free allowances. Some options still collect account or
tester information, require credentials or add a billing profile. Recheck
provider terms and quotas before opting in.

Start with local synthetic rehearsal. When the owner authorizes remote
staging, use synthetic data first and verify the exact signed build,
private HTTPS and access revocation, provider loss and recovery, host load,
and independent encrypted backup and restore. Real cases and tester invitations
require pilot approval, named operators and responders, verified regional
contacts and approved policies. Android-only staging is partial evidence while
the checklist still requires both platforms. [M0 checklist](m0-checklist.md),
[backup and isolated recovery](../runbooks/backup-restore.md)
