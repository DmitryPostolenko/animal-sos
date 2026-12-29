package animalsos

import animalsos.auth.AuthController
import animalsos.auth.AuthStage
import animalsos.auth.HttpAuthApi
import animalsos.auth.SecureSessionStore
import animalsos.auth.SessionRepository
import animalsos.auth.platformAuthHttpClient
import animalsos.cache.InboxPreviewCache
import animalsos.cache.PublicCaseCache
import animalsos.cases.CaseApi
import animalsos.cases.CaseBlockController
import animalsos.cases.CaseBrowserController
import animalsos.cases.CaseChatSupport
import animalsos.cases.CaseFollowUpController
import animalsos.cases.MessageDraftStore
import animalsos.cases.publicStatuses
import animalsos.drafts.DraftRepository
import animalsos.drafts.DraftStorage
import animalsos.media.PhotoPicker
import animalsos.media.PhotoSupport
import animalsos.media.platformMediaHttpClient
import animalsos.moderation.ComplaintController
import animalsos.network.ApiTransport
import animalsos.notifications.InboxController
import animalsos.policy.PolicyCatalog
import animalsos.push.DevicePushController
import animalsos.push.PushLinks
import animalsos.push.PushRegistration
import animalsos.report.DraftController
import animalsos.report.DraftGeocodingApi
import animalsos.responder.CaseAssignmentController
import animalsos.responder.ResponderController
import kotlin.time.Clock
import kotlin.uuid.Uuid
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.flow.MutableStateFlow

internal fun createAppController(
    draftStorage: DraftStorage,
    publicCaseCache: PublicCaseCache?,
    inboxPreviewCache: InboxPreviewCache?,
    secureSessionStore: SecureSessionStore,
    backendOrigin: String?,
    locale: String,
    installationId: () -> String,
    platform: String,
    pushRegistration: PushRegistration,
    photoPicker: PhotoPicker? = null,
    messageDraftStorage: SecureSessionStore? = null,
    policies: PolicyCatalog = PolicyCatalog.Development,
    scope: CoroutineScope = CoroutineScope(SupervisorJob() + Dispatchers.Main.immediate),
): AppController {
    val language = if (locale == "bg") "bg" else "en"
    fun createDraft(api: CaseApi?, geocoding: DraftGeocodingApi? = null) = DraftController(
        repository = DraftRepository(
            storage = draftStorage,
            nowEpochMillis = { Clock.System.now().toEpochMilliseconds() },
            newRequestId = { Uuid.random().toString() },
        ),
        scope = scope,
        openOnStart = api == null,
        caseApi = api,
        policies = policies,
        geocodingApi = geocoding,
        geocodingLocale = language,
    )

    if (backendOrigin == null) return AppController(draft = createDraft(null), auth = null)

    val client = platformAuthHttpClient()
    val authApi = HttpAuthApi(client, backendOrigin)
    val sessions = SessionRepository(authApi, secureSessionStore, { Uuid.random().toString() })
    val features = FeatureClients(ApiTransport(client, backendOrigin, sessions))
    val draft = createDraft(features.cases, features.draftGeocoding)
    val auth = AuthController(
        api = authApi,
        sessions = sessions,
        drafts = draft,
        scope = scope,
        locale = language,
        installationId = installationId,
        policies = policies,
    )
    val currentOwner = { auth.state.value.takeIf { it.stage == AuthStage.SignedIn }?.profile?.id }
    val cases = CaseBrowserController(features.cases, scope, publicCache = publicCaseCache)
    val followUp = CaseFollowUpController(features.cases, draft.state, scope)
    val responder = ResponderController(features.responders, scope, currentOwner)
    val assignments = CaseAssignmentController(features.assignments, scope, currentOwner)
    val complaints = ComplaintController(features.complaints, scope, currentOwner)
    val inbox = InboxController(features.inbox, scope, cache = inboxPreviewCache, currentOwner = currentOwner)
    val pushLinks = PushLinks()
    val devicePush = DevicePushController(
        features.devices, pushRegistration, scope, installationId, platform, language, currentOwner,
    )
    val foreground = MutableStateFlow(false)
    val photos = PhotoSupport(
        features.photos(platformMediaHttpClient()), photoPicker, currentOwner, foreground, scope,
        verifyAttachment = { owner, caseId ->
            val detail = features.cases.detail(caseId, owner)
            detail.summary.id == caseId && detail.summary.status in publicStatuses && detail.photos.size < 3
        },
        refresh = { owner, caseId -> cases.loadOwnerCase(owner, caseId, refresh = true) },
    )
    val chat = CaseChatSupport(
        features.chat, foreground, messageDraftStorage?.let { MessageDraftStore(it, scope) }, currentOwner,
    )
    val blocks = CaseBlockController(
        features.blocks, scope, currentOwner,
        counterpart = { source ->
            if (source.reporter) cases.blockCounterpart(source.ownerId, source.caseId)
            else assignments.blockCounterpart(source.ownerId, source.caseId)
        },
        onAccessChanging = { owner, working ->
            chat.invalidate()
            photos.invalidate()
            cases.onBlockChanging(owner, working)
            assignments.onBlockChanging(owner, working)
            responder.onBlockChanging(owner, working)
        },
    )

    SessionCoordinator(
        authState = auth.state,
        invalidatedOwners = sessions.invalidatedOwners,
        onSessionEnded = auth::onSessionEnded,
        updatePush = devicePush::sessionChanged,
        changeDraftOwner = chat::changeDraftOwner,
        clearPushLinks = pushLinks::clear,
        invalidateChat = { chat.invalidate(clearDraft = false) },
        invalidatePhotos = photos::invalidate,
        sessionListeners = listOf(
            cases::onSessionChanged, followUp::onSessionChanged, responder::onSessionChanged,
            assignments::onSessionChanged, blocks::onSessionChanged, complaints::onSessionChanged,
            inbox::onSessionChanged,
        ),
    ).start(scope)

    return AppController(
        draft = draft, auth = auth, cases = cases, followUp = followUp,
        responder = responder, assignments = assignments, chat = chat, chatForeground = foreground,
        blocks = blocks, inbox = inbox, devicePush = devicePush, pushLinks = pushLinks,
        photos = photos, complaints = complaints,
    )
}
