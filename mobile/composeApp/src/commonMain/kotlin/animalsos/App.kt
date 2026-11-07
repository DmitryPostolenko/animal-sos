package animalsos

import androidx.compose.runtime.Composable
import animalsos.auth.AuthAction
import animalsos.auth.AuthController
import animalsos.auth.HttpAuthApi
import animalsos.auth.SecureSessionStore
import animalsos.auth.SessionRepository
import animalsos.auth.platformAuthHttpClient
import animalsos.drafts.DraftRepository
import animalsos.drafts.DraftStorage
import animalsos.map.MapPreviewMode
import animalsos.report.DraftController
import animalsos.report.DraftScreen
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlin.time.Clock
import kotlin.uuid.Uuid

// Platform hosts retain one controller per process, shared by all windows.
class AppController internal constructor(
    internal val draft: DraftController,
    internal val auth: AuthController?,
) {
    fun onForeground() {
        draft.onForeground()
        auth?.onForeground()
    }
}

internal fun createAppController(
    draftStorage: DraftStorage,
    secureSessionStore: SecureSessionStore,
    localAuthUrl: String?,
    locale: String,
    installationId: () -> String,
): AppController {
    val scope = CoroutineScope(SupervisorJob() + Dispatchers.Main.immediate)
    val draft = DraftController(
        repository = DraftRepository(
            storage = draftStorage,
            nowEpochMillis = { Clock.System.now().toEpochMilliseconds() },
            newRequestId = { Uuid.random().toString() },
        ),
        scope = scope,
        openOnStart = localAuthUrl == null,
    )
    val auth = localAuthUrl?.let { url ->
        val api = HttpAuthApi(platformAuthHttpClient(), url)
        AuthController(
            api = api,
            sessions = SessionRepository(api, secureSessionStore, { Uuid.random().toString() }),
            drafts = draft,
            scope = scope,
            locale = if (locale == "bg") "bg" else "en",
            installationId = installationId,
        )
    }
    return AppController(draft, auth)
}

@Composable
fun App(controller: AppController, mapMode: MapPreviewMode = MapPreviewMode.Demo) {
    val accountAction: (@Composable () -> Unit)? = controller.auth?.let { auth ->
        { AuthAction(auth) }
    }
    DraftScreen(
        controller = controller.draft,
        mapMode = mapMode,
        accountAction = accountAction,
    )
}
