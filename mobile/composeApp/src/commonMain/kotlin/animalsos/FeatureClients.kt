package animalsos

import animalsos.cases.CaseApi
import animalsos.cases.CaseBlockApi
import animalsos.cases.CaseChatApi
import animalsos.cases.HttpCaseApi
import animalsos.cases.HttpCaseBlockApi
import animalsos.cases.HttpCaseChatApi
import animalsos.cases.HttpCaseLifecycleApi
import animalsos.media.HttpPhotoApi
import animalsos.media.PhotoApi
import animalsos.moderation.ComplaintApi
import animalsos.moderation.HttpComplaintApi
import animalsos.network.ApiTransport
import animalsos.notifications.HttpInboxApi
import animalsos.notifications.InboxApi
import animalsos.push.DeviceApi
import animalsos.push.HttpDeviceApi
import animalsos.report.DraftGeocodingApi
import animalsos.report.HttpDraftGeocodingApi
import animalsos.responder.CaseAssignmentApi
import animalsos.responder.HttpCaseAssignmentApi
import animalsos.responder.HttpResponderApi
import animalsos.responder.ResponderApi
import io.ktor.client.HttpClient
import kotlin.time.Clock
import kotlin.time.Instant

// Bind the shared lifecycle and transport once. Controllers receive only their feature interface.
internal class FeatureClients(private val transport: ApiTransport) {
    private val lifecycle = HttpCaseLifecycleApi(transport)
    val cases: CaseApi = HttpCaseApi(transport, lifecycle)
    val draftGeocoding: DraftGeocodingApi = HttpDraftGeocodingApi(transport, cases::regions)
    val assignments: CaseAssignmentApi = HttpCaseAssignmentApi(transport, lifecycle)
    val responders: ResponderApi = HttpResponderApi(transport)
    val chat: CaseChatApi = HttpCaseChatApi(transport, cases, assignments)
    val blocks: CaseBlockApi = HttpCaseBlockApi(transport)
    val complaints: ComplaintApi = HttpComplaintApi(transport)
    val inbox: InboxApi = HttpInboxApi(transport)
    val devices: DeviceApi = HttpDeviceApi(transport)

    fun photos(objects: HttpClient, now: () -> Instant = { Clock.System.now() }): PhotoApi =
        HttpPhotoApi(transport, cases::configuration, objects, now)
}
