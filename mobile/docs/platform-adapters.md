# Native platform adapters

Shared code owns SDK-free boundaries. The Android and Swift hosts own native
SDKs, lifecycle and platform configuration. Adapters do not grant server roles
or change case eligibility.

## Push registration

`PushRegistration.availability()` reports `NotConfigured` or
`ConfigurationPresent`. It does not initialize Firebase, request permission,
obtain a token or register a device. Configuration presence is not proof of
permission, token readiness or delivery.

Android reads the existing Firebase app registry. iOS first checks for a bundled
GoogleService-Info.plist, then an already configured default Firebase app. A
programmatically configured iOS app without that file is outside this initial
configuration path. With the current absent configuration, both return
`NotConfigured` and the map/draft flow remains independent of messaging.

The native hosts link Firebase Messaging: Android BoM35.1.0 and Apple SDK13.1.1.
Android removes FirebaseInitProvider and POST_NOTIFICATIONS from the merged
manifest. Messaging auto-init, Analytics collection and default Firebase Core
data collection are false. iOS disables Messaging auto-init, app-delegate
swizzling and Firebase Core default data collection. The app does not configure
Firebase or instantiate a messaging client. No token is logged or persisted.

These switches are not a complete consent or privacy implementation for a later
configured installation. Native transitive libraries may execute startup hooks;
for example, Apple GoogleDataTransport registers local components at load time.
No traffic-capture claim is made. A configured flow needs a separate review of
SDK initialization, installation identifiers, cached tokens and disclosures.

## Required provider work

ASOS-023 implements permission handling, explicit configuration, token acquisition
and refresh, authenticated server binding, revocation and safe navigation. Keep
permission denied, unavailable configuration and provider failures distinct from
successful registration. Recheck current server access before showing a case
from a notification.

Use dedicated Animal SOS Firebase app configurations for the final Android
application ID and iOS bundle ID. iOS also needs push capability, signing,
provisioning and APNs credentials connected to that Firebase project. Never
place service-account or APNs private keys in the client or repository.
The present development app IDs are not a production configuration decision.

Run foreground/background/cold-start delivery and permission scenarios only with
the required test setup and authorization. The compile and unconfigured-launch
results are recorded in [push evidence](../../docs/test-evidence/p0-push.md).

## Platform support

`SupportBilling.availability()` currently returns `Disabled` on both platforms.
There is no catalog, checkout UI, store connection or transaction observer in
application startup. One-time and monthly support remain off. The draft and
rescue boundaries do not depend on a purchase result.

The Android host pins Play Billing9.1.0. Explicit instrumentation may construct and dispose an unconnected BillingClient
on an offline test emulator; the ordinary test suite and application adapter
do not construct one. The SDK queues diagnostics even when disconnected, so
the test queue must be removed before reconnecting. iOS uses StoreKit2 from the installed SDK.
A DEMO consumable catalog belongs only to the native test target. The opt-in
AnimalSOSStoreKit scheme probes local StoreKit APIs; normal launch has no StoreKit test
configuration and no fixture catalog.

ASOS-030/031 must add the real catalog, pending/cancelled/failed outcomes,
server-verified ledger, idempotent processing and unfinished-transaction recovery.
Finish/consume must follow durable successful processing; a pending purchase
must not appear confirmed. Support never changes permissions or case priority.
A repeatable consumable does not grant a permanent restorable entitlement.

The final local catalog/purchase/unfinished probe passes. Its earlier empty
result on the new simulator remains unexplained; product recovery and server-ledger
handling still need separate implementation and store evidence.

See [billing evidence](../../docs/test-evidence/p0-billing.md) for local results
and the separate Apple sandbox and Play license-tester prerequisites.
