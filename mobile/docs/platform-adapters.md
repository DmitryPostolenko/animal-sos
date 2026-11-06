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
