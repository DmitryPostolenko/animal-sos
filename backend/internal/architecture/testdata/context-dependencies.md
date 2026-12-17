# Direct context-bridge dependencies

This exact baseline lists production Go package-to-package imports from
application composition or between capability packages. It does not certify
runtime transaction or schema isolation. Same-capability imports, third-party
libraries, platform helpers, SQL, triggers and generated packages are outside
this list. Every added or retired edge must be deliberate. Concrete legacy
roots may be imported by the app. The first Rescue assembly may import only
the Cases root and Messaging and Media PostgreSQL assemblies; this is not a
permission for business layers or other cross-context implementations.
Participants assembly is permitted to import only its legacy Responders
entry point and the existing injected contracts for this slice.

<!-- context-edges:start -->
| Source | Target | Kind |
| --- | --- | --- |
| `internal/app` | `internal/modules/cases` | app assembly |
| `internal/app` | `internal/modules/cases/contract` | contract |
| `internal/app` | `internal/modules/deletion/wiring/postgres` | app assembly |
| `internal/app` | `internal/modules/geo/wiring/postgres` | app assembly |
| `internal/app` | `internal/modules/identity/wiring/postgres` | app assembly |
| `internal/app` | `internal/modules/media` | app assembly |
| `internal/app` | `internal/modules/media/wiring/postgres` | app assembly |
| `internal/app` | `internal/modules/messaging/wiring/postgres` | app assembly |
| `internal/app` | `internal/modules/moderation/wiring/postgres` | app assembly |
| `internal/app` | `internal/modules/moderation/contract` | contract |
| `internal/app` | `internal/modules/notifications/wiring/postgres` | app assembly |
| `internal/app` | `internal/modules/participants/wiring/postgres` | app assembly |
| `internal/app` | `internal/modules/publicconfig` | app assembly |
| `internal/app` | `internal/modules/rescue/wiring/postgres` | app assembly |
| `internal/app` | `internal/modules/responders/wiring/postgres` | app assembly |
| `internal/app` | `internal/modules/staff` | app assembly |
| `internal/modules/cases` | `internal/modules/geo/contract` | contract |
| `internal/modules/cases` | `internal/modules/identity/contract` | contract |
| `internal/modules/cases/internal/application` | `internal/modules/identity/contract` | contract |
| `internal/modules/cases/internal/application/command` | `internal/modules/geo/contract` | contract |
| `internal/modules/cases/internal/application/command` | `internal/modules/identity/contract` | contract |
| `internal/modules/cases/internal/application/model` | `internal/modules/geo/contract` | contract |
| `internal/modules/cases/internal/application/query` | `internal/modules/geo/contract` | contract |
| `internal/modules/cases/internal/application/query` | `internal/modules/identity/contract` | contract |
| `internal/modules/cases/internal/infrastructure/postgres` | `internal/modules/geo/contract` | contract |
| `internal/modules/cases/internal/infrastructure/postgres` | `internal/modules/identity/contract` | contract |
| `internal/modules/cases/internal/transport/http` | `internal/modules/geo/contract` | contract |
| `internal/modules/cases/internal/transport/http` | `internal/modules/identity/contract` | contract |
| `internal/modules/deletion/application` | `internal/modules/identity/contract` | contract |
| `internal/modules/deletion/infrastructure/postgres` | `internal/modules/cases/contract` | contract |
| `internal/modules/deletion/infrastructure/postgres` | `internal/modules/identity/contract` | contract |
| `internal/modules/deletion/infrastructure/postgres` | `internal/modules/media/contract` | contract |
| `internal/modules/deletion/infrastructure/postgres` | `internal/modules/messaging/contract` | contract |
| `internal/modules/deletion/infrastructure/postgres` | `internal/modules/notifications/contract` | contract |
| `internal/modules/deletion/infrastructure/postgres` | `internal/modules/staff/contract` | contract |
| `internal/modules/deletion/transport/http` | `internal/modules/identity/contract` | contract |
| `internal/modules/deletion/wiring/postgres` | `internal/modules/cases/contract` | contract |
| `internal/modules/deletion/wiring/postgres` | `internal/modules/identity/contract` | contract |
| `internal/modules/deletion/wiring/postgres` | `internal/modules/media/contract` | contract |
| `internal/modules/deletion/wiring/postgres` | `internal/modules/messaging/contract` | contract |
| `internal/modules/deletion/wiring/postgres` | `internal/modules/notifications/contract` | contract |
| `internal/modules/deletion/wiring/postgres` | `internal/modules/staff/contract` | contract |
| `internal/modules/deletion` | `internal/modules/identity/contract` | contract |
| `internal/modules/geo` | `internal/modules/identity/contract` | contract |
| `internal/modules/geo/transport/http` | `internal/modules/identity/contract` | contract |
| `internal/modules/geo/wiring/postgres` | `internal/modules/identity/contract` | contract |
| `internal/modules/media/application` | `internal/modules/identity/contract` | contract |
| `internal/modules/media/application/command` | `internal/modules/identity/contract` | contract |
| `internal/modules/media/application/query` | `internal/modules/identity/contract` | contract |
| `internal/modules/media/infrastructure/postgres` | `internal/modules/identity/contract` | contract |
| `internal/modules/media/transport/http` | `internal/modules/identity/contract` | contract |
| `internal/modules/media/wiring/postgres` | `internal/modules/identity/contract` | contract |
| `internal/modules/messaging/application/command` | `internal/modules/identity/contract` | contract |
| `internal/modules/messaging/application/query` | `internal/modules/identity/contract` | contract |
| `internal/modules/messaging/application` | `internal/modules/identity/contract` | contract |
| `internal/modules/messaging/infrastructure/postgres` | `internal/modules/cases/contract` | contract |
| `internal/modules/messaging/infrastructure/postgres` | `internal/modules/identity/contract` | contract |
| `internal/modules/messaging/transport/http` | `internal/modules/identity/contract` | contract |
| `internal/modules/messaging/wiring/postgres` | `internal/modules/cases/contract` | contract |
| `internal/modules/messaging/wiring/postgres` | `internal/modules/identity/contract` | contract |
| `internal/modules/moderation/application` | `internal/modules/identity/contract` | contract |
| `internal/modules/moderation/infrastructure/postgres` | `internal/modules/identity/contract` | contract |
| `internal/modules/moderation/transport/http` | `internal/modules/identity/contract` | contract |
| `internal/modules/moderation/wiring/postgres` | `internal/modules/identity/contract` | contract |
| `internal/modules/notifications/application/command` | `internal/modules/identity/contract` | contract |
| `internal/modules/notifications/application/job` | `internal/modules/cases/contract` | contract |
| `internal/modules/notifications/application/query` | `internal/modules/identity/contract` | contract |
| `internal/modules/notifications/application` | `internal/modules/identity/contract` | contract |
| `internal/modules/notifications/infrastructure/postgres` | `internal/modules/cases/contract` | contract |
| `internal/modules/notifications/infrastructure/postgres` | `internal/modules/identity/contract` | contract |
| `internal/modules/notifications/transport/http` | `internal/modules/identity/contract` | contract |
| `internal/modules/notifications/wiring/postgres` | `internal/modules/cases/contract` | contract |
| `internal/modules/notifications/wiring/postgres` | `internal/modules/identity/contract` | contract |
| `internal/modules/participants/wiring/postgres` | `internal/modules/cases/contract` | contract |
| `internal/modules/participants/wiring/postgres` | `internal/modules/geo/contract` | contract |
| `internal/modules/participants/wiring/postgres` | `internal/modules/identity/contract` | contract |
| `internal/modules/participants/wiring/postgres` | `internal/modules/notifications/contract` | contract |
| `internal/modules/participants/wiring/postgres` | `internal/modules/responders/wiring/postgres` | Participants assembly |
| `internal/modules/publicconfig` | `internal/modules/geo/contract` | contract |
| `internal/modules/publicconfig/application/query` | `internal/modules/cases/contract` | contract |
| `internal/modules/publicconfig/application/query` | `internal/modules/geo/contract` | contract |
| `internal/modules/rescue/wiring/postgres` | `internal/modules/cases` | Rescue assembly |
| `internal/modules/rescue/wiring/postgres` | `internal/modules/geo/contract` | contract |
| `internal/modules/rescue/wiring/postgres` | `internal/modules/identity/contract` | contract |
| `internal/modules/rescue/wiring/postgres` | `internal/modules/media/wiring/postgres` | Rescue assembly |
| `internal/modules/rescue/wiring/postgres` | `internal/modules/media/contract` | contract |
| `internal/modules/rescue/wiring/postgres` | `internal/modules/messaging/wiring/postgres` | Rescue assembly |
| `internal/modules/responders/application/command/fingerprint` | `internal/modules/geo/contract` | contract |
| `internal/modules/responders/application/command` | `internal/modules/geo/contract` | contract |
| `internal/modules/responders/application/command` | `internal/modules/identity/contract` | contract |
| `internal/modules/responders/application/command` | `internal/modules/notifications/contract` | contract |
| `internal/modules/responders/application/query` | `internal/modules/identity/contract` | contract |
| `internal/modules/responders/application` | `internal/modules/geo/contract` | contract |
| `internal/modules/responders/application` | `internal/modules/identity/contract` | contract |
| `internal/modules/responders/infrastructure/postgres` | `internal/modules/geo/contract` | contract |
| `internal/modules/responders/infrastructure/postgres` | `internal/modules/identity/contract` | contract |
| `internal/modules/responders/transport/http` | `internal/modules/geo/contract` | contract |
| `internal/modules/responders/transport/http` | `internal/modules/identity/contract` | contract |
| `internal/modules/responders/wiring/postgres` | `internal/modules/cases/contract` | contract |
| `internal/modules/responders/wiring/postgres` | `internal/modules/geo/contract` | contract |
| `internal/modules/responders/wiring/postgres` | `internal/modules/identity/contract` | contract |
| `internal/modules/responders/wiring/postgres` | `internal/modules/notifications/contract` | contract |
| `internal/modules/staff` | `internal/modules/cases/contract` | contract |
| `internal/modules/staff` | `internal/modules/identity/contract` | contract |
| `internal/modules/staff` | `internal/modules/media/contract` | contract |
| `internal/modules/staff/internal/application` | `internal/modules/cases/contract` | contract |
| `internal/modules/staff/internal/application` | `internal/modules/deletion/contract` | contract |
| `internal/modules/staff/internal/application` | `internal/modules/geo/contract` | contract |
| `internal/modules/staff/internal/application` | `internal/modules/identity/contract` | contract |
| `internal/modules/staff/internal/application` | `internal/modules/media/contract` | contract |
| `internal/modules/staff/internal/application` | `internal/modules/messaging/contract` | contract |
| `internal/modules/staff/internal/application` | `internal/modules/moderation/contract` | contract |
| `internal/modules/staff/internal/application` | `internal/modules/notifications/contract` | contract |
| `internal/modules/staff/internal/application` | `internal/modules/responders/contract` | contract |
| `internal/modules/staff/internal/infrastructure/postgres` | `internal/modules/cases/contract` | contract |
| `internal/modules/staff/internal/infrastructure/postgres` | `internal/modules/deletion/contract` | contract |
| `internal/modules/staff/internal/infrastructure/postgres` | `internal/modules/geo/contract` | contract |
| `internal/modules/staff/internal/infrastructure/postgres` | `internal/modules/identity/contract` | contract |
| `internal/modules/staff/internal/infrastructure/postgres` | `internal/modules/media/contract` | contract |
| `internal/modules/staff/internal/infrastructure/postgres` | `internal/modules/messaging/contract` | contract |
| `internal/modules/staff/internal/infrastructure/postgres` | `internal/modules/moderation/contract` | contract |
| `internal/modules/staff/internal/infrastructure/postgres` | `internal/modules/notifications/contract` | contract |
| `internal/modules/staff/internal/infrastructure/postgres` | `internal/modules/responders/contract` | contract |
| `internal/modules/staff/internal/transport/http` | `internal/modules/cases/contract` | contract |
| `internal/modules/staff/internal/transport/http` | `internal/modules/geo/contract` | contract |
| `internal/modules/staff/internal/transport/http` | `internal/modules/moderation/contract` | contract |
<!-- context-edges:end -->
