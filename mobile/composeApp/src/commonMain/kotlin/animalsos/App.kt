package animalsos

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawingPadding
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.unit.dp
import animalsos.auth.AuthAction
import animalsos.auth.AuthController
import animalsos.auth.AuthStage
import animalsos.auth.HttpAuthApi
import animalsos.auth.SecureSessionStore
import animalsos.auth.SessionRepository
import animalsos.auth.platformAuthHttpClient
import animalsos.cases.CaseBlockController
import animalsos.cases.CaseBlockNotice
import animalsos.cases.CaseBrowserController
import animalsos.cases.CaseChatSupport
import animalsos.cases.CaseFollowUpController
import animalsos.cases.HttpCaseApi
import animalsos.cases.MyCasesScreen
import animalsos.cases.NearbyCasesScreen
import animalsos.cases.OwnerCaseScreen
import animalsos.drafts.DraftRepository
import animalsos.drafts.DraftStorage
import animalsos.map.MapPreviewMode
import animalsos.media.HttpPhotoApi
import animalsos.media.LocalPhotoSupport
import animalsos.media.PhotoPicker
import animalsos.media.PhotoSupport
import animalsos.media.platformMediaHttpClient
import animalsos.moderation.ComplaintController
import animalsos.moderation.ComplaintDialog
import animalsos.moderation.LocalComplaints
import animalsos.notifications.InboxCaseRoute
import animalsos.notifications.InboxController
import animalsos.notifications.InboxScreen
import animalsos.notifications.InboxState
import animalsos.push.DevicePushController
import animalsos.push.PushLinks
import animalsos.push.PushRegistration
import animalsos.report.ActionButton
import animalsos.report.DraftController
import animalsos.report.DraftScreen
import animalsos.responder.CaseAssignmentController
import animalsos.responder.ResponderController
import animalsos.responder.InboxAssignmentCaseScreen
import animalsos.responder.ResponderScreen
import animalsos.resources.Res
import animalsos.resources.case_tab_mine
import animalsos.resources.case_tab_nearby
import animalsos.resources.case_tab_report
import animalsos.resources.inbox_title
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.launch
import org.jetbrains.compose.resources.stringResource
import kotlin.time.Clock
import kotlin.uuid.Uuid

// Platform hosts retain one controller per process, shared by all windows.
class AppController internal constructor(
    internal val draft: DraftController,
    internal val auth: AuthController?,
    internal val cases: CaseBrowserController? = null,
    internal val followUp: CaseFollowUpController? = null,
    internal val responder: ResponderController? = null,
    internal val assignments: CaseAssignmentController? = null,
    internal val chat: CaseChatSupport? = null,
    private val chatForeground: MutableStateFlow<Boolean> = MutableStateFlow(false),
    internal val blocks: CaseBlockController? = null,
    internal val inbox: InboxController? = null,
    internal val devicePush: DevicePushController? = null,
    internal val pushLinks: PushLinks = PushLinks(),
    internal val photos: PhotoSupport? = null,
    internal val complaints: ComplaintController? = null,
) {
    fun pushTokenChanged() {
        devicePush?.refresh()
    }

    fun pushReceived(notificationId: String) {
        val owner = auth?.state?.value?.takeIf { it.stage == AuthStage.SignedIn }?.profile?.id ?: return
        if (!chatForeground.value || !pushLinks.shouldRefresh(notificationId)) return
        inbox?.load(owner)
        cases?.onForeground()
        responder?.onForeground()
        assignments?.onForeground()
    }

    fun pushTapped(notificationId: String) {
        val stage = auth?.state?.value?.stage ?: return
        if (stage in setOf(AuthStage.Starting, AuthStage.RestoreUnavailable, AuthStage.SignedIn)) pushLinks.tapped(notificationId)
    }

    fun onForeground() {
        devicePush?.refresh()
        draft.onForeground()
        auth?.onForeground()
        cases?.onForeground()
        responder?.onForeground()
        assignments?.onForeground()
    }

    fun setChatForeground(active: Boolean) {
        chatForeground.value = active
        if (!active) photos?.background()
    }
}

internal fun createAppController(
    draftStorage: DraftStorage,
    secureSessionStore: SecureSessionStore,
    localAuthUrl: String?,
    locale: String,
    installationId: () -> String,
    platform: String,
    pushRegistration: PushRegistration,
    photoPicker: PhotoPicker? = null,
): AppController {
    val scope = CoroutineScope(SupervisorJob() + Dispatchers.Main.immediate)
    val client = localAuthUrl?.let { platformAuthHttpClient() }
    val authApi = if (client != null) HttpAuthApi(client, localAuthUrl) else null
    val sessions = authApi?.let { SessionRepository(it, secureSessionStore, { Uuid.random().toString() }) }
    val caseApi = if (client != null && sessions != null) {
        HttpCaseApi(client, localAuthUrl, sessions)
    } else {
        null
    }
    val draft = DraftController(
        repository = DraftRepository(
            storage = draftStorage,
            nowEpochMillis = { Clock.System.now().toEpochMilliseconds() },
            newRequestId = { Uuid.random().toString() },
        ),
        scope = scope,
        openOnStart = localAuthUrl == null,
        caseApi = caseApi,
    )
    val auth = if (authApi != null && sessions != null) {
        AuthController(
            api = authApi,
            sessions = sessions,
            drafts = draft,
            scope = scope,
            locale = if (locale == "bg") "bg" else "en",
            installationId = installationId,
        )
    } else {
        null
    }
    val cases = caseApi?.let { CaseBrowserController(it, scope) }
    val followUp = caseApi?.let { CaseFollowUpController(it, draft.state, scope) }
    val currentOwner = { auth?.state?.value?.takeIf { it.stage == AuthStage.SignedIn }?.profile?.id }
    val pushLinks = PushLinks()
    val devicePush = caseApi?.let {
        DevicePushController(it, pushRegistration, scope, installationId, platform, if (locale == "bg") "bg" else "en", currentOwner)
    }
    val responder = caseApi?.let { ResponderController(it, scope, currentOwner) }
    val assignments = caseApi?.let { CaseAssignmentController(it, scope, currentOwner) }
    val complaints = caseApi?.let { ComplaintController(it, scope, currentOwner) }
    val inbox = caseApi?.let { InboxController(it, scope, currentOwner) }
    val chatForeground = MutableStateFlow(false)
    val photos = if (caseApi != null && sessions != null && localAuthUrl != null) {
        PhotoSupport(HttpPhotoApi(caseApi, platformMediaHttpClient(), localAuthUrl, sessions), photoPicker, currentOwner, chatForeground)
    } else null
    val chat = caseApi?.let { CaseChatSupport(it, chatForeground, currentOwner) }
    val blocks = caseApi?.let {
        CaseBlockController(
            it, scope, currentOwner,
            counterpart = { source ->
                if (source.reporter) cases?.blockCounterpart(source.ownerId, source.caseId)
                else assignments?.blockCounterpart(source.ownerId, source.caseId)
            },
            onAccessChanging = { owner, working ->
                chat?.invalidate()
                photos?.invalidate()
                cases?.onBlockChanging(owner, working)
                assignments?.onBlockChanging(owner, working)
                responder?.onBlockChanging(owner, working)
            },
        )
    }
    if (auth != null && sessions != null && cases != null) {
        scope.launch {
            auth.state.map { it.stage to it.profile?.id }.distinctUntilChanged().collect { (stage, id) ->
                if (stage != AuthStage.Starting && stage != AuthStage.RestoreUnavailable) {
                    val owner = id.takeIf { stage == AuthStage.SignedIn }
                    devicePush?.sessionChanged(owner)
                    if (owner == null) pushLinks.clear()
                }
            }
        }
        scope.launch { sessions.invalidatedOwners.collect(auth::onSessionEnded) }
        scope.launch {
            auth.state.map { it.profile?.id?.takeIf { _ -> it.stage == AuthStage.SignedIn } }
                .distinctUntilChanged().collect { owner ->
                    chat?.invalidate()
                    photos?.invalidate()
                    cases.onSessionChanged(owner)
                    followUp?.onSessionChanged(owner)
                    responder?.onSessionChanged(owner)
                    assignments?.onSessionChanged(owner)
                    blocks?.onSessionChanged(owner)
                    complaints?.onSessionChanged(owner)
                    inbox?.onSessionChanged(owner)
                }
        }
    }
    return AppController(draft, auth, cases, followUp, responder, assignments, chat, chatForeground, blocks, inbox, devicePush, pushLinks, photos, complaints)
}

private enum class AppTab { Nearby, Report, MyCases, Responder, Inbox }

private data class OpenReport(val id: String, val ownerId: String, val justPublished: Boolean)

@Composable
fun App(controller: AppController, mapMode: MapPreviewMode = MapPreviewMode.Demo) {
    CompositionLocalProvider(LocalPhotoSupport provides controller.photos, LocalComplaints provides controller.complaints) {
        AppContent(controller, mapMode)
    }
}

@Composable
private fun AppContent(controller: AppController, mapMode: MapPreviewMode) {
    val auth = controller.auth
    val cases = controller.cases
    if (auth == null || cases == null) {
        val accountAction: (@Composable () -> Unit)? = auth?.let { { AuthAction(it) } }
        DraftScreen(controller.draft, mapMode, accountAction)
        return
    }

    val account by auth.state.collectAsState()
    val ownerId = account.profile?.id?.takeIf { account.stage == AuthStage.SignedIn }
    if (ownerId != null && controller.complaints != null) ComplaintDialog(controller.complaints, ownerId)
    val draft by controller.draft.state.collectAsState()
    var tab by remember { mutableStateOf(AppTab.Report) }
    var openReport by remember { mutableStateOf<OpenReport?>(null) }
    var responderReturnTab by remember { mutableStateOf(AppTab.Report) }
    var inboxOwner by remember { mutableStateOf<String?>(null) }
    var inboxReturnTab by remember { mutableStateOf(AppTab.Report) }
    val openResponder: (() -> Unit)? = if (controller.responder != null && tab != AppTab.Responder) {
        {
            responderReturnTab = tab
            tab = AppTab.Responder
        }
    } else {
        null
    }
    LaunchedEffect(draft.publishedCase, ownerId) {
        val published = draft.publishedCase ?: return@LaunchedEffect
        val owner = ownerId ?: return@LaunchedEffect
        if (auth.state.value.profile?.id == owner && controller.draft.state.value.publishedCase === published) {
            cases.onSessionChanged(owner)
            cases.rememberPublishedCase(owner, published)
            openReport = OpenReport(published.summary.id, owner, justPublished = true)
            tab = AppTab.MyCases
            controller.draft.clearPublishedCase()
        }
    }
    LaunchedEffect(ownerId) {
        if (openReport?.ownerId != ownerId) openReport = null
        if (inboxOwner != ownerId) {
            inboxOwner = null
            if (tab == AppTab.Inbox) tab = AppTab.Report
            if (responderReturnTab == AppTab.Inbox) responderReturnTab = AppTab.Report
        }
    }
    val pendingLink by controller.pushLinks.pending.collectAsState()
    LaunchedEffect(pendingLink, ownerId) {
        val id = pendingLink ?: return@LaunchedEffect
        val owner = ownerId ?: return@LaunchedEffect
        if (auth.state.value.profile?.id != owner || controller.pushLinks.pending.value != id) return@LaunchedEffect
        if (tab != AppTab.Inbox) inboxReturnTab = tab
        inboxOwner = owner
        tab = AppTab.Inbox
        controller.inbox?.openNotification(owner, id)
        controller.pushLinks.consume(id)
    }
    Column(Modifier.fillMaxSize().background(Color(0xFFF8F9F3)).safeDrawingPadding()) {
        Box(Modifier.weight(1f)) {
            if (tab == AppTab.Report) {
                DraftScreen(controller.draft, mapMode, controller.followUp, ownerId) { AuthAction(auth, openResponder) }
            } else {
                Column(Modifier.fillMaxSize()) {
                    Box(Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 8.dp)) {
                        AuthAction(auth, openResponder)
                    }
                    Box(Modifier.weight(1f)) {
                        when (tab) {
                            AppTab.Nearby -> NearbyCasesScreen(cases, mapMode, controller.followUp, ownerId)
                            AppTab.MyCases -> {
                                val opened = openReport
                                if (opened != null && opened.ownerId == ownerId) {
                                    OwnerCaseScreen(
                                        cases, opened.ownerId, opened.id,
                                        onBack = { openReport = null },
                                        justPublished = opened.justPublished,
                                        chat = controller.chat,
                                        blocks = controller.blocks,
                                    )
                                } else {
                                    MyCasesScreen(cases, ownerId, controller.assignments, controller.chat, controller.blocks) { id ->
                                        if (ownerId != null) openReport = OpenReport(id, ownerId, justPublished = false)
                                    }
                                }
                            }
                            AppTab.Responder -> {
                                val responder = checkNotNull(controller.responder)
                                ResponderScreen(
                                    responder, cases, checkNotNull(controller.assignments), ownerId, controller.chat,
                                    controller.blocks,
                                    onBack = { tab = responderReturnTab },
                                )
                            }
                            AppTab.Inbox -> if (ownerId != null && inboxOwner == ownerId) {
                                InboxTab(controller, cases, ownerId, onBack = { tab = inboxReturnTab })
                            }
                            AppTab.Report -> Unit
                        }
                    }
                }
            }
        }
        if (ownerId != null && controller.blocks != null) CaseBlockNotice(controller.blocks, ownerId)
        Row(
            Modifier.fillMaxWidth().padding(horizontal = 12.dp, vertical = 8.dp),
            horizontalArrangement = Arrangement.spacedBy(8.dp),
        ) {
            Box(Modifier.weight(1f)) {
                ActionButton(stringResource(Res.string.case_tab_nearby), "app_nav_nearby", tab != AppTab.Nearby) {
                    openReport = null
                    tab = AppTab.Nearby
                }
            }
            Box(Modifier.weight(1f)) {
                ActionButton(stringResource(Res.string.case_tab_report), "app_nav_report", tab != AppTab.Report) {
                    openReport = null
                    tab = AppTab.Report
                }
            }
            Box(Modifier.weight(1f)) {
                ActionButton(
                    stringResource(Res.string.case_tab_mine),
                    "app_nav_mine",
                    tab != AppTab.MyCases || openReport != null,
                ) {
                    openReport = null
                    tab = AppTab.MyCases
                }
            }
            if (ownerId != null && controller.inbox != null) {
                Box(Modifier.weight(1f)) {
                    ActionButton(stringResource(Res.string.inbox_title), "app_nav_inbox", tab != AppTab.Inbox) {
                        if (tab != AppTab.Responder || responderReturnTab != AppTab.Inbox) inboxReturnTab = tab
                        inboxOwner = ownerId
                        tab = AppTab.Inbox
                    }
                }
            }
        }
    }
}

@Composable
private fun InboxTab(controller: AppController, cases: CaseBrowserController, ownerId: String, onBack: () -> Unit) {
    val inbox = checkNotNull(controller.inbox)
    val state by inbox.state.collectAsState()
    DisposableEffect(inbox, ownerId) {
        inbox.show(ownerId)
        onDispose { inbox.hide(ownerId) }
    }
    val visibleState = state.takeIf { it.ownerId == ownerId } ?: InboxState()
    val openedCase = visibleState.openedCase
    when (openedCase?.route) {
        InboxCaseRoute.Reporter -> OwnerCaseScreen(
            cases, ownerId, openedCase.id,
            onBack = { inbox.closeCase(ownerId) },
            chat = controller.chat,
            blocks = controller.blocks,
        )
        InboxCaseRoute.Responder -> InboxAssignmentCaseScreen(
            checkNotNull(controller.assignments), ownerId, openedCase.id, openedCase.allowEligible,
            chat = controller.chat, blocks = controller.blocks, onBack = { inbox.closeCase(ownerId) },
        )
        null -> InboxScreen(inbox, ownerId, visibleState, controller.devicePush, cases, onBack)
    }
}
