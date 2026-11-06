package animalsos

import androidx.compose.runtime.Composable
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
fun createAppController(draftStorage: DraftStorage): DraftController = DraftController(
    DraftRepository(
        storage = draftStorage,
        nowEpochMillis = { Clock.System.now().toEpochMilliseconds() },
        newRequestId = { Uuid.random().toString() },
    ),
    CoroutineScope(SupervisorJob() + Dispatchers.Main.immediate),
)

@Composable
fun App(controller: DraftController, mapMode: MapPreviewMode = MapPreviewMode.Demo) {
    DraftScreen(controller = controller, mapMode = mapMode)
}
