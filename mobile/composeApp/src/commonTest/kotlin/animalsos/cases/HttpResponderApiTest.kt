package animalsos.cases

import animalsos.auth.AuthApiError
import animalsos.auth.configureAuthClient
import animalsos.cases.HttpFixtures.assignee
import animalsos.cases.HttpFixtures.caseId
import animalsos.cases.HttpFixtures.draftId
import animalsos.cases.HttpFixtures.features
import animalsos.cases.HttpFixtures.otherOwner
import animalsos.cases.HttpFixtures.ownerId
import animalsos.cases.HttpFixtures.participant
import animalsos.cases.HttpFixtures.regionId
import animalsos.cases.HttpFixtures.responderProfile
import animalsos.cases.HttpFixtures.summary
import animalsos.drafts.DraftAnimal
import animalsos.drafts.DraftObservation
import animalsos.location.GeoPoint
import animalsos.network.CaseResponseError
import animalsos.responder.AssignmentList
import animalsos.responder.ContactType
import animalsos.responder.ResponderApplication
import animalsos.responder.ResponderArea
import animalsos.responder.ResponderAvailability
import animalsos.responder.ResponderCapability
import animalsos.responder.ResponderContact
import animalsos.responder.ResponderProfilePatch
import animalsos.responder.VerificationStatus
import animalsos.wire.parseObject
import io.ktor.client.HttpClient
import io.ktor.client.engine.mock.MockEngine
import io.ktor.client.engine.mock.respond
import io.ktor.client.engine.mock.toByteArray
import io.ktor.http.HttpHeaders
import io.ktor.http.HttpMethod
import io.ktor.http.HttpStatusCode
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertFalse
import kotlin.test.assertNotNull
import kotlin.test.assertNull
import kotlin.test.assertTrue
import kotlinx.coroutines.test.runTest

class HttpResponderApiTest {
    @Test
    fun responderRequestsAreOwnerScopedAndRejectParticipantDataInEligibleRows() = runTest {
        var requests = 0
        var pages = 0
        val engine = MockEngine { request ->
            requests++
            assertEquals("Bearer demo-case-access", request.headers[HttpHeaders.Authorization])
            assertEquals("no-store", request.headers[HttpHeaders.CacheControl])
            when (request.url.encodedPath) {
                "/api/v1/responders/application" -> {
                    assertEquals(HttpMethod.Post, request.method)
                    assertEquals(draftId, request.headers["Idempotency-Key"])
                    assertTrue(request.url.parameters.names().isEmpty())
                    val body = parseObject(request.body.toByteArray().decodeToString())
                    assertEquals(
                        parseObject(
                            """{"display_name":"DEMO Applicant","organization_name":null,
                                "verification_contact":{"type":"email","value":"demo@example.invalid"},
                                "region_id":"$regionId","area_center":{"lat":0.25,"lon":0.5},"radius_m":2000,
                                "animal_types":["dog"],"requested_capabilities":["basic_assistance"],"availability":"paused"}""",
                        ),
                        body,
                    )
                    respond(responderProfile(), HttpStatusCode.Created)
                }
                "/api/v1/me/responder-profile" -> {
                    if (request.method == HttpMethod.Patch) {
                        assertEquals(draftId, request.headers["Idempotency-Key"])
                        assertEquals(
                            parseObject("""{"availability":"paused","notification_preferences":{"new_case_push":false}}"""),
                            parseObject(request.body.toByteArray().decodeToString()),
                        )
                    } else {
                        assertEquals(HttpMethod.Get, request.method)
                        assertNull(request.headers["Idempotency-Key"])
                    }
                    respond(responderProfile())
                }
                "/api/v1/responder/cases" -> {
                    assertEquals(HttpMethod.Get, request.method)
                    assertEquals("eligible", request.url.parameters["scope"])
                    assertEquals("opaque next", request.url.parameters["cursor"])
                    val unsafe = if (++pages == 2) """ ,"private_landmark":"DEMO private"""" else ""
                    val item = summary().dropLast(1) + """,
                        "observations":["not_moving"],"urgency":"urgent","version":2,
                        "approximate_distance_m":1000,"media_placeholders":[]$unsafe}"""
                    respond("""{"scope":"eligible","items":[$item],"next_cursor":null}""")
                }
                else -> error("Unexpected responder API route")
            }
        }

        HttpClient(engine) { configureAuthClient() }.use { client ->
            val api = features(client).responders
            val application = ResponderApplication(
                "DEMO Applicant", null, ResponderContact(ContactType.Email, "demo@example.invalid"),
                regionId, ResponderArea(GeoPoint(0.25, 0.5), 2_000), setOf(DraftAnimal.Dog),
                setOf(ResponderCapability.BasicAssistance), ResponderAvailability.Paused,
            )
            val changes = ResponderProfilePatch(availability = ResponderAvailability.Paused, newCasePush = false)
            assertFailsWith<AuthApiError> { api.profile(otherOwner) }
            assertFailsWith<AuthApiError> { api.apply(otherOwner, draftId, application) }
            assertFailsWith<AuthApiError> { api.update(otherOwner, draftId, changes) }
            assertFailsWith<AuthApiError> { api.eligibleCases(otherOwner) }
            assertEquals(0, requests)

            assertEquals(VerificationStatus.Pending, api.apply(ownerId, draftId, application).status)
            assertEquals(2_000, api.profile(ownerId).proposedArea?.area?.radiusMeters)
            assertFalse(api.update(ownerId, draftId, changes).newCasePush)
            val eligible = api.eligibleCases(ownerId, "opaque next").items.single()
            assertEquals(1_000, eligible.approximateDistanceMeters)
            assertEquals(2L, eligible.version)
            assertEquals(setOf(DraftObservation.NotMoving), eligible.observations)
            assertFailsWith<CaseResponseError> { api.eligibleCases(ownerId, "opaque next") }
        }
    }

    @Test
    fun assignmentCommandsUseConditionalHeadersAndCurrentProjection() = runTest {
        var claims = 0
        var releases = 0
        val engine = MockEngine { request ->
            assertEquals("Bearer demo-case-access", request.headers[HttpHeaders.Authorization])
            assertEquals("no-store", request.headers[HttpHeaders.CacheControl])
            when (request.url.encodedPath) {
                "/api/v1/cases/$caseId/claim" -> {
                    assertEquals(HttpMethod.Post, request.method)
                    assertEquals(draftId, request.headers["Idempotency-Key"])
                    assertEquals("\"3\"", request.headers[HttpHeaders.IfMatch])
                    assertTrue(request.body.toByteArray().isEmpty())
                    respond(if (++claims == 1) assignee() else summary())
                }
                "/api/v1/cases/$caseId/release" -> {
                    assertEquals(HttpMethod.Post, request.method)
                    assertEquals(draftId, request.headers["Idempotency-Key"])
                    assertEquals("\"4\"", request.headers[HttpHeaders.IfMatch])
                    assertEquals(
                        parseObject("""{"reason":"DEMO handoff"}"""),
                        parseObject(request.body.toByteArray().decodeToString()),
                    )
                    when (++releases) {
                        1 -> respond(summary())
                        2 -> respond("", HttpStatusCode.NoContent)
                        else -> respond(assignee())
                    }
                }
                else -> error("Unexpected assignment command")
            }
        }
        HttpClient(engine) { configureAuthClient() }.use { client ->
            val api = features(client).assignments
            val claimed = api.claim(ownerId, caseId, 3, draftId)
            assertEquals(GeoPoint(11.2345, 22.3456), claimed.participant?.detail?.exactPoint)
            assertEquals(4L, claimed.participant?.detail?.version)
            assertEquals(CaseStatus.Accepted, claimed.entry.status)
            val current = api.release(ownerId, caseId, 4, draftId, " DEMO handoff ")
            assertEquals(CaseStatus.Open, current?.entry?.status)
            assertNull(current?.participant)
            assertNull(api.release(ownerId, caseId, 4, draftId, "DEMO handoff"))
            assertFailsWith<CaseResponseError> { api.release(ownerId, caseId, 4, draftId, "DEMO handoff") }
            assertNull(api.claim(ownerId, caseId, 3, draftId).participant)
        }
    }

    @Test
    fun assignmentReadsVerifyCurrentAssigneeAndKeepReportedDetailSeparate() = runTest {
        var details = 0
        val engine = MockEngine { request ->
            assertEquals("Bearer demo-case-access", request.headers[HttpHeaders.Authorization])
            when (request.url.encodedPath) {
                "/api/v1/responder/cases" -> {
                    assertEquals("active", request.url.parameters["scope"])
                    assertEquals("active_cursor", request.url.parameters["cursor"])
                    respond("""{"scope":"active","items":[${assignee()}],"next_cursor":null}""")
                }
                "/api/v1/me/cases" -> {
                    assertEquals("accepted", request.url.parameters["scope"])
                    respond("""{"scope":"accepted","items":[${assignee()}],"next_cursor":"accepted_cursor"}""")
                }
                "/api/v1/cases/$caseId" -> {
                    when (++details) {
                        1, 3 -> respond(assignee())
                        2 -> respond(assignee(responder = otherOwner))
                        else -> respond(assignee(reporter = ownerId, responder = otherOwner))
                    }
                }
                else -> error("Unexpected assignment read")
            }
        }
        HttpClient(engine) { configureAuthClient() }.use { client ->
            val clients = features(client)
            assertEquals(caseId, clients.assignments.assignments(ownerId, AssignmentList.Active, "active_cursor").items.single().id)
            assertEquals("accepted_cursor", clients.assignments.assignments(ownerId, AssignmentList.Accepted).nextCursor)
            val assigned = assertNotNull(clients.assignments.assignment(ownerId, caseId).participant)
            assertEquals("DEMO report", assigned.detail.description)
            assertEquals(otherOwner, assigned.reporterId)
            assertNull(assigned.detail.assignedResponderId)
            assertFailsWith<CaseResponseError> { clients.assignments.assignment(ownerId, caseId) }
            assertFailsWith<CaseResponseError> { clients.cases.detail(caseId, ownerId) }
            assertFailsWith<CaseResponseError> { clients.assignments.assignment(ownerId, caseId) }
            assertEquals(otherOwner, clients.cases.detail(caseId, ownerId).assignedResponderId)
        }
    }
}
