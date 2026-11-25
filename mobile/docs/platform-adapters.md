# Native platform adapters

Shared code owns SDK-free boundaries. The Android and Swift hosts own native
SDKs, lifecycle and platform configuration. Adapters do not grant server roles
or change case eligibility.

## Push registration

Signed-in users can enable or disable push on this installation in the inbox.
The platform adapter checks configuration before asking for notification
permission. Android accepts Firebase resource options or an existing default
Firebase app. iOS uses a bundled GoogleService-Info.plist and manually maps its
APNs token to FCM. The hosts disable Firebase default data collection and
Messaging auto-init. Android removes FirebaseInitProvider and declares
POST_NOTIFICATIONS. iOS disables app-delegate swizzling.

Shared code registers the current SDK token with the same installation UUID
used for email sign-in. The adapter persists the opting-in account, registration
intent and confirmed server binding ID. Firebase manages the provider token.
Refresh callbacks and foreground reconciliation require an opted-in, signed-in
account. An interrupted removal is retried after restart. Account changes discard
local opt-in, and successful server logout revokes the session's bindings.

The client reads only the notification UUID from a provider event. A foreground
event refreshes visible state. A tap fetches the persisted inbox entry for the
signed-in recipient, then requests the current case projection before navigating.
The inbox has a separate mark-read action.

## Configured-device checks

The local development API is enabled on the Android emulator and iOS simulator.
A pilot needs an authorized server endpoint, dedicated Firebase app
configuration, and on iOS the push capability, signing, provisioning and APNs
credentials linked to Firebase. Server credentials belong outside mobile
bundles. Test permission, token rotation, foreground receipt and warm/cold taps
on the configured devices separately. The earlier local SDK baseline is in
[push evidence](../../docs/test-evidence/p0-push.md).

## Private photo selection

The report owner can attach a photo after case publication. Android launches
the system single-image picker with its document-picker fallback. The app uses
the one-time content grant. The delegated camera returns its in-memory preview
bitmap, so capture resolution depends on the system camera. Library selection
supports larger source photos. Neither path requests camera or storage
permissions or creates an app capture file.

On iOS, PHPicker grants access to one chosen image. The adapter reads the
provider's temporary file during its callback. ImageIO reads the image type and
dimensions before decoding an oriented thumbnail, including HEIC. The camera
asks for video-device permission only when requested and returns a UIImage.
Cancellation returns to the report, and camera denial or absence leaves the
library choice available.

Both hosts produce a fresh JPEG up to 2048 pixels on the longest side, with
source metadata removed. Library input is limited to 10 MiB and 40 megapixels.
No selected bytes or rendered photo are saved by the app. Signed transfers use
separate HTTP clients with redirects disabled, without disk or cookie caches.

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
