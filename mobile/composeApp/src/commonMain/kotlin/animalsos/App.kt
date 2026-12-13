package animalsos

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawingPadding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.selection.selectableGroup
import androidx.compose.foundation.verticalScroll
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.saveable.rememberSaveableStateHolder
import androidx.compose.runtime.setValue
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import animalsos.auth.AccountPage
import animalsos.auth.AuthAction
import animalsos.auth.AuthController
import animalsos.auth.AuthNotice
import animalsos.auth.AuthStage
import animalsos.auth.HttpAuthApi
import animalsos.auth.SecureSessionStore
import animalsos.auth.SessionRepository
import animalsos.auth.authNoticeText
import animalsos.auth.platformAuthHttpClient
import animalsos.cases.BrowserText
import animalsos.cases.CaseBlockController
import animalsos.cases.CaseBlockNotice
import animalsos.cases.CaseBrowserController
import animalsos.cases.CaseChatSupport
import animalsos.cases.CaseFollowUpController
import animalsos.cases.HttpCaseApi
import animalsos.cases.MessageDraftStore
import animalsos.cases.MyCasesScreen
import animalsos.cases.NearbyCasesScreen
import animalsos.cases.OwnerCaseScreen
import animalsos.cases.RegionalContacts
import animalsos.drafts.DraftRepository
import animalsos.drafts.DraftStorage
import animalsos.drafts.data.RoomDraftStorage
import animalsos.help.HelpScreen
import animalsos.location.LocationProvider
import animalsos.location.ManualOnlyLocationProvider
import animalsos.map.MapPreviewMode
import animalsos.policy.PolicyCatalog
import animalsos.media.HttpPhotoApi
import animalsos.media.LocalPhotoSupport
import animalsos.media.PhotoPicker
import animalsos.media.PhotoSupport
import animalsos.media.platformMediaHttpClient
import animalsos.moderation.ComplaintController
import animalsos.moderation.ComplaintDialog
import animalsos.moderation.LocalComplaints
import animalsos.navigation.AppRoute
import animalsos.navigation.AppTab
import animalsos.navigation.LocalExternalNavigation
import animalsos.navigation.RouteBackHandler
import animalsos.navigation.RouteStack
import animalsos.navigation.rememberExternalNavigation
import animalsos.notifications.InboxController
import animalsos.notifications.InboxTab
import animalsos.push.DevicePushController
import animalsos.push.PushLinks
import animalsos.push.PushRegistration
import animalsos.report.ActionButton
import animalsos.report.DraftController
import animalsos.report.DraftScreen
import animalsos.report.LocalLocationProvider
import animalsos.report.NavigationButton
import animalsos.responder.CaseAssignmentController
import animalsos.responder.ResponderController
import animalsos.responder.ResponderScreen
import animalsos.resources.Res
import animalsos.resources.app_nav_help
import animalsos.resources.app_nav_return
import animalsos.resources.auth_restoring
import animalsos.resources.draft_retry
import animalsos.resources.case_tab_mine
import animalsos.resources.case_tab_nearby
import animalsos.resources.case_tab_report
import animalsos.resources.inbox_title
import animalsos.time.LocalDisplayTick
import animalsos.time.displayTick
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.launch
import org.jetbrains.compose.resources.stringResource
import kotlin.time.Clock
import kotlin.uuid.Uuid

internal val LocalAppForeground = staticCompositionLocalOf<StateFlow<Boolean>> { MutableStateFlow(true) }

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
        responder?.onForeground()
        assignments?.onForeground(refreshOpenedDetail = false)
    }

    internal val appForeground: StateFlow<Boolean> get() = chatForeground

    fun setChatForeground(active: Boolean) {
        chatForeground.value = active
        if (!active) photos?.background()
    }
}

internal fun createAppController(
    draftStorage: DraftStorage,
    secureSessionStore: SecureSessionStore,
    backendOrigin: String?,
    locale: String,
    installationId: () -> String,
    platform: String,
    pushRegistration: PushRegistration,
    photoPicker: PhotoPicker? = null,
    messageDraftStorage: SecureSessionStore? = null,
    policies: PolicyCatalog = PolicyCatalog.Development,
): AppController {
    val scope = CoroutineScope(SupervisorJob() + Dispatchers.Main.immediate)
    val client = backendOrigin?.let { platformAuthHttpClient() }
    val authApi = if (client != null) HttpAuthApi(client, backendOrigin) else null
    val sessions = authApi?.let { SessionRepository(it, secureSessionStore, { Uuid.random().toString() }) }
    val caseApi = if (client != null && sessions != null) {
        HttpCaseApi(client, backendOrigin, sessions)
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
        openOnStart = backendOrigin == null,
        caseApi = caseApi,
        policies = policies,
    )
    val auth = if (authApi != null && sessions != null) {
        AuthController(
            api = authApi,
            sessions = sessions,
            drafts = draft,
            scope = scope,
            locale = if (locale == "bg") "bg" else "en",
            installationId = installationId,
            policies = policies,
        )
    } else {
        null
    }
    val localStorage = draftStorage as? RoomDraftStorage
    val cases = caseApi?.let { CaseBrowserController(it, scope, publicCache = localStorage?.publicCaseCache) }
    val followUp = caseApi?.let { CaseFollowUpController(it, draft.state, scope) }
    val currentOwner = { auth?.state?.value?.takeIf { it.stage == AuthStage.SignedIn }?.profile?.id }
    val pushLinks = PushLinks()
    val devicePush = caseApi?.let {
        DevicePushController(it, pushRegistration, scope, installationId, platform, if (locale == "bg") "bg" else "en", currentOwner)
    }
    val responder = caseApi?.let { ResponderController(it, scope, currentOwner) }
    val assignments = caseApi?.let { CaseAssignmentController(it, scope, currentOwner) }
    val complaints = caseApi?.let { ComplaintController(it, scope, currentOwner) }
    val inbox = caseApi?.let { InboxController(it, scope, cache = localStorage?.inboxPreviewCache, currentOwner = currentOwner) }
    val chatForeground = MutableStateFlow(false)
    val photos = if (caseApi != null && sessions != null && backendOrigin != null) {
        PhotoSupport(HttpPhotoApi(caseApi, platformMediaHttpClient(), backendOrigin, sessions), photoPicker, currentOwner, chatForeground)
    } else null
    val chat = caseApi?.let {
        CaseChatSupport(it, chatForeground, messageDraftStorage?.let { storage -> MessageDraftStore(storage, scope) }, currentOwner)
    }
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
                    chat?.changeDraftOwner(owner)
                    if (owner == null) pushLinks.clear()
                }
            }
        }
        scope.launch { sessions.invalidatedOwners.collect(auth::onSessionEnded) }
        scope.launch {
            auth.state.map { it.profile?.id?.takeIf { _ -> it.stage == AuthStage.SignedIn } }
                .distinctUntilChanged().collect { owner ->
                    chat?.invalidate(clearDraft = false)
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

@Composable
fun App(
    controller: AppController,
    mapMode: MapPreviewMode = MapPreviewMode.Demo,
    locationProvider: LocationProvider = ManualOnlyLocationProvider,
    nearbyMapMode: MapPreviewMode = mapMode,
) {
    CompositionLocalProvider(
        LocalPhotoSupport provides controller.photos,
        LocalLocationProvider provides locationProvider,
        LocalComplaints provides controller.complaints,
        LocalAppForeground provides controller.appForeground,
        LocalDisplayTick provides displayTick(controller.appForeground),
        LocalExternalNavigation provides rememberExternalNavigation(),
    ) {
        AppContent(controller, mapMode, nearbyMapMode)
    }
}

@Composable
private fun AppContent(controller: AppController, mapMode: MapPreviewMode, nearbyMapMode: MapPreviewMode) {
    val auth = controller.auth
    val cases = controller.cases
    if (auth == null || cases == null) {
        LocalDraftApp(controller, mapMode)
        return
    }

    val account by auth.state.collectAsState()
    val ownerId = account.profile?.id?.takeIf { account.stage == AuthStage.SignedIn }
    if (ownerId != null && controller.complaints != null) ComplaintDialog(controller.complaints, ownerId)
    val draft by controller.draft.state.collectAsState()
    val screenState = rememberSaveableStateHolder()
    var stack by rememberSaveable(stateSaver = RouteStack.Saver) { mutableStateOf(RouteStack()) }
    val verifying = account.stage == AuthStage.Starting || account.stage == AuthStage.RestoreUnavailable
    val visible = stack.visibleTo(ownerId, verifying)
    val route = visible.current
    val tab = route.tab
    val back = { stack = visible.back() }
    RouteBackHandler(visible.canGoBack, back)
    val openHelp = { stack = visible.select(AppTab.Help, ownerId) }
    val openContacts = { stack = visible.select(AppTab.Contacts, ownerId) }
    val openResponder: (() -> Unit)? = if (controller.responder != null && tab != AppTab.Responder) {
        { stack = visible.select(AppTab.Responder, auth.state.value.profile?.id) }
    } else null

    // Keep the saved path while checking a cold session. A verified change of owner is final.
    LaunchedEffect(ownerId, verifying) {
        if (!verifying) stack = stack.forOwner(ownerId)
    }
    LaunchedEffect(stack) {
        for (entry in listOf(AppTab.MyCases, AppTab.Responder, AppTab.Inbox, AppTab.Help)) {
            if (!stack.hasTab(entry)) screenState.removeState(entry.name)
        }
    }
    LaunchedEffect(draft.publishedCase, ownerId) {
        val published = draft.publishedCase ?: return@LaunchedEffect
        val owner = ownerId ?: return@LaunchedEffect
        if (auth.state.value.profile?.id == owner && controller.draft.state.value.publishedCase === published) {
            cases.onSessionChanged(owner)
            cases.rememberPublishedCase(owner, published)
            stack = stack.report(published.summary.id, owner, justPublished = true)
            controller.draft.clearPublishedCase()
        }
    }
    val pendingLink by controller.pushLinks.pending.collectAsState()
    LaunchedEffect(pendingLink, ownerId) {
        val id = pendingLink ?: return@LaunchedEffect
        val owner = ownerId ?: return@LaunchedEffect
        if (auth.state.value.profile?.id != owner || controller.pushLinks.pending.value != id) return@LaunchedEffect
        stack = stack.select(AppTab.Inbox, owner)
        controller.inbox?.openNotification(owner, id)
        controller.pushLinks.consume(id)
    }
    Column(Modifier.fillMaxSize().background(Color(0xFFF8F9F3)).safeDrawingPadding()) {
        AppHeader(openHelp, tab == AppTab.Help) { AuthAction(auth, cases, openResponder) }
        Box(Modifier.weight(1f)) {
            when (tab) {
                AppTab.Report -> if (account.stage == AuthStage.RestoreUnavailable) {
                    Column(
                        Modifier.verticalScroll(rememberScrollState()).padding(16.dp),
                        verticalArrangement = Arrangement.spacedBy(8.dp),
                    ) {
                        val message = if (account.busy) stringResource(Res.string.auth_restoring)
                            else authNoticeText(account.notice ?: AuthNotice.Unavailable)
                        BrowserText(message, Modifier.semantics { liveRegion = LiveRegionMode.Polite })
                        ActionButton(stringResource(Res.string.draft_retry), "draft_session_retry", !account.busy, auth::restore)
                    }
                } else screenState.SaveableStateProvider(AppTab.Report.name) {
                    DraftScreen(
                        controller.draft, mapMode, controller.followUp, ownerId,
                        accountAction = null, publicationAvailable = true, onContacts = openContacts,
                    )
                }
                AppTab.Nearby -> NearbyCasesScreen(cases, nearbyMapMode, controller.followUp, ownerId)
                AppTab.MyCases -> {
                    if (route is AppRoute.OwnerCase) {
                        OwnerCaseScreen(
                            cases, route.account, route.id,
                            onBack = back, justPublished = route.justPublished,
                            chat = controller.chat, blocks = controller.blocks,
                        )
                    } else screenState.SaveableStateProvider(tab.name) {
                        MyCasesScreen(cases, ownerId, controller.assignments, controller.chat, controller.blocks) { id ->
                            if (ownerId != null) stack = visible.report(id, ownerId)
                        }
                    }
                }
                AppTab.Responder -> {
                    // Wait for setup to finish so the first eligibility query uses the saved service area.
                    val creatingProfile = account.panelOpen && account.accountPage == AccountPage.PilotOnboarding &&
                        account.profile?.hasResponderProfile == false
                    if (!creatingProfile) screenState.SaveableStateProvider(tab.name) {
                        ResponderScreen(
                            checkNotNull(controller.responder), cases, checkNotNull(controller.assignments), ownerId,
                            controller.chat, controller.blocks, onBack = back,
                        )
                    }
                }
                AppTab.Inbox -> if (ownerId != null) screenState.SaveableStateProvider(tab.name) {
                    InboxTab(controller, cases, ownerId, onBack = back)
                }
                AppTab.Help -> screenState.SaveableStateProvider(tab.name) {
                    HelpScreen(
                        onClose = back, onContacts = openContacts,
                        showLocalDemo = auth.policies.isDevelopment, policies = auth.policies,
                    )
                }
                AppTab.Contacts -> Column(
                    Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(16.dp).testTag("app_contacts"),
                    verticalArrangement = Arrangement.spacedBy(12.dp),
                ) {
                    ActionButton(stringResource(Res.string.app_nav_return), "app_contacts_back", back)
                    RegionalContacts(cases)
                }
            }
        }
        if (ownerId != null && controller.blocks != null) CaseBlockNotice(controller.blocks, ownerId)
        val inbox = ownerId != null && controller.inbox != null
        AppNavigation(tab, inbox) { next ->
            stack = visible.select(next, ownerId)
        }
    }
}

@Composable
private fun LocalDraftApp(controller: AppController, mapMode: MapPreviewMode) {
    var showHelp by rememberSaveable { mutableStateOf(false) }
    val screenState = rememberSaveableStateHolder()
    Column(Modifier.fillMaxSize().background(Color(0xFFF8F9F3)).safeDrawingPadding()) {
        AppHeader(openHelp = { showHelp = true }, showingHelp = showHelp)
        Box(Modifier.weight(1f)) {
            if (showHelp) {
                HelpScreen(onClose = { showHelp = false }, onContacts = null, showLocalDemo = false)
            } else {
                screenState.SaveableStateProvider(AppTab.Report.name) { DraftScreen(controller.draft, mapMode) }
            }
        }
        NavigationButton(stringResource(Res.string.case_tab_report), "app_nav_report", !showHelp) { showHelp = false }
    }
}

@Composable
private fun AppHeader(openHelp: () -> Unit, showingHelp: Boolean, accountAction: (@Composable () -> Unit)? = null) {
    Row(
        Modifier.fillMaxWidth().padding(horizontal = 12.dp, vertical = 8.dp),
        horizontalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        if (accountAction != null) Box(Modifier.weight(1f)) { accountAction() }
        Box(Modifier.weight(1f)) {
            NavigationButton(stringResource(Res.string.app_nav_help), "app_nav_help", showingHelp, openHelp)
        }
    }
}

private enum class PrimaryTab(val tab: AppTab, val tag: String) {
    Nearby(AppTab.Nearby, "app_nav_nearby"),
    Report(AppTab.Report, "app_nav_report"),
    MyCases(AppTab.MyCases, "app_nav_mine"),
    Inbox(AppTab.Inbox, "app_nav_inbox"),
}

@Composable
private fun AppNavigation(tab: AppTab, inbox: Boolean, onSelected: (AppTab) -> Unit) {
    val entries = if (inbox) PrimaryTab.entries else PrimaryTab.entries.take(3)
    BoxWithConstraints(Modifier.fillMaxWidth().padding(horizontal = 12.dp, vertical = 8.dp)) {
        val columns = if (LocalDensity.current.fontScale >= 1.35f || maxWidth < 340.dp) 2 else entries.size
        Column(Modifier.selectableGroup(), verticalArrangement = Arrangement.spacedBy(8.dp)) {
            entries.chunked(columns).forEach { row ->
                Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    row.forEach { item ->
                        Box(Modifier.weight(1f)) {
                            val text = when (item) {
                                PrimaryTab.Nearby -> Res.string.case_tab_nearby
                                PrimaryTab.Report -> Res.string.case_tab_report
                                PrimaryTab.MyCases -> Res.string.case_tab_mine
                                PrimaryTab.Inbox -> Res.string.inbox_title
                            }
                            NavigationButton(stringResource(text), item.tag, tab == item.tab) { onSelected(item.tab) }
                        }
                    }
                    repeat(columns - row.size) { Box(Modifier.weight(1f)) }
                }
            }
        }
    }
}
