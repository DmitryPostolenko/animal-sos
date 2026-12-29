package animalsos.cases

import animalsos.auth.AuthApiError
import animalsos.auth.configureAuthClient
import animalsos.cases.HttpFixtures.assignee
import animalsos.cases.HttpFixtures.caseId
import animalsos.cases.HttpFixtures.draftId
import animalsos.cases.HttpFixtures.features
import animalsos.cases.HttpFixtures.observedAt
import animalsos.cases.HttpFixtures.otherOwner
import animalsos.cases.HttpFixtures.ownerId
import animalsos.cases.HttpFixtures.participant
import animalsos.cases.HttpFixtures.regionId
import animalsos.cases.HttpFixtures.summary
import animalsos.network.CaseResponseError
import animalsos.notifications.AccountWarning
import animalsos.notifications.InboxCaseRoute
import animalsos.notifications.NotificationType
import animalsos.notifications.OutreachReply
import animalsos.notifications.ReportReply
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
import kotlin.test.assertNull
import kotlin.test.assertTrue
import kotlinx.coroutines.test.runTest
import kotlinx.serialization.json.jsonPrimitive

class HttpInboxApiTest {
    @Test
    fun outreachUsesOptedInReadsAndAnOwnerBoundFixedReplyWithoutASeparateReadRequest() = runTest {
        val reminder = """{"id":"$draftId","type":"operator_reminder","case_id":"$caseId","report_id":null,
            "created_at":"$observedAt","read_at":null,"report_reply_key":null}"""
        val read = reminder.replace("\"read_at\":null", "\"read_at\":\"$observedAt\"")
        val contact = read.replace(draftId, regionId).replace("operator_reminder", "operator_contact")
            .dropLast(1) + ""","outreach_reply":"need_help"}"""
        var posts = 0
        val engine = MockEngine { request ->
            assertEquals("Bearer demo-case-access", request.headers[HttpHeaders.Authorization])
            assertEquals("no-store", request.headers[HttpHeaders.CacheControl])
            if (request.method == HttpMethod.Get) {
                assertEquals("true", request.headers["X-Animal-SOS-Outreach"])
                when (request.url.encodedPath) {
                    "/api/v1/notifications" -> respond("""{"items":[$reminder,$contact],"next_cursor":null}""")
                    "/api/v1/notifications/$draftId" -> {
                        assertEquals("true", request.headers["X-Animal-SOS-Include-Case-Status"])
                        respond(read.dropLast(1) + ""","outreach_reply":"still_active"}""")
                    }
                    else -> error("Unexpected lookup")
                }
            } else {
                assertEquals(HttpMethod.Post, request.method)
                assertEquals("/api/v1/notifications/$draftId/reply", request.url.encodedPath)
                val body = parseObject(request.body.toByteArray().decodeToString())
                val reply = if (++posts <= 2) "still_active" else "need_help"
                assertEquals(parseObject("""{"reply":"$reply"}"""), body)
                respond("", when (posts) {
                    1, 2 -> HttpStatusCode.NoContent
                    3 -> HttpStatusCode.Conflict
                    4 -> HttpStatusCode.NotFound
                    else -> HttpStatusCode.OK
                })
            }
        }
        HttpClient(engine) { configureAuthClient() }.use { client ->
            val api = features(client).inbox
            val (first, second) = api.notifications(ownerId, null).items
            assertEquals(NotificationType.OperatorReminder, first.type)
            assertEquals(caseId, first.caseId)
            assertNull(first.outreachReply)
            assertEquals(NotificationType.OperatorContact, second.type)
            assertEquals(OutreachReply.NeedHelp, second.outreachReply)
            assertFailsWith<AuthApiError> { api.replyToOutreach(otherOwner, draftId, OutreachReply.StillActive) }
            assertFailsWith<IllegalArgumentException> { api.replyToOutreach(ownerId, "../read", OutreachReply.NeedHelp) }
            repeat(2) { api.replyToOutreach(ownerId, draftId, OutreachReply.StillActive) }
            val updated = api.notification(ownerId, draftId)
            assertEquals(OutreachReply.StillActive, updated.outreachReply)
            assertTrue(updated.isRead)
            for (status in listOf(409, 404)) {
                assertEquals(status, assertFailsWith<AuthApiError> {
                    api.replyToOutreach(ownerId, draftId, OutreachReply.NeedHelp)
                }.status)
            }
            assertFailsWith<CaseResponseError> { api.replyToOutreach(ownerId, draftId, OutreachReply.NeedHelp) }
        }
        assertEquals(5, posts)
    }

    @Test
    fun outreachRequiresACaseAndRejectsCrossTypeRepliesAndUnapprovedContent() = runTest {
        val notice = """{"id":"$draftId","type":"operator_contact","case_id":"$caseId","report_id":null,
            "created_at":"$observedAt","read_at":null,"report_reply_key":null,"outreach_reply":"need_help"}"""
        val responses = listOf(
            notice.replace("\"$caseId\"", "null"),
            notice.replace("operator_contact", "case_status_changed"),
            notice.replace("\"need_help\"", "null"),
            notice.replace("need_help", "unknown"),
            notice.replace("\"report_id\":null", "\"report_id\":\"$regionId\""),
            notice.replace("\"report_reply_key\":null", "\"report_reply_key\":\"reports.received\""),
            notice.dropLast(1) + ""","private_note":"DEMO"}""",
        ).iterator()
        val engine = MockEngine { respond(responses.next()) }
        HttpClient(engine) { configureAuthClient() }.use { client ->
            val api = features(client).inbox
            while (responses.hasNext()) assertFailsWith<CaseResponseError> { api.notification(ownerId, draftId) }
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
            val api = features(client).inbox
            assertEquals(AccountWarning.Safety, api.notification(ownerId, draftId).warning)
            while (responses.hasNext()) assertFailsWith<CaseResponseError> { api.notification(ownerId, draftId) }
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
            val clients = features(client)
            assertFailsWith<AuthApiError> { clients.devices.registerDevice(otherOwner, draftId, "android", "DEMO-device", "bg") }
            val binding = clients.devices.registerDevice(ownerId, draftId, "android", "DEMO-device", "bg")
            assertEquals(caseId, binding)
            clients.devices.removeDevice(ownerId, binding)
            assertEquals(caseId, clients.inbox.notification(ownerId, draftId).caseId)
            assertFailsWith<CaseResponseError> { clients.inbox.notification(ownerId, regionId) }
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
            val api = features(client).inbox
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
            val api = features(client).inbox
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
            val api = features(client).inbox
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
            val api = features(client).inbox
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
}
