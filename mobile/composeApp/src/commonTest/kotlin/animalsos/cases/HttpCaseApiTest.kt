package animalsos.cases

import animalsos.auth.AuthApiError
import animalsos.auth.HttpAuthApi
import animalsos.auth.SecureSessionStore
import animalsos.auth.SessionRepository
import animalsos.auth.configureAuthClient
import animalsos.auth.parseObject
import animalsos.drafts.Draft
import animalsos.drafts.DraftAnimal
import animalsos.drafts.DraftObservation
import animalsos.drafts.DraftSituation
import animalsos.drafts.DraftUrgency
import animalsos.location.GeoPoint
import animalsos.location.LocationResult
import animalsos.media.HttpPhotoApi
import animalsos.media.Photo
import animalsos.media.PhotoState
import animalsos.media.Sensitivity
import animalsos.media.configureMediaClient
import animalsos.moderation.ComplaintReason
import animalsos.moderation.ComplaintSubject
import animalsos.moderation.ComplaintTarget
import animalsos.notifications.AccountWarning
import animalsos.notifications.InboxCaseRoute
import animalsos.notifications.NotificationType
import animalsos.notifications.ReportReply
import animalsos.report.LocationSelection
import animalsos.responder.AssignmentList
import animalsos.responder.ContactType
import animalsos.responder.ResponderApplication
import animalsos.responder.ResponderArea
import animalsos.responder.ResponderAvailability
import animalsos.responder.ResponderCapability
import animalsos.responder.ResponderContact
import animalsos.responder.ResponderProfilePatch
import animalsos.responder.VerificationStatus
import io.ktor.client.HttpClient
import io.ktor.client.engine.mock.MockEngine
import io.ktor.client.engine.mock.respond
import io.ktor.client.engine.mock.toByteArray
import io.ktor.client.plugins.HttpTimeoutCapability
import io.ktor.http.HttpHeaders
import io.ktor.http.HttpMethod
import io.ktor.http.HttpStatusCode
import io.ktor.http.headersOf
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.async
import kotlinx.coroutines.cancelAndJoin
import kotlinx.coroutines.test.runTest
import kotlinx.serialization.json.jsonArray
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertFalse
import kotlin.test.assertIs
import kotlin.test.assertNotNull
import kotlin.test.assertNull
import kotlin.test.assertTrue
import kotlin.time.Instant

class HttpCaseApiTest {
    @Test
    fun reporterEditsSendOnlyTheConfirmedFieldsWithTheOriginalVersion() = runTest {
        val received = mutableListOf<String>()
        val engine = MockEngine { request ->
            assertEquals("/api/v1/cases/$caseId", request.url.encodedPath)
            assertEquals(HttpMethod.Patch, request.method)
            assertEquals("Bearer demo-case-access", request.headers[HttpHeaders.Authorization])
            assertEquals("\"4\"", request.headers[HttpHeaders.IfMatch])
            assertEquals(caseId, request.headers["Idempotency-Key"])
            received.add(request.body.toByteArray().decodeToString())
            respond(assignee(ownerId, otherOwner))
        }
        HttpClient(engine) { configureAuthClient() }.use { client ->
            val result = caseApi(client).editCase(ownerId, caseId, 4L, caseId, ReporterEdit.Move(GeoPoint(0.5, 0.5)))
            assertEquals(true, result.reporterIsNearby)
            assertEquals(draftId, result.assignmentId)
        }
        assertEquals(parseObject("""{"location":{"lat":0.5,"lon":0.5,"source":"manual","confirmed":true}}"""),
            parseObject(received.single()))
        assertEquals(parseObject("""{"reporter_is_nearby":false}"""), ReporterEdit.Nearby(false).toPatch())
        assertEquals(parseObject("""{"contact_sharing":{"share_with_assignee":false,"phone":null}}"""),
            ReporterEdit.ClearPhone.toPatch())
        assertEquals(parseObject("""{"contact_sharing":{"share_with_assignee":true,"phone":"+1234","assignment_id":"$draftId"}}"""),
            ReporterEdit.SharePhone(draftId, "+1234").toPatch())
        assertFailsWith<IllegalArgumentException> { ReporterEdit.SharePhone(draftId, "1234") }
    }

    @Test
    fun moderationUsesTheCurrentOwnerAndValidatesTheReceiptBeforeSuccess() = runTest {
        var requests = 0
        val engine = MockEngine { request ->
            requests++
            assertEquals("Bearer demo-case-access", request.headers[HttpHeaders.Authorization])
            assertEquals("no-store", request.headers[HttpHeaders.CacheControl])
            assertEquals(draftId, request.headers["Idempotency-Key"])
            assertEquals(HttpMethod.Post, request.method)
            val body = parseObject(request.body.toByteArray().decodeToString())
            when (request.url.encodedPath) {
                "/api/v1/reports" -> {
                    assertEquals(setOf("target_type", "target_id", "reason"), body.keys)
                    assertEquals(ComplaintTarget.entries[requests - 1].wire, body.getValue("target_type").jsonPrimitive.content)
                    assertEquals(caseId, body.getValue("target_id").jsonPrimitive.content)
                    assertEquals("incorrect_information", body.getValue("reason").jsonPrimitive.content)
                }
                "/api/v1/reports/$caseId/appeal" -> assertEquals(parseObject("""{"explanation":"DEMO appeal"}"""), body)
                else -> error("Unexpected moderation route")
            }
            val status = if (requests == 6) HttpStatusCode.OK else HttpStatusCode.Created
            val response = if (requests == 7) """{"id":"$caseId","status":"unknown"}""" else """{"id":"$caseId","status":"resolved"}"""
            respond(response, status)
        }
        HttpClient(engine) { configureAuthClient() }.use { client ->
            val api = caseApi(client)
            val appeal = ComplaintSubject.Appeal(caseId)
            assertFailsWith<AuthApiError> { api.submitComplaint(otherOwner, appeal, null, "DEMO appeal", draftId) }
            for (type in ComplaintTarget.entries) {
                api.submitComplaint(ownerId, ComplaintSubject.Target(type, caseId), ComplaintReason.Incorrect, null, draftId)
            }
            api.submitComplaint(ownerId, appeal, null, "DEMO appeal", draftId)
            repeat(2) { assertFailsWith<CaseResponseError> { api.submitComplaint(ownerId, appeal, null, "DEMO appeal", draftId) } }
            assertEquals(7, requests)
        }
    }

    @Test
    fun warningNoticesRequireAnApprovedWarningKeyAndNoTargetOrReportReference() = runTest {
        val notice = """{"id":"$draftId","type":"account_warning","case_id":null,"report_id":null,
            "created_at":"$observedAt","read_at":null,"report_reply_key":null,"account_warning_key":"moderation.safety_warning"}"""
        val responses = listOf(
            notice, notice.replace("moderation.safety_warning", "private.reason"),
            notice.replace("\"report_id\":null", "\"report_id\":\"$caseId\""),
            notice.replace("\"case_id\":null", "\"case_id\":\"$caseId\""),
            notice.replace("account_warning\"", "case_status_changed\""),
            notice.replace("\"moderation.safety_warning\"", "null"),
        ).iterator()
        val engine = MockEngine { respond(responses.next()) }
        HttpClient(engine) { configureAuthClient() }.use { client ->
            val api = caseApi(client)
            assertEquals(AccountWarning.Safety, api.notification(ownerId, draftId).warning)
            while (responses.hasNext()) assertFailsWith<CaseResponseError> { api.notification(ownerId, draftId) }
        }
    }

    @Test
    fun publicationRequiresCreatedAndReusesTheSameConfirmedCommand() = runTest {
        val bodies = mutableListOf<String>()
        val engine = MockEngine { request ->
            assertEquals("/api/v1/cases", request.url.encodedPath)
            assertEquals(HttpMethod.Post, request.method)
            assertEquals("Bearer demo-case-access", request.headers[HttpHeaders.Authorization])
            assertEquals("no-store", request.headers[HttpHeaders.CacheControl])
            assertEquals(draftId, request.headers["Idempotency-Key"])
            bodies += request.body.toByteArray().decodeToString()
            val status = if (bodies.size == 1) HttpStatusCode.OK else HttpStatusCode.Created
            respond(participant(), status)
        }
        HttpClient(engine) { configureAuthClient() }.use { client ->
            val api = caseApi(client)
            val draft = draft()
            assertFailsWith<CaseResponseError> { api.publish(draft) }
            val result = api.publish(draft.copy(observations = draft.observations.reversed().toSet()))
            assertEquals(caseId, result.summary.id)
            assertEquals(GeoPoint(11.2345, 22.3456), result.exactPoint)
            assertEquals(3L, result.version)
            assertEquals("DEMO report", result.description)
            assertEquals(CaseResponseState.NotEvaluated, result.responseState)
            assertNull(result.contactRegionId)
        }
        assertEquals(2, bodies.size)
        assertEquals(bodies[0], bodies[1])
        val body = parseObject(bodies.first())
        assertEquals(
            setOf(
                "client_request_id", "animal_type", "situation", "urgency", "observations", "observed_at",
                "location", "private_landmark", "description", "reporter_is_nearby", "ugc_rules_version",
            ),
            body.keys,
        )
        assertEquals(draftId, body.getValue("client_request_id").jsonPrimitive.content)
        assertEquals(observedAt, body.getValue("observed_at").jsonPrimitive.content)
        assertEquals(listOf("cannot_stand", "near_traffic"), body.getValue("observations").jsonArray.map {
            it.jsonPrimitive.content
        })
        assertEquals(
            parseObject("""{"lat":11.2345,"lon":22.3456,"source":"manual","confirmed":true}"""),
            body.getValue("location").jsonObject,
        )
    }

    @Test
    fun publicationSendsGpsSourceAndAccuracyOnlyAfterConfirmation() = runTest {
        var requests = 0
        val engine = MockEngine { request ->
            requests++
            val body = parseObject(request.body.toByteArray().decodeToString())
            assertEquals(
                parseObject("""{"lat":0.0052,"lon":0.0057,"source":"gps","accuracy_m":7.5,"confirmed":true}"""),
                body.getValue("location").jsonObject,
            )
            respond(participant(), HttpStatusCode.Created)
        }
        HttpClient(engine) { configureAuthClient() }.use { client ->
            val api = caseApi(client)
            val selected = LocationSelection().select(LocationResult.Found(GeoPoint(0.0052, 0.0057), 7.5))
            assertFailsWith<IllegalArgumentException> { api.publish(draft().copy(location = selected)) }
            assertEquals(0, requests)
            api.publish(draft().copy(location = selected.confirm()))
            assertEquals(1, requests)
        }
    }

    @Test
    fun publicRequestsUseAnonymousSafeProjectionsAndEncodedViewport() = runTest {
        var detailRequests = 0
        val engine = MockEngine { request ->
            assertNull(request.headers[HttpHeaders.Authorization])
            assertEquals("no-store", request.headers[HttpHeaders.CacheControl])
            when (request.url.encodedPath) {
                "/api/v1/cases" -> {
                    if (request.url.parameters.names().isEmpty()) return@MockEngine respond("""{"items":[],"next_cursor":null}""")
                    assertEquals(setOf("bbox", "cursor", "animal_type", "status", "situation"), request.url.parameters.names())
                    assertEquals("dog", request.url.parameters["animal_type"])
                    assertEquals("open", request.url.parameters["status"])
                    assertEquals("injured", request.url.parameters["situation"])
                    assertEquals("22.0,11.0,22.5,11.5", request.url.parameters["bbox"])
                    assertEquals("opaque cursor/+?", request.url.parameters["cursor"])
                    respond("""{"items":[${summary()}],"next_cursor":"another_cursor"}""")
                }
                "/api/v1/cases/$caseId" -> {
                    detailRequests++
                    assertEquals(emptySet(), request.url.parameters.names())
                    if (detailRequests == 1) respond(summary(point = "null")) else respond(participant())
                }
                else -> error("Unexpected case API route")
            }
        }
        HttpClient(engine) { configureAuthClient() }.use { client ->
            val api = caseApi(client)
            assertTrue(api.nearby().items.isEmpty())
            val page = api.nearby(
                CaseViewport(22.0, 11.0, 22.5, 11.5), "opaque cursor/+?",
                NearbyFilters(DraftAnimal.Dog, CaseStatus.Open, DraftSituation.Injured),
            )
            assertEquals(GeoPoint(11.2, 22.3), page.items.single().approximatePoint)
            assertEquals("another_cursor", page.nextCursor)
            val detail = api.detail(caseId)
            assertNull(detail.summary.approximatePoint)
            assertNull(detail.description)
            assertNull(detail.exactPoint)
            assertNull(detail.version)
            assertNull(detail.regionId)
            assertNull(detail.responseState)
            assertFailsWith<CaseResponseError> { api.detail(caseId) }
        }
    }

    @Test
    fun candidateSearchUsesOnlyAnApproximateAnonymousPointAndSafeRows() = runTest {
        var requests = 0
        val engine = MockEngine { request ->
            requests++
            assertEquals("/api/v1/cases/possible-duplicates", request.url.encodedPath)
            assertEquals(HttpMethod.Get, request.method)
            assertNull(request.headers[HttpHeaders.Authorization])
            assertEquals("no-store", request.headers[HttpHeaders.CacheControl])
            assertEquals("dog", request.url.parameters["animal_type"])
            assertEquals("22.346,11.234", request.url.parameters["near"])
            assertEquals("opaque next", request.url.parameters["cursor"])
            val result = if (requests == 1) summary() else participant()
            respond("""{"items":[$result],"next_cursor":null}""")
        }
        HttpClient(engine) { configureAuthClient() }.use { client ->
            val api = caseApi(client)
            val exactPoint = GeoPoint(11.2345, 22.3456)
            val page = api.possibleDuplicates(DraftAnimal.Dog, exactPoint, "opaque next")
            assertEquals(caseId, page.items.single().id)
            assertFailsWith<CaseResponseError> {
                api.possibleDuplicates(DraftAnimal.Dog, exactPoint, "opaque next")
            }
        }
    }

    @Test
    fun followUpUsesCurrentOwnerAndAcceptsOnlyTheExpectedStatusAndSafeReceipt() = runTest {
        var requests = 0
        val engine = MockEngine { request ->
            requests++
            assertEquals("Bearer demo-case-access", request.headers[HttpHeaders.Authorization])
            assertEquals("no-store", request.headers[HttpHeaders.CacheControl])
            assertEquals(emptySet(), request.url.parameters.names())
            val key = request.headers["Idempotency-Key"]
            when (request.url.encodedPath) {
                "/api/v1/cases/$caseId/follow" -> {
                    assertEquals("", request.body.toByteArray().decodeToString())
                    when (request.method) {
                        HttpMethod.Post -> assertEquals(draftId, key)
                        HttpMethod.Delete -> assertNull(key)
                        else -> error("Unexpected follow method")
                    }
                    if (requests == 1) respond("", HttpStatusCode.OK)
                    else respond("", HttpStatusCode.NoContent)
                }
                "/api/v1/cases/$caseId/observations" -> {
                    assertEquals(HttpMethod.Post, request.method)
                    assertEquals(draftId, key)
                    val body = parseObject(request.body.toByteArray().decodeToString())
                    assertEquals(
                        parseObject("""{"observed_at":"$observedAt","observations":[],"private_note":"DEMO witness"}"""),
                        body,
                    )
                    val privateField = if (requests == 4) ""","private_note":"must not appear in a receipt"""" else ""
                    respond(
                        """{"id":"$regionId","case_id":"$caseId","created_at":"$observedAt"$privateField}""",
                        HttpStatusCode.Created,
                    )
                }
                else -> error("Unexpected follow-up route")
            }
        }
        HttpClient(engine) { configureAuthClient() }.use { client ->
            val api = caseApi(client)
            val observation = CaseObservation(Instant.parse(observedAt), "DEMO witness")
            assertFailsWith<AuthApiError> { api.addObservation(caseId, otherOwner, draftId, observation) }
            assertFailsWith<CaseResponseError> { api.setFollow(caseId, ownerId, true, draftId) }
            api.setFollow(caseId, ownerId, true, draftId)
            api.setFollow(caseId, ownerId, false, null)
            assertFailsWith<CaseResponseError> { api.addObservation(caseId, ownerId, draftId, observation) }
            api.addObservation(caseId, ownerId, draftId, observation)
            assertEquals(5, requests)
        }
    }

    @Test
    fun reportedViewsRequireTheCurrentOwnerAndMatchingParticipantRows() = runTest {
        var requests = 0
        val engine = MockEngine { request ->
            requests++
            assertEquals("Bearer demo-case-access", request.headers[HttpHeaders.Authorization])
            assertEquals("no-store", request.headers[HttpHeaders.CacheControl])
            when (request.url.encodedPath) {
                "/api/v1/me/cases" -> {
                    assertEquals("reported", request.url.parameters["scope"])
                    assertEquals("current_page", request.url.parameters["cursor"])
                    val reporter = if (requests == 1) ownerId else otherOwner
                    respond("""{"scope":"reported","items":[${participant(reporter)}],"next_cursor":null}""")
                }
                "/api/v1/cases/$caseId" -> {
                    if (requests == 3) respond(participant()) else respond(participant(id = draftId))
                }
                else -> error("Unexpected case API route")
            }
        }
        HttpClient(engine) { configureAuthClient() }.use { client ->
            val api = caseApi(client)
            val denied = assertFailsWith<AuthApiError> { api.reported(otherOwner) }
            assertEquals(401, denied.status)
            assertEquals(0, requests)

            assertEquals(caseId, api.reported(ownerId, "current_page").items.single().id)
            assertFailsWith<CaseResponseError> { api.reported(ownerId, "current_page") }
            assertEquals("DEMO landmark", api.detail(caseId, ownerId).privateLandmark)
            assertFailsWith<CaseResponseError> { api.detail(caseId, ownerId) }
            assertFailsWith<IllegalArgumentException> { api.detail("../cases?owner=$otherOwner") }
            assertEquals(4, requests)
        }
    }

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
            val api = caseApi(client)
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
            val api = caseApi(client)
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
            val api = caseApi(client)
            assertEquals(caseId, api.assignments(ownerId, AssignmentList.Active, "active_cursor").items.single().id)
            assertEquals("accepted_cursor", api.assignments(ownerId, AssignmentList.Accepted).nextCursor)
            val assigned = assertNotNull(api.assignment(ownerId, caseId).participant)
            assertEquals("DEMO report", assigned.detail.description)
            assertEquals(otherOwner, assigned.reporterId)
            assertNull(assigned.detail.assignedResponderId)
            assertFailsWith<CaseResponseError> { api.assignment(ownerId, caseId) }
            assertFailsWith<CaseResponseError> { api.detail(caseId, ownerId) }
            assertFailsWith<CaseResponseError> { api.assignment(ownerId, caseId) }
            assertEquals(otherOwner, api.detail(caseId, ownerId).assignedResponderId)
        }
    }

    @Test
    fun blockUsesOnlyTheTargetAndOwnerSessionAndUnblockRequiresNoContent() = runTest {
        var posts = 0
        var deletes = 0
        val engine = MockEngine { request ->
            assertEquals("Bearer demo-case-access", request.headers[HttpHeaders.Authorization])
            assertEquals("no-store", request.headers[HttpHeaders.CacheControl])
            assertNull(request.headers[HttpHeaders.IfMatch])
            assertEquals(emptySet(), request.url.parameters.names())
            when (request.method) {
                HttpMethod.Post -> {
                    assertEquals("/api/v1/blocks", request.url.encodedPath)
                    assertEquals(draftId, request.headers["Idempotency-Key"])
                    assertEquals(
                        parseObject("""{"blocked_user_id":"$otherOwner"}"""),
                        parseObject(request.body.toByteArray().decodeToString()),
                    )
                    when (++posts) {
                        1 -> respond("""{"blocked":true,"affected_cases":[{"id":"$caseId","status":"open"}]}""")
                        2 -> respond(
                            """{"error":{"code":"BLOCK_STATE_CHANGED"}}""",
                            HttpStatusCode.Conflict,
                        )
                        else -> respond("""{"blocked":true,"affected_cases":[{"id":"$caseId","status":"open","description":"DEMO private"}]}""")
                    }
                }
                HttpMethod.Delete -> {
                    assertEquals("/api/v1/blocks/$otherOwner", request.url.encodedPath)
                    assertEquals(regionId, request.headers["Idempotency-Key"])
                    assertEquals("", request.body.toByteArray().decodeToString())
                    respond("", if (++deletes == 1) HttpStatusCode.OK else HttpStatusCode.NoContent)
                }
                else -> error("Unexpected block method")
            }
        }
        HttpClient(engine) { configureAuthClient() }.use { client ->
            val api = caseApi(client)
            assertFailsWith<AuthApiError> { api.block(otherOwner, ownerId, draftId) }
            assertFailsWith<IllegalArgumentException> { api.block(ownerId, ownerId, draftId) }
            api.block(ownerId, otherOwner, draftId)
            val stale = assertFailsWith<AuthApiError> { api.block(ownerId, otherOwner, draftId) }
            assertEquals(409, stale.status)
            assertEquals("BLOCK_STATE_CHANGED", stale.code)
            assertFailsWith<CaseResponseError> { api.block(ownerId, otherOwner, draftId) }
            assertFailsWith<CaseResponseError> { api.unblock(ownerId, otherOwner, regionId) }
            api.unblock(ownerId, otherOwner, regionId)
            assertEquals(3, posts)
            assertEquals(2, deletes)
        }
    }

    @Test
    fun chatUsesOwnerSessionIndependentCursorsAndAssignmentBoundSend() = runTest {
        val payload = """{"id":"$regionId","sender_id":"$ownerId","assignment_id":"$draftId",
            "plain_text":"DEMO message","sent_at":"$observedAt"}"""
        var requests = 0
        val engine = MockEngine { request ->
            assertEquals("Bearer demo-case-access", request.headers[HttpHeaders.Authorization])
            assertEquals("no-store", request.headers[HttpHeaders.CacheControl])
            when (++requests) {
                1 -> {
                    assertEquals("/api/v1/cases/$caseId", request.url.encodedPath)
                    respond(assignee(reporter = ownerId, responder = otherOwner))
                }
                2, 3 -> {
                    assertEquals("/api/v1/cases/$caseId/messages", request.url.encodedPath)
                    assertEquals(HttpMethod.Get, request.method)
                    val direction = if (requests == 2) "cursor" else "after_cursor"
                    assertEquals(setOf("limit", direction), request.url.parameters.names())
                    assertEquals("opaque/+?", request.url.parameters[direction])
                    respond("""{"items":[$payload],"next_cursor":null,"after_cursor":"watermark"}""")
                }
                else -> {
                    assertEquals("/api/v1/cases/$caseId/messages", request.url.encodedPath)
                    assertEquals(HttpMethod.Post, request.method)
                    assertEquals(regionId, request.headers["Idempotency-Key"])
                    assertEquals(
                        parseObject("""{"client_message_id":"$otherOwner","assignment_id":"$draftId","plain_text":"DEMO message"}"""),
                        parseObject(request.body.toByteArray().decodeToString()),
                    )
                    respond(payload, HttpStatusCode.Created)
                }
            }
        }
        HttpClient(engine) { configureAuthClient() }.use { client ->
            val api = caseApi(client)
            val reporter = CaseChatTarget(ownerId, caseId, reporter = true)
            assertEquals(CaseChatAccess(draftId), api.chatAccess(reporter))
            assertEquals("watermark", api.messages(reporter, cursor = "opaque/+?").afterCursor)
            val recent = api.messages(reporter, afterCursor = "opaque/+?").items.single()
            assertEquals(draftId, recent.assignmentId)
            assertEquals(recent, api.sendMessage(reporter, CaseMessageCommand(draftId, otherOwner, regionId, "DEMO message")))
            assertFailsWith<AuthApiError> { api.messages(reporter.copy(ownerId = otherOwner)) }
            assertEquals(4, requests)
        }
    }

    @Test
    fun caseLifecycleUsesQuotedVersionAndValidatesClosureAndReviewProjection() = runTest {
        val closed = """{"id":"$caseId","status":"completed","closed_at":"$observedAt","outcome":"handed_over","cancel_reason":null}"""
        var completionCount = 0
        val engine = MockEngine { request ->
            assertEquals(HttpMethod.Post, request.method)
            assertEquals("Bearer demo-case-access", request.headers[HttpHeaders.Authorization])
            assertEquals("\"4\"", request.headers[HttpHeaders.IfMatch])
            assertEquals("no-store", request.headers[HttpHeaders.CacheControl])
            assertEquals(draftId, request.headers["Idempotency-Key"])
            val body = parseObject(request.body.toByteArray().decodeToString())
            when (request.url.encodedPath) {
                "/api/v1/cases/$caseId/progress" -> {
                    assertEquals(parseObject("""{"event":"departed"}"""), body)
                    respond(assignee().replace("\"status\":\"accepted\"", "\"status\":\"in_progress\""))
                }
                "/api/v1/cases/$caseId/complete" -> {
                    assertEquals(parseObject("""{"outcome":"handed_over","outcome_note":"DEMO handover"}"""), body)
                    respond(if (++completionCount == 1) closed else closed.dropLast(1) + ""","outcome_note":"DEMO private"}""")
                }
                "/api/v1/cases/$caseId/cancel" -> {
                    assertEquals(parseObject("""{"cancel_reason":"mistake"}"""), body)
                    respond(
                        """{"id":"$draftId","case_id":"$caseId","type":"cancel_requested","state":"queued","created_at":"$observedAt"}""",
                        HttpStatusCode.Accepted,
                    )
                }
                "/api/v1/cases/$caseId/reopen-request" -> {
                    assertEquals(parseObject("""{"reason":"help_still_needed","note":"DEMO handover"}"""), body)
                    respond(
                        """{"id":"$draftId","case_id":"$caseId","type":"reopen_requested","state":"queued","created_at":"$observedAt"}""",
                        HttpStatusCode.Accepted,
                    )
                }
                else -> error("Unexpected lifecycle route")
            }
        }
        HttpClient(engine) { configureAuthClient() }.use { client ->
            val api = caseApi(client)
            val progress = api.mutate(ownerId, caseId, 4, draftId, CaseAction.Progress(CaseEventType.Departed), reporter = false)
            assertEquals(CaseStatus.InProgress, assertIs<CaseActionResult.Assigned>(progress).view.entry.status)
            assertNull(CaseActionNote.create(" \n "))
            val note = assertNotNull(CaseActionNote.create(" DEMO handover "))
            val action = CaseAction.Complete(CaseOutcome.HandedOver, note)
            val completed = api.mutate(ownerId, caseId, 4, draftId, action, reporter = false)
            val closure = assertIs<CaseActionResult.Assigned>(completed).view
            assertEquals(CaseOutcome.HandedOver, closure.entry.closure?.outcome)
            assertNull(closure.participant)
            assertFailsWith<CaseResponseError> { api.mutate(ownerId, caseId, 4, draftId, action, reporter = false) }
            val cancel = api.mutate(ownerId, caseId, 4, draftId, CaseAction.Cancel(CaseCancelReason.Mistake, null), reporter = true)
            assertEquals(CaseReviewType.Cancellation, assertIs<CaseActionResult.Review>(cancel).receipt.type)
            val reopen = CaseAction.RequestReopening(CaseReopenReason.HelpStillNeeded, note)
            val reopened = api.mutate(ownerId, caseId, 4, draftId, reopen, reporter = true)
            assertEquals(CaseReviewType.Reopening, assertIs<CaseActionResult.Review>(reopened).receipt.type)
        }
    }

    @Test
    fun reporterDetailPreservesOpenResponseStatesAndRejectsUnknownState() = runTest {
        val states = listOf(CaseResponseState.NoCandidates, CaseResponseState.WaitingForAcceptance)
        val replies = (states.map { it.wire } + "unknown").iterator()
        val engine = MockEngine { request ->
            assertEquals("/api/v1/cases/$caseId", request.url.encodedPath)
            respond(participant().replace("not_evaluated", replies.next()))
        }
        HttpClient(engine) { configureAuthClient() }.use { client ->
            val api = caseApi(client)
            for (state in states) {
                val detail = api.detail(caseId, ownerId)
                assertEquals(CaseStatus.Open, detail.summary.status)
                assertEquals(state, detail.responseState)
                assertEquals(regionId, detail.regionId)
                assertEquals(regionId, detail.contactRegionId)
            }
            assertFailsWith<CaseResponseError> { api.detail(caseId, ownerId) }
        }
    }

    @Test
    fun reporterDetailKeepsPrivateOutcomeNoteOnlyWhileCompleted() = runTest {
        val note = "DEMO transfer to local clinic"
        val completed = participant()
            .replace("\"status\":\"open\"", "\"status\":\"completed\"")
            .replace("\"response_state\":\"not_evaluated\"", "\"response_state\":\"closed\"")
            .dropLast(1) + """,
                "closed_at":"$observedAt","outcome":"handed_over","cancel_reason":null,"outcome_note":"$note"}"""
        var reads = 0
        val engine = MockEngine { request ->
            assertEquals("/api/v1/cases/$caseId", request.url.encodedPath)
            assertEquals(if (reads == 0) null else "Bearer demo-case-access", request.headers[HttpHeaders.Authorization])
            respond(if (++reads <= 2) completed else participant())
        }
        HttpClient(engine) { configureAuthClient() }.use { client ->
            val api = caseApi(client)
            assertFailsWith<CaseResponseError> { api.detail(caseId, ownerId = null) }
            val detail = api.detail(caseId, ownerId)
            assertEquals(CaseOutcome.HandedOver, detail.closure?.outcome)
            assertEquals(CaseResponseState.Closed, detail.responseState)
            assertNull(detail.contactRegionId)
            assertEquals(note, detail.outcomeNote)
            assertEquals("CaseDetail", detail.toString())
            assertNull(api.detail(caseId, ownerId).outcomeNote)
        }
    }

    @Test
    fun safeTimelineRejectsParticipantFieldsAndAnonymousRequestsRejectPrivateViews() = runTest {
        var responses = 0
        val event = """{"id":"$draftId","created_at":"$observedAt","type":"completed"}"""
        val participantEvent = event.dropLast(1) + ""","actor_label":"DEMO actor","outcome":"handed_over","observation":null}"""
        val engine = MockEngine { request ->
            assertEquals("/api/v1/cases/$caseId/events", request.url.encodedPath)
            assertEquals("no-store", request.headers[HttpHeaders.CacheControl])
            val authenticated = ++responses == 4
            assertEquals(if (authenticated) "Bearer demo-case-access" else null, request.headers[HttpHeaders.Authorization])
            when (responses) {
                1 -> {
                    assertEquals("opaque cursor", request.url.parameters["cursor"])
                    respond("""{"view":"safe","items":[$event],"next_cursor":null}""")
                }
                2 -> respond("""{"view":"safe","items":[$participantEvent],"next_cursor":null}""")
                else -> respond("""{"view":"private","items":[$participantEvent],"next_cursor":null}""")
            }
        }
        HttpClient(engine) { configureAuthClient() }.use { client ->
            val api = caseApi(client)
            val safe = api.events(caseId, null, "opaque cursor").items.single()
            assertNull(safe.actorLabel)
            assertNull(safe.outcome)
            assertFailsWith<CaseResponseError> { api.events(caseId, null) }
            assertFailsWith<CaseResponseError> { api.events(caseId, null) }
            val participant = api.events(caseId, ownerId)
            assertTrue(participant.privateView)
            assertEquals(CaseOutcome.HandedOver, participant.items.single().outcome)
        }
    }

    @Test
    fun publicConfigurationAndDirectoryRetainReadOnlyAndExpiredContactHours() = runTest {
        val expiry = "2026-11-24T12:01:00Z"
        var contactsRead = 0
        val engine = MockEngine { request ->
            assertNull(request.headers[HttpHeaders.Authorization])
            when (request.url.encodedPath) {
                "/api/v1/config" -> respond(
                    """{"flags":{"reports_enabled":false},"ugc_rules_version":"demo-ugc-v1"}""",
                )
                "/api/v1/regions" -> {
                    assertEquals("next_regions", request.url.parameters["cursor"])
                    respond(
                        """{"items":[{"id":"$regionId","name":"DEMO region","enabled":false,"timezone":"Etc/UTC"}],"next_cursor":null}""",
                    )
                }
                "/api/v1/regional-contacts" -> {
                    assertEquals(regionId, request.url.parameters["region_id"])
                    val page = ++contactsRead
                    val listedRegion = if (page == 3) otherOwner else regionId
                    val verification = if (page == 1) "expired" else "current"
                    respond(
                        """{"items":[{
                            "id":"$caseId","region_id":"$listedRegion","name":"DEMO public contact",
                            "category":"${if (page == 1) "wildlife" else "operator"}",
                            "organization_name":null,"phone":null,"url":"https://example.invalid",
                            "hours":[{"day_of_week":1,"opens_at":"09:00","closes_at":"17:00"}],
                            "verification_status":"$verification","expires_at":"$expiry"
                        }],"next_cursor":null}""",
                    )
                }
                else -> error("Unexpected case API route")
            }
        }
        HttpClient(engine) { configureAuthClient() }.use { client ->
            val api = caseApi(client)
            assertEquals(CaseConfiguration(false, "demo-ugc-v1"), api.configuration())
            assertFalse(api.regions("next_regions").items.single().enabled)
            val contact = api.contacts(regionId).items.single()
            assertTrue(contact.isExpired)
            assertFalse(contact.isOperator)
            assertFalse(contact.isCurrentAt(Instant.parse(observedAt)))
            assertEquals(listOf(OperatingHoursInterval(1, "09:00", "17:00")), contact.hours)
            val current = api.contacts(regionId).items.single()
            assertTrue(current.isOperator)
            assertTrue(current.isCurrentAt(Instant.parse(observedAt)))
            assertFalse(current.isCurrentAt(Instant.parse(expiry)))
            assertFailsWith<CaseResponseError> { api.contacts(regionId) }
        }
    }

    @Test
    fun redirectsStayUnfollowedAndProblemEnvelopeKeepsOnlySafeFields() = runTest {
        var requests = 0
        val engine = MockEngine { request ->
            requests++
            assertEquals("/api/v1/cases", request.url.encodedPath)
            if (requests == 1) {
                respond("", HttpStatusCode.TemporaryRedirect, headersOf(HttpHeaders.Location, "https://example.invalid"))
            } else {
                respond(
                    """{"error":{"code":"REQUEST_IN_PROGRESS","retry_after_seconds":2,"message":"DEMO private diagnostic"}}""",
                    HttpStatusCode.Conflict,
                    headersOf(HttpHeaders.RetryAfter, "5"),
                )
            }
        }
        HttpClient(engine) { configureAuthClient() }.use { client ->
            val api = caseApi(client)
            assertEquals(307, assertFailsWith<AuthApiError> { api.publish(draft()) }.status)
            assertEquals(1, requests)
            val conflict = assertFailsWith<AuthApiError> { api.publish(draft()) }
            assertEquals(409, conflict.status)
            assertEquals("REQUEST_IN_PROGRESS", conflict.code)
            assertEquals(5L, conflict.retryAfterSeconds)
            assertNull(conflict.message)
        }
    }

    @Test
    fun deviceRegistrationRemovalAndPushLookupUseCurrentOwnerAndStrictResponseIdentity() = runTest {
        val engine = MockEngine { request ->
            assertEquals("Bearer demo-case-access", request.headers[HttpHeaders.Authorization])
            assertEquals("no-store", request.headers[HttpHeaders.CacheControl])
            when (request.url.encodedPath) {
                "/api/v1/devices" -> {
                    assertEquals(HttpMethod.Post, request.method)
                    val body = parseObject(request.body.toByteArray().decodeToString())
                    assertEquals(setOf("platform", "device_id", "provider_token", "locale"), body.keys)
                    assertEquals(listOf("android", draftId, "DEMO-device", "bg"),
                        listOf("platform", "device_id", "provider_token", "locale").map { body.getValue(it).jsonPrimitive.content })
                    respond("""{"id":"$caseId","device_id":"$draftId","platform":"android","locale":"bg","state":"active","updated_at":"$observedAt"}""")
                }
                "/api/v1/devices/$caseId" -> {
                    assertEquals(HttpMethod.Delete, request.method)
                    respond("", HttpStatusCode.NoContent)
                }
                "/api/v1/notifications/$draftId", "/api/v1/notifications/$regionId" -> {
                    assertEquals(HttpMethod.Get, request.method)
                    assertEquals("true", request.headers["X-Animal-SOS-Include-Case-Status"])
                    respond("""{"id":"$draftId","type":"case_status_changed","case_id":"$caseId","report_id":null,
                        "created_at":"$observedAt","read_at":null,"report_reply_key":null}""")
                }
                else -> error("Unexpected path")
            }
        }
        HttpClient(engine) { configureAuthClient() }.use { client ->
            val api = caseApi(client)
            assertFailsWith<AuthApiError> { api.registerDevice(otherOwner, draftId, "android", "DEMO-device", "bg") }
            val binding = api.registerDevice(ownerId, draftId, "android", "DEMO-device", "bg")
            assertEquals(caseId, binding)
            api.removeDevice(ownerId, binding)
            assertEquals(caseId, api.notification(ownerId, draftId).caseId)
            assertFailsWith<CaseResponseError> { api.notification(ownerId, regionId) }
        }
    }

    @Test
    fun notificationStatusCanOnlyDescribeANonClaimableEligibilityCase() = runTest {
        var type = "eligible_case_opened"
        var reference = "null"
        var status = "completed"
        val engine = MockEngine {
            respond("""{"id":"$draftId","type":"$type","case_id":$reference,"report_id":null,
                "created_at":"$observedAt","read_at":null,"report_reply_key":null,"eligibility_case_status":"$status"}""")
        }
        HttpClient(engine) { configureAuthClient() }.use { client ->
            val api = caseApi(client)
            val entry = api.notification(ownerId, draftId)
            assertEquals(CaseStatus.Completed, entry.eligibilityCaseStatus)
            assertNull(entry.caseId)
            reference = "\"$caseId\""
            assertFailsWith<CaseResponseError> { api.notification(ownerId, draftId) }
            reference = "null"
            type = "case_message_received"
            assertFailsWith<CaseResponseError> { api.notification(ownerId, draftId) }
            type = "eligible_case_reopened"
            status = "open"
            assertFailsWith<CaseResponseError> { api.notification(ownerId, draftId) }
            status = "future_status"
            val unknown = api.notification(ownerId, draftId)
            assertEquals(CaseStatus.Unknown, unknown.eligibilityCaseStatus)
            assertNull(unknown.caseId)
        }
    }

    @Test
    fun inboxUsesTheAuthenticatedRecipientOpaqueCursorAndEmptyAcknowledgement() = runTest {
        var requests = 0
        val item = """{"id":"$draftId","type":"case_message_received","case_id":"$caseId","report_id":null,
            "created_at":"$observedAt","read_at":null,"report_reply_key":null}"""
        val reply = """{"id":"$regionId","type":"report_reply","case_id":null,"report_id":"$draftId",
            "created_at":"$observedAt","read_at":"$observedAt","report_reply_key":"reports.review_complete"}"""
        val engine = MockEngine { request ->
            requests++
            assertEquals("Bearer demo-case-access", request.headers[HttpHeaders.Authorization])
            assertEquals("no-store", request.headers[HttpHeaders.CacheControl])
            if (request.method == HttpMethod.Get) {
                assertEquals("/api/v1/notifications", request.url.encodedPath)
                assertEquals("opaque +/ cursor", request.url.parameters["cursor"])
                respond("""{"items":[$item,$reply],"next_cursor":null}""")
            } else {
                assertEquals(HttpMethod.Post, request.method)
                assertEquals("/api/v1/notifications/$draftId/read", request.url.encodedPath)
                assertTrue(request.body.toByteArray().isEmpty())
                respond("", HttpStatusCode.NoContent)
            }
        }
        HttpClient(engine) { configureAuthClient() }.use { client ->
            val api = caseApi(client)
            assertFailsWith<AuthApiError> { api.notifications(otherOwner, null) }
            assertFailsWith<AuthApiError> { api.markNotificationRead(otherOwner, draftId) }
            val page = api.notifications(ownerId, "opaque +/ cursor")
            val (message, complaint) = page.items
            assertEquals(caseId, message.caseId)
            assertEquals(draftId, message.id)
            assertFalse(message.isRead)
            assertEquals(ReportReply.ReviewComplete, complaint.reportReply)
            assertEquals(draftId, complaint.reportId)
            assertTrue(complaint.isRead)
            api.markNotificationRead(ownerId, draftId)
            api.markNotificationRead(ownerId, draftId)
        }
        assertEquals(3, requests)
    }

    @Test
    fun inboxRejectsPrivateFieldsIncompleteObjectsAndInvalidTypes() = runTest {
        val notice = """{"id":"$draftId","type":"responder_verification_decided","case_id":null,
            "report_id":null,"created_at":"$observedAt","read_at":null,"report_reply_key":null}"""
        val payloads = listOf(
            """{"items":[$notice],"next_cursor":null,"unexpected":"DEMO data"}""",
            """{"items":[${notice.dropLast(1)},"private_note":"DEMO data"}],"next_cursor":null}""",
            """{"items":[${notice.replace(",\"report_reply_key\":null", "")}],"next_cursor":null}""",
            """{"items":[${notice.replace("responder_verification_decided", "report_reply")}],"next_cursor":null}""",
            """{"items":[${notice.replace("responder_verification_decided", "unknown_type")}],"next_cursor":null}""",
            """{"items":[${notice.replace("case_id\":null", "case_id\":\"$caseId\"")}],"next_cursor":null}""",
            """{"items":[$notice],"next_cursor":12}""",
        )
        var response = 0
        val engine = MockEngine { respond(payloads[response++]) }
        HttpClient(engine) { configureAuthClient() }.use { client ->
            val api = caseApi(client)
            repeat(payloads.size) { assertFailsWith<CaseResponseError> { api.notifications(ownerId, null) } }
        }
    }

    @Test
    fun inboxCaseRouteUsesFreshAuthenticatedProjectionsAndRejectsLostAccess() = runTest {
        var calls = 0
        val eligible = summary().dropLast(1) + """,
            "approximate_distance_m":1000,"version":2,"observations":["not_moving"],
            "urgency":"standard","media_placeholders":[]}"""
        val engine = MockEngine { request ->
            assertEquals("/api/v1/cases/$caseId", request.url.encodedPath)
            assertEquals("Bearer demo-case-access", request.headers[HttpHeaders.Authorization])
            assertEquals("no-store", request.headers[HttpHeaders.CacheControl])
            when (++calls) {
                1 -> respond(participant())
                2 -> respond(assignee())
                3, 4 -> respond(eligible)
                5 -> respond(summary())
                else -> respond("", HttpStatusCode.NotFound)
            }
        }
        HttpClient(engine) { configureAuthClient() }.use { client ->
            val api = caseApi(client)
            val status = NotificationType.CaseStatusChanged
            val opened = NotificationType.EligibleCaseOpened
            assertEquals(InboxCaseRoute.Reporter, api.notificationCaseRoute(ownerId, caseId, status))
            assertEquals(InboxCaseRoute.Responder, api.notificationCaseRoute(ownerId, caseId, status))
            assertEquals(InboxCaseRoute.Responder, api.notificationCaseRoute(ownerId, caseId, opened))
            assertEquals(404, assertFailsWith<AuthApiError> { api.notificationCaseRoute(ownerId, caseId, status) }.status)
            assertEquals(404, assertFailsWith<AuthApiError> { api.notificationCaseRoute(ownerId, caseId, opened) }.status)
            assertEquals(404, assertFailsWith<AuthApiError> { api.notificationCaseRoute(ownerId, caseId, status) }.status)
        }
    }

    @Test
    fun pausedPhotoDownloadAllowsAnIndependentCaseReadAndCanBeCancelled() = runTest {
        val entered = CompletableDeferred<Unit>()
        val cancelled = CompletableDeferred<Unit>()
        val apiEngine = MockEngine { request ->
            when (request.url.encodedPath) {
                "/api/v1/media/$draftId/access" -> respond("""{
                    "kind":"authorized_stream","stream_path":"/api/v1/media/$draftId/stream",
                    "expires_at":"2026-11-24T12:01:00Z","content_type":"image/jpeg"}""")
                "/api/v1/cases/$caseId" -> respond(participant())
                else -> error("Unexpected route")
            }
        }
        val objectEngine = MockEngine {
            entered.complete(Unit)
            try {
                kotlinx.coroutines.awaitCancellation()
            } finally {
                cancelled.complete(Unit)
            }
        }
        HttpClient(apiEngine) { configureAuthClient() }.use { client ->
            HttpClient(objectEngine) { configureMediaClient() }.use { objects ->
                val sessions = caseSessions(client)
                val cases = HttpCaseApi(client, baseUrl, sessions)
                val photos = HttpPhotoApi(cases, objects, baseUrl, sessions) { Instant.parse(observedAt) }
                val download = async {
                    photos.open(ownerId, Photo(draftId, warning = true, state = PhotoState.Ready), true)
                }
                entered.await()
                try {
                    val route = cases.notificationCaseRoute(ownerId, caseId, NotificationType.CaseStatusChanged)
                    assertEquals(InboxCaseRoute.Reporter, route)
                    assertTrue(download.isActive)
                } finally {
                    download.cancelAndJoin()
                }
                cancelled.await()
            }
        }
    }

    @Test
    fun photoAccessFetchesOnlyTheGrantedObjectOrExactAuthenticatedStream() = runTest {
        val photo = Photo(draftId, warning = true, state = PhotoState.Ready)
        var kind = "signed_get"
        var streamPath = "/api/v1/media/$draftId/stream"
        var expires = "2026-11-24T12:01:00Z"
        var gets = 0
        var returnRedirect = false
        val engine = MockEngine { request ->
            assertEquals("/api/v1/media/$draftId/access", request.url.encodedPath)
            assertEquals("Bearer demo-case-access", request.headers[HttpHeaders.Authorization])
            assertEquals(parseObject("""{"acknowledge_warning":true,"rendition":"processed"}"""),
                parseObject(request.body.toByteArray().decodeToString()))
            val location = if (kind == "signed_get") """"get_url":"https://objects.example.invalid/processed"""" else """"stream_path":"$streamPath""""
            respond("""{"kind":"$kind",$location,"expires_at":"$expires","content_type":"image/jpeg"}""")
        }
        val data = MockEngine { request ->
            gets++
            assertEquals(50_000L, request.getCapabilityOrNull(HttpTimeoutCapability)?.requestTimeoutMillis)
            if (kind == "signed_get") {
                assertEquals("objects.example.invalid", request.url.host)
                assertNull(request.headers[HttpHeaders.Authorization])
            } else {
                assertEquals("localhost", request.url.host)
                assertEquals(streamPath, request.url.encodedPath)
                assertEquals("Bearer demo-case-access", request.headers[HttpHeaders.Authorization])
            }
            if (returnRedirect) respond("", HttpStatusCode.Found, headersOf(HttpHeaders.Location, "https://other.example.invalid/forbidden"))
            else respond(byteArrayOf(1, 2), HttpStatusCode.OK, headersOf(HttpHeaders.ContentType, "image/jpeg"))
        }
        HttpClient(engine) { configureAuthClient() }.use { client ->
            HttpClient(data) { configureMediaClient() }.use { objects ->
                val sessions = caseSessions(client)
                val api = HttpPhotoApi(HttpCaseApi(client, baseUrl, sessions), objects, baseUrl, sessions) { Instant.parse(observedAt) }
                assertEquals(2, api.open(ownerId, photo, true).bytes.size)
                kind = "authorized_stream"
                assertEquals(2, api.open(ownerId, photo, true).bytes.size)
                streamPath = "/api/v1/admin/media/$draftId/stream"
                assertFailsWith<IllegalArgumentException> { api.open(ownerId, photo, true) }
                assertEquals(2, gets)
                kind = "signed_get"
                expires = "2026-11-24T12:02:00Z"
                assertFailsWith<IllegalArgumentException> { api.open(ownerId, photo, true) }
                assertEquals(2, gets)
                expires = "2026-11-24T12:01:00Z"
                returnRedirect = true
                assertFailsWith<IllegalArgumentException> { api.open(ownerId, photo, true) }
                assertEquals(3, gets)
            }
        }
    }

    @Test
    fun privateUploadUsesTheReservedMimeLengthAndNoProductTokenAtStorage() = runTest {
        val bytes = byteArrayOf(4, 3, 2, 1)
        var requiredLength = "4"
        val calls = mutableListOf<String>()
        val apiEngine = MockEngine { request ->
            val path = request.url.encodedPath
            calls += path
            assertEquals("Bearer demo-case-access", request.headers[HttpHeaders.Authorization])
            when (path) {
                "/api/v1/cases/$caseId/uploads" -> {
                    assertEquals(30_000L, request.getCapabilityOrNull(HttpTimeoutCapability)?.requestTimeoutMillis)
                    assertEquals(regionId, request.headers["Idempotency-Key"])
                    assertEquals(parseObject("""{"content_type":"image/png","byte_size":4,"sensitivity":"sensitive"}"""),
                        parseObject(request.body.toByteArray().decodeToString()))
                    respond("""{"id":"$draftId","put_url":"https://objects.example.invalid/reservation",
                        "required_headers":{"Content-Type":"image/png","Content-Length":"$requiredLength"},
                        "max_bytes":10485760,"expires_at":"2026-11-24T12:05:00Z"}""", HttpStatusCode.Created)
                }
                "/api/v1/uploads/$draftId/complete" -> {
                    val timeouts = assertNotNull(request.getCapabilityOrNull(HttpTimeoutCapability))
                    assertEquals(65_000L, timeouts.requestTimeoutMillis)
                    assertEquals(65_000L, timeouts.socketTimeoutMillis)
                    assertEquals(otherOwner, request.headers["Idempotency-Key"])
                    respond("""{"id":"$caseId","processing_state":"queued","moderation_state":"pending","sensitivity":"sensitive"}""", HttpStatusCode.Accepted)
                }
                "/api/v1/media/$caseId" -> {
                    assertEquals(HttpMethod.Delete, request.method)
                    respond("", HttpStatusCode.NoContent)
                }
                else -> error("Unexpected route")
            }
        }
        val storageEngine = MockEngine { request ->
            assertEquals(50_000L, request.getCapabilityOrNull(HttpTimeoutCapability)?.requestTimeoutMillis)
            assertNull(request.headers[HttpHeaders.Authorization])
            assertEquals(HttpMethod.Put, request.method)
            assertEquals("image/png", request.body.contentType.toString())
            assertEquals(4L, request.body.contentLength)
            assertTrue(request.body.toByteArray().contentEquals(bytes))
            respond("", HttpStatusCode.NoContent)
        }
        HttpClient(apiEngine) { configureAuthClient() }.use { client ->
            HttpClient(storageEngine) { configureMediaClient() }.use { objects ->
                val sessions = caseSessions(client)
                val api = HttpPhotoApi(HttpCaseApi(client, baseUrl, sessions), objects, baseUrl, sessions) { Instant.parse(observedAt) }
                val ticket = api.reserve(ownerId, caseId, regionId, "image/png", bytes.size, Sensitivity.Sensitive)
                api.put(ticket, bytes, "image/png")
                api.complete(ownerId, ticket.id, otherOwner)
                api.remove(ownerId, caseId)
                requiredLength = "9"
                assertFailsWith<CaseResponseError> { api.reserve(ownerId, caseId, regionId, "image/png", bytes.size, Sensitivity.Sensitive) }
                assertEquals(4, calls.size)
            }
        }
    }

    private fun responderProfile() = """{
        "id":"$ownerId","verification_status":"pending_review","display_name":"DEMO Applicant","organization_name":null,
        "verification_contact":{"type":"email","value":"demo@example.invalid"},"region_id":"$regionId",
        "area_center":null,"radius_m":null,"animal_types":["dog"],"requested_capabilities":["basic_assistance"],
        "approved_capabilities":[],"availability":"paused","notification_preferences":{"new_case_push":false},
        "requested_area":{"id":"$draftId","area_center":{"lat":0.25,"lon":0.5},"radius_m":2000}}"""

    private fun caseApi(client: HttpClient) = HttpCaseApi(client, baseUrl, caseSessions(client))

    private fun caseSessions(client: HttpClient): SessionRepository {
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
            newRefreshKey = { error("Unexpected refresh") },
            now = { Instant.parse(observedAt) },
        )
    }

    private fun draft() = Draft(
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

    private fun summary(id: String = caseId, point: String = """{"lat":11.2,"lon":22.3}""") = """{
        "id":"$id","animal_type":"dog","situation":"injured","status":"open","observed_at":"$observedAt",
        "updated_at":"2026-11-24T12:02:00Z","approximate_point":$point,"district":null}"""

    private fun assignee(reporter: String = otherOwner, responder: String = ownerId) =
        summary().replace("\"status\":\"open\"", "\"status\":\"accepted\"").dropLast(1) + """,
        "reporter_id":"$reporter","region_id":"$regionId","version":4,"response_state":"assigned",
        "location":{"lat":11.2345,"lon":22.3456,"source":"manual","accuracy_m":null},
        "private_landmark":"DEMO landmark","description":"DEMO report","observations":[],"urgency":"standard",
        "location_updated_at":null,"reporter_is_nearby":true,"media":[],"closed_at":null,"outcome":null,
        "outcome_note":null,"cancel_reason":null,"related_case_id":null,"duplicate_of_case_id":null,
        "reporter_phone":null,
        "assignment":{"id":"$draftId","responder_id":"$responder","responder_display_name":null,
        "organization_id":null,"started_at":"$observedAt"}}"""

    private fun participant(reporter: String = ownerId, id: String = caseId) = summary(id).dropLast(1) + """,
        "reporter_id":"$reporter","region_id":"$regionId","version":3,"response_state":"not_evaluated",
        "location":{"lat":11.2345,"lon":22.3456,"source":"manual","accuracy_m":null},
        "private_landmark":"DEMO landmark","description":"DEMO report","media":[],"assignment":null}"""
}

private const val baseUrl = "http://localhost:18080"
private const val ownerId = "24bcbbad-548e-4420-94e0-80d072df1361"
private const val otherOwner = "24bcbbad-548e-4420-94e0-80d072df1362"
private const val draftId = "24bcbbad-548e-4420-94e0-80d072df1363"
private const val caseId = "24bcbbad-548e-4420-94e0-80d072df1364"
private const val regionId = "24bcbbad-548e-4420-94e0-80d072df1365"
private const val observedAt = "2026-11-24T12:00:00Z"
