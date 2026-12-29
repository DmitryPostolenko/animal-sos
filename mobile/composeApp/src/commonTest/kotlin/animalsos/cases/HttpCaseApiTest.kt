package animalsos.cases

import animalsos.FeatureClients
import animalsos.auth.AuthApiError
import animalsos.auth.TokenProvider
import animalsos.auth.configureAuthClient
import animalsos.cases.HttpFixtures.assignee
import animalsos.cases.HttpFixtures.caseId
import animalsos.cases.HttpFixtures.draft
import animalsos.cases.HttpFixtures.draftId
import animalsos.cases.HttpFixtures.features
import animalsos.cases.HttpFixtures.observedAt
import animalsos.cases.HttpFixtures.otherOwner
import animalsos.cases.HttpFixtures.ownerId
import animalsos.cases.HttpFixtures.participant
import animalsos.cases.HttpFixtures.regionId
import animalsos.cases.HttpFixtures.summary
import animalsos.location.GeoPoint
import animalsos.location.LocationResult
import animalsos.network.ApiTransport
import animalsos.network.CaseResponseError
import animalsos.report.LocationSelection
import animalsos.wire.parseObject
import io.ktor.client.HttpClient
import io.ktor.client.engine.mock.MockEngine
import io.ktor.client.engine.mock.respond
import io.ktor.client.engine.mock.toByteArray
import io.ktor.http.HttpHeaders
import io.ktor.http.HttpMethod
import io.ktor.http.HttpStatusCode
import io.ktor.http.headersOf
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNotNull
import kotlin.test.assertFailsWith
import kotlin.test.assertNull
import kotlin.time.Instant
import kotlinx.coroutines.test.runTest
import kotlinx.serialization.json.jsonArray
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive

class HttpCaseApiTest {
    @Test
    fun draftGeocodingUsesThePrivateAuthenticatedContractAndEffectiveConfig() = runTest {
        val contacts = mutableListOf<String>()
        val engine = MockEngine { request ->
            val path = request.url.encodedPath
            contacts.add(path)
            assertEquals("no-store", request.headers[HttpHeaders.CacheControl])
            when (path) {
                "/api/v1/config" -> {
                    assertEquals(HttpMethod.Get, request.method)
                    assertNull(request.headers[HttpHeaders.Authorization])
                    respond("""{
                      "flags":{"reports_enabled":true,"geocoding_enabled":true},
                      "enabled_region_ids":["$regionId"],"ugc_rules_version":"DEMO",
                      "limits":{"geocode_min_query_chars":4,"geocode_max_query_chars":99,
                       "geocode_search_debounce_ms":600,"geocode_search_max_results":3}
                    }""")
                }
                "/api/v1/geo/search" -> {
                    assertEquals(HttpMethod.Post, request.method)
                    assertEquals("Bearer demo-case-access", request.headers[HttpHeaders.Authorization])
                    assertEquals(parseObject("""{"query":"DEMO square","region_id":"$regionId","locale":"bg"}"""),
                        parseObject(request.body.toByteArray().decodeToString()))
                    respond("""{"items":[{"label":"DEMO square","point":{"lat":0.25,"lon":0.5},
                        "provider_ref":"DEMO_REF","accuracy_m":null}]}""")
                }
                else -> {
                    assertEquals("/api/v1/geo/reverse", path)
                    assertEquals(HttpMethod.Post, request.method)
                    assertEquals("Bearer demo-case-access", request.headers[HttpHeaders.Authorization])
                    assertEquals(parseObject("""{"point":{"lat":0.25,"lon":0.5},"region_id":"$regionId","locale":"bg"}"""),
                        parseObject(request.body.toByteArray().decodeToString()))
                    respond("""{"result":null}""")
                }
            }
        }
        HttpClient(engine) { configureAuthClient() }.use { client ->
            val clients = features(client)
            val config = assertNotNull(clients.cases.configuration().geocoding)
            assertEquals(listOf(regionId), config.enabledRegions)
            assertEquals(4, config.minChars)
            assertEquals(99, config.maxChars)
            assertEquals(600L, config.debounceMs)
            assertEquals(3, config.maxResults)
            val matches = clients.draftGeocoding.search(ownerId, regionId, "bg", "DEMO square")
            assertEquals("DEMO square", matches.single().label)
            assertEquals(GeoPoint(0.25, 0.5), matches.single().point)
            assertNull(clients.draftGeocoding.reverse(ownerId, regionId, "bg", matches.single().point))
        }
        assertEquals(listOf("/api/v1/config", "/api/v1/geo/search", "/api/v1/geo/reverse"), contacts)
    }

    @Test
    fun draftGeocodingIsDisabledByDefaultOrIfEnabledConfigIsInvalid() = runTest {
        var call = 0
        val engine = MockEngine {
            val flag = if (++call == 1) "" else ""","geocoding_enabled":true"""
            respond("""{"flags":{"reports_enabled":true$flag},"ugc_rules_version":"DEMO"}""")
        }
        HttpClient(engine) { configureAuthClient() }.use { client ->
            val api = features(client).cases
            assertNull(api.configuration().geocoding)
            assertNull(api.configuration().geocoding)
        }
    }
    @Test
    fun confirmedAddressKeepsProvenanceWithoutAddingProviderFieldsToPublication() {
        val point = GeoPoint(0.25, 0.5)
        val locations = listOf(
            LocationSelection().select(point).confirm() to "manual",
            LocationSelection().select(LocationResult.Found(point, 12.0)).confirm() to "gps",
            LocationSelection().selectAddress(point).confirm() to "address",
        )
        locations.forEach { (selection, source) ->
            val body = draft().copy(location = selection).createRequest(draftId)
            val location = body.getValue("location").jsonObject
            assertEquals(source, location.getValue("source").jsonPrimitive.content)
            assertEquals(if (source == "gps") setOf("lat", "lon", "source", "confirmed", "accuracy_m")
                else setOf("lat", "lon", "source", "confirmed"), location.keys)
        }
    }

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
            val result = features(client).cases.editCase(ownerId, caseId, 4L, caseId, ReporterEdit.Move(GeoPoint(0.5, 0.5)))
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
            val api = features(client).cases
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
            val api = features(client).cases
            val selected = LocationSelection().select(LocationResult.Found(GeoPoint(0.0052, 0.0057), 7.5))
            assertFailsWith<IllegalArgumentException> { api.publish(draft().copy(location = selected)) }
            assertEquals(0, requests)
            api.publish(draft().copy(location = selected.confirm()))
            assertEquals(1, requests)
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
            val api = features(client).cases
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
    fun onlyAConflictFromTheCaseEndpointCanRejectItsCommand() = runTest {
        val tokens = object : TokenProvider {
            var failure = AuthApiError(409, "IDEMPOTENCY_KEY_REUSED", null)
            override suspend fun <T : Any> authenticatedForOwner(ownerId: String, request: suspend (String) -> T): T {
                assertEquals(HttpFixtures.ownerId, ownerId)
                throw failure
            }
        }
        val engine = MockEngine { request ->
            assertEquals(draftId, request.headers["Idempotency-Key"])
            respond("""{"error":{"code":"IDEMPOTENCY_KEY_REUSED"}}""", HttpStatusCode.Conflict)
        }
        HttpClient(engine) { configureAuthClient() }.use { client ->
            val blocked = FeatureClients(ApiTransport(client, HttpFixtures.baseUrl, tokens)).cases
            val observation = CaseObservation(Instant.parse(observedAt), "DEMO witness")
            assertFailsWith<CaseSessionFailure> { blocked.publish(draft()) }
            assertFailsWith<CaseSessionFailure> { blocked.addObservation(caseId, ownerId, draftId, observation) }
            assertFailsWith<CaseSessionFailure> { blocked.setFollow(caseId, ownerId, true, draftId) }
            assertFailsWith<CaseSessionFailure> { blocked.setFollow(caseId, ownerId, false, null) }
            for (status in listOf(400, 403, 404, 422)) {
                tokens.failure = AuthApiError(status, "VALIDATION_FAILED", null)
                assertFailsWith<CaseSessionFailure> { blocked.publish(draft()) }
                assertFailsWith<CaseSessionFailure> { blocked.addObservation(caseId, ownerId, draftId, observation) }
            }
            tokens.failure = AuthApiError(429, "RATE_LIMITED", 8)
            val limit = assertFailsWith<CaseSessionFailure> { blocked.publish(draft()) }
            assertEquals(8L, limit.retryAfterSeconds)
            assertEquals(0, engine.requestHistory.size)

            val cases = features(client).cases
            val problems = listOf(
                assertFailsWith<AuthApiError> { cases.publish(draft()) },
                assertFailsWith<AuthApiError> { cases.addObservation(caseId, ownerId, draftId, observation) },
                assertFailsWith<AuthApiError> { cases.setFollow(caseId, ownerId, true, draftId) },
            )
            for (problem in problems) {
                assertEquals(409, problem.status)
                assertEquals("IDEMPOTENCY_KEY_REUSED", problem.code)
            }
            assertEquals(3, engine.requestHistory.size)
        }
    }

    @Test
    fun observationWindowIsCheckedAfterEachTokenIncludingRotation() = runTest {
        var open = true
        val tokens = object : TokenProvider {
            override suspend fun <T : Any> authenticatedForOwner(ownerId: String, request: suspend (String) -> T): T {
                try {
                    return request("initial")
                } catch (problem: AuthApiError) {
                    assertEquals(401, problem.status)
                    open = false
                    return request("rotated")
                }
            }
        }
        val engine = MockEngine { respond("", HttpStatusCode.Unauthorized) }
        HttpClient(engine) { configureAuthClient() }.use { client ->
            val api = FeatureClients(ApiTransport(client, HttpFixtures.baseUrl, tokens)).cases
            val note = CaseObservation(Instant.parse(observedAt), "DEMO witness")
            repeat(2) {
                assertFailsWith<ObservationReceiptExpired> {
                    api.addObservation(caseId, ownerId, draftId, note) { open }
                }
            }
            assertEquals(1, engine.requestHistory.size)
        }
    }

    @Test
    fun refreshConflictAfterAChallengeIsUnconfirmedAndFurtherRefreshHonorsRetryAfter() = runTest {
        val observations = "/api/v1/cases/$caseId/observations"
        val refresh = "/api/v1/auth/refresh"
        var refreshCount = 0
        val engine = MockEngine { request ->
            when (request.url.encodedPath) {
                observations -> {
                    assertEquals(draftId, request.headers["Idempotency-Key"])
                    respond("", HttpStatusCode.Unauthorized)
                }
                refresh -> {
                    assertEquals(regionId, request.headers["Idempotency-Key"])
                    if (++refreshCount == 1) {
                        respond("""{"error":{"code":"IDEMPOTENCY_KEY_REUSED"}}""", HttpStatusCode.Conflict)
                    } else {
                        respond("""{"error":{"code":"RATE_LIMITED"}}""", HttpStatusCode.TooManyRequests,
                            headersOf(HttpHeaders.RetryAfter, "7"))
                    }
                }
                else -> error("Unexpected endpoint")
            }
        }
        HttpClient(engine) { configureAuthClient() }.use { client ->
            val cases = features(client) { regionId }.cases
            val observation = CaseObservation(Instant.parse(observedAt), "DEMO witness")
            assertFailsWith<CaseSessionFailure> { cases.addObservation(caseId, ownerId, draftId, observation) }
            val limited = assertFailsWith<CaseSessionFailure> { cases.addObservation(caseId, ownerId, draftId, observation) }
            assertEquals(7L, limited.retryAfterSeconds)
        }
        assertEquals(listOf(observations, refresh, refresh), engine.requestHistory.map { it.url.encodedPath })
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
            val api = features(client).cases
            assertEquals(307, assertFailsWith<AuthApiError> { api.publish(draft()) }.status)
            assertEquals(1, requests)
            val conflict = assertFailsWith<AuthApiError> { api.publish(draft()) }
            assertEquals(409, conflict.status)
            assertEquals("REQUEST_IN_PROGRESS", conflict.code)
            assertEquals(5L, conflict.retryAfterSeconds)
            assertNull(conflict.message)
        }
    }
}
