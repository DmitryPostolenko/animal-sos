# Bulgarian pilot policy drafts

Prepared on 2026-11-27. Each edition includes the Terms of Use, Privacy Notice
and Community Rules. All editions describe the Bulgarian pilot. The Ukrainian
edition is a language option for that pilot. Launching in Ukraine requires
separate local review.

- [English](en.md)
- [Bulgarian](bg.md)
- [Ukrainian](uk.md)
- [Russian](ru.md)

## Review before publication

| Area | Draft approach and release work |
| --- | --- |
| Operator, eligibility and contacts | Confirm the controller's legal name, postal address and operating entity, pilot age threshold, monitored support/privacy and illegal-content channels, and an effective date and version for each document. Confirm whether a data protection officer is required. Make the stated channels usable by people outside the app. |
| Lawful bases and disclosures | Map each actual purpose to a documented basis. Confirm which data is necessary for the service, record the balancing assessment for purposes using legitimate interests, and identify legal obligations. Disclose any other enabled processing, whether provision is required and the consequences of withholding it. Distinguish OS permissions from consent under GDPR. Review Article 14 duties for personal data supplied by reporters or volunteers about other people. Document SDKs, recipients, processing locations and any applicable transfer mechanism and safeguards. Publish the relevant details with the notice. |
| Public and private data | The [specification](../../specification.md) describes an approximate public point and restricted exact coordinates, photos and messages. Confirm the staged client and API expose only the documented fields. Confirm optional location, photo, maps and push disclosures against the exact signed build, including whether a tile provider receives connection or viewport data. |
| Account deletion and retention | Test the in-app and public request paths, fresh email authentication, revocation, cleanup and deletion replay before allowing a restore to serve traffic. The draft periods come from the specification, including primary cleanup within 30 days and backup rotation within 35 days. Verify timers, exceptions, audit minimization and cleanup from all enabled providers. Publish the final deletion URL and confirm retention promises before including them in the public notice. See the [deletion runbook](../../runbooks/user-deletion.md). |
| Moderation | Confirm in-app reports, user blocking, decisions with reasons and a review route on the staged build. Prepare an electronic channel for notices about potentially illegal content. Determine hosting or online-platform classification and duties under the DSA, including whether any size-based exceptions apply. Plan for decision responses and appeals within applicable legal deadlines. |
| Onboarding and store | The email-code sign-in records acceptance of the Terms of Use and acknowledgment of the Privacy Notice. The report form collects acceptance of the current Community Rules before submission. The profile supports confirming updated Terms and Privacy Notice. Provide a separate choice for optional processing that relies on consent. Check that privacy and deletion links are externally accessible. Reconcile disclosure, Data safety answers and store declarations with the signed Android build when Play Console access is available. |
| Language review | Have reviewers check all four editions against the approved Bulgarian pilot policy text. The app currently has English and Bulgarian UI resources. Policy localization does not add Russian or Ukrainian UI resources. |

The drafts describe [approved product direction](../pilot-decisions.md),
including the registration choices and separate ordinary and specialized
claim eligibility. Verify the flow on the signed pilot build before making
the corresponding statements to users. Review these documents with a qualified Bulgarian
privacy and platform-law adviser before adoption. Complete the placeholders
and remove draft wording only after the relevant decisions and checks.

## Sources

- GDPR Articles 5, 6, 12–22, 28, 32 and 44 onward cover data minimization,
  lawful bases, transparency and user rights, processors, security and
  international transfers. The rights-response timeline and account cleanup
  target describe separate obligations. [GDPR official text](https://eur-lex.europa.eu/eli/reg/2016/679/oj/eng)
- Article 25c of Bulgaria's Personal Data Protection Act requires parental
  or guardian consent for consent-based processing of data about children
  under 14. Decide the app and volunteering age rules separately, considering
  contractual capacity, participant safety and the actual processing. The
  Bulgarian pilot notice includes the authority's complaint route.
  [Bulgarian Personal Data Protection Act](https://cpdp.bg/en/legislation/personal-data-protection-act/)
  · [Bulgarian data protection complaints](https://cpdp.bg/en/lodging-complaints-and-alerts/)
- DSA Articles 14, 16 and 17 address terms transparency, notices and reasons
  for restrictions where applicable. Assess Articles 19–21 for the
  actual service and organization. [DSA official text](https://eur-lex.europa.eu/eli/reg/2022/2065/oj/eng)
  · [Bulgarian Communications Regulation Commission](https://crc.bg/en/rubrics/821/responsibilities)
- Google Play requires applicable UGC controls and disclosures. Apps offering
  account creation need both an in-app deletion path and a web resource for
  account and associated data deletion.
  [Google Play UGC](https://support.google.com/googleplay/android-developer/answer/9876937?hl=en)
  · [User Data](https://support.google.com/googleplay/android-developer/answer/10144311?hl=en)
  · [Account deletion](https://support.google.com/googleplay/android-developer/answer/13327111?hl=en)
- For a later Ukraine rollout, review the actual controller and data flows
  against local rules, including notice, data subject rights, lawful bases
  and transfers. [Ukraine personal data protection law](https://zakon.rada.gov.ua/laws/show/2297-17#Text)
