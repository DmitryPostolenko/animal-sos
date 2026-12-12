# Closed pilot decisions

Recorded on 2026-11-27. ASOS-037 implements the registration and ordinary
claim rules. The rollout and operating decisions guide pilot preparation.

## Rollout and case handling

- Start with an Android pilot in Bulgaria. Ukraine is a possible later market.
  Approve the Bulgarian service area before enabling it. Android distribution
  through Google Play awaits Console access. The iOS/App Store release is paused.
- During email registration ask, "How would you like to use Animal SOS?"
  Offer "I need help for an animal", "I can help an animal" and "Both".
  Keep the selection editable. Reporting and volunteering are separate abilities.
- Collect the basic responder profile, including service area and availability,
  as part of registration for users who opt to help. They can see and claim
  eligible ordinary cases immediately after completing that flow.
  Specialized claims require manual approval for the relevant capabilities.
- Use the server-side allowlist to determine eligible ordinary claims. Keep unknown or restricted assignments behind the
  appropriate eligibility check. Apply existing region, availability, block,
  private-data and assignment rules to both paths. Preserve the single active
  primary responder constraint, and deny self-claims and unauthorized role or
  capability changes.
- Staff handle moderation, specialist verification and exceptions. Volunteers
  choose eligible ordinary cases directly. Publish staff availability only
  after it is confirmed.
- Verified local contacts give a reporter a fallback when a case has no
  volunteer or lies outside active coverage. Examples include a veterinary
  clinic, an animal organization or a municipal service. A human checks the
  published details, service area, hours and verification date. Show applicable
  entries where available. A listing does not imply a partnership or guarantee
  availability.

## Release preparation

The [M0 checklist](m0-checklist.md) keeps the full milestone acceptance gates.
An Android-only pilot does not provide evidence for iOS. Use the
[policy drafts](policy-drafts/README.md) and [pilot options](closed-pilot-options.md)
to prepare the Android release. See the
[local evidence](../test-evidence/asos-037-volunteer-onboarding.md) for
registration and eligibility verification.
