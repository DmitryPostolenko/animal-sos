package animalsos.cases

import animalsos.FeatureClients
import animalsos.auth.HttpAuthApi
import animalsos.auth.SecureSessionStore
import animalsos.auth.SessionRepository
import animalsos.drafts.Draft
import animalsos.drafts.DraftAnimal
import animalsos.drafts.DraftObservation
import animalsos.drafts.DraftSituation
import animalsos.drafts.DraftUrgency
import animalsos.location.GeoPoint
import animalsos.network.ApiTransport
import animalsos.report.LocationSelection
import io.ktor.client.HttpClient
import kotlin.time.Instant

internal object HttpFixtures {
    fun responderProfile() = """{
        "id":"$ownerId","verification_status":"pending_review","display_name":"DEMO Applicant","organization_name":null,
        "verification_contact":{"type":"email","value":"demo@example.invalid"},"region_id":"$regionId",
        "area_center":null,"radius_m":null,"animal_types":["dog"],"requested_capabilities":["basic_assistance"],
        "approved_capabilities":[],"availability":"paused","notification_preferences":{"new_case_push":false},
        "requested_area":{"id":"$draftId","area_center":{"lat":0.25,"lon":0.5},"radius_m":2000}}"""

    fun features(client: HttpClient, newRefreshKey: () -> String = { error("Unexpected refresh") }): FeatureClients {
        val sessions = caseSessions(client, newRefreshKey)
        return FeatureClients(ApiTransport(client, baseUrl, sessions))
    }

    private fun caseSessions(client: HttpClient, newRefreshKey: () -> String): SessionRepository {
        val store = object : SecureSessionStore {
            private var session: String? = """{
                "owner_id":"$ownerId","access_token":"demo-case-access","access_expires_at":"2026-11-25T12:00:00Z",
                "refresh_token":"demo-case-refresh","refresh_expires_at":"2026-12-24T12:00:00Z"
            }"""

            override fun read(): String? = session
            override fun write(value: String) { session = value }
            override fun clear() { session = null }
        }
        return SessionRepository(
            api = HttpAuthApi(client, baseUrl),
            store = store,
            newRefreshKey = newRefreshKey,
            now = { Instant.parse(observedAt) },
        )
    }

    fun draft() = Draft(
        clientRequestId = draftId,
        ownerId = ownerId,
        location = LocationSelection().select(GeoPoint(11.2345, 22.3456)).confirm(),
        description = "DEMO report",
        observedAtEpochMillis = Instant.parse(observedAt).toEpochMilliseconds(),
        lastActivityEpochMillis = Instant.parse(observedAt).toEpochMilliseconds(),
        animalType = DraftAnimal.Dog,
        situation = DraftSituation.Injured,
        urgency = DraftUrgency.Standard,
        observations = setOf(DraftObservation.NearTraffic, DraftObservation.CannotStand),
        privateLandmark = "DEMO landmark",
        reporterIsNearby = true,
        ugcRulesVersion = "demo-ugc-v1",
    )

    fun summary(id: String = caseId, point: String = """{"lat":11.2,"lon":22.3}""") = """{
        "id":"$id","animal_type":"dog","situation":"injured","status":"open","observed_at":"$observedAt",
        "updated_at":"2026-11-24T12:02:00Z","approximate_point":$point,"district":null}"""

    fun assignee(reporter: String = otherOwner, responder: String = ownerId) =
        summary().replace("\"status\":\"open\"", "\"status\":\"accepted\"").dropLast(1) + """,
        "reporter_id":"$reporter","region_id":"$regionId","version":4,"response_state":"assigned",
        "location":{"lat":11.2345,"lon":22.3456,"source":"manual","accuracy_m":null},
        "private_landmark":"DEMO landmark","description":"DEMO report","observations":[],"urgency":"standard",
        "location_updated_at":null,"reporter_is_nearby":true,"media":[],"closed_at":null,"outcome":null,
        "outcome_note":null,"cancel_reason":null,"related_case_id":null,"duplicate_of_case_id":null,
        "reporter_phone":null,
        "assignment":{"id":"$draftId","responder_id":"$responder","responder_display_name":null,
        "organization_id":null,"started_at":"$observedAt"}}"""

    fun participant(reporter: String = ownerId, id: String = caseId) = summary(id).dropLast(1) + """,
        "reporter_id":"$reporter","region_id":"$regionId","version":3,"response_state":"not_evaluated",
        "location":{"lat":11.2345,"lon":22.3456,"source":"manual","accuracy_m":null},
        "private_landmark":"DEMO landmark","description":"DEMO report","media":[],"assignment":null}"""

    const val baseUrl = "http://localhost:18080"
    const val ownerId = "24bcbbad-548e-4420-94e0-80d072df1361"
    const val otherOwner = "24bcbbad-548e-4420-94e0-80d072df1362"
    const val draftId = "24bcbbad-548e-4420-94e0-80d072df1363"
    const val caseId = "24bcbbad-548e-4420-94e0-80d072df1364"
    const val regionId = "24bcbbad-548e-4420-94e0-80d072df1365"
    const val observedAt = "2026-11-24T12:00:00Z"
}
