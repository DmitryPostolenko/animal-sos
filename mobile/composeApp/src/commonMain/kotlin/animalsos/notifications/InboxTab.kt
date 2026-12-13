package animalsos.notifications

import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.saveable.Saver
import androidx.compose.runtime.saveable.rememberSaveable
import animalsos.AppController
import animalsos.cases.CaseBrowserController
import animalsos.cases.OwnerCaseScreen
import animalsos.navigation.RouteBackHandler
import animalsos.responder.InboxAssignmentCaseScreen

private class InboxRoute(val restoredId: String? = null) {
    var detachedId: String? = null
}

@Composable
internal fun InboxTab(controller: AppController, cases: CaseBrowserController, ownerId: String, onBack: () -> Unit) {
    val inbox = checkNotNull(controller.inbox)
    val state by inbox.state.collectAsState()
    // Read the live route at save time, including a lookup interrupted by recreation.
    val route = rememberSaveable(inbox, ownerId, saver = Saver<InboxRoute, String>(
        save = { it.detachedId ?: inbox.savedNotificationId(ownerId) },
        restore = { InboxRoute(it) },
    )) { InboxRoute() }
    DisposableEffect(inbox, ownerId) {
        if (controller.pushLinks.pending.value == null) inbox.show(ownerId, route.restoredId)
        onDispose {
            // A parent may save this tab after disposal when covering it with Help.
            route.detachedId = inbox.savedNotificationId(ownerId)
            inbox.hide(ownerId)
        }
    }
    val visibleState = state.takeIf { it.ownerId == ownerId } ?: InboxState()
    val openedCase = visibleState.openedCase
    val back: () -> Unit = {
        val current = inbox.state.value
        if (current.caseNotificationId == null) {
            if (!current.markingRead) onBack()
        } else {
            val detail = controller.assignments?.state?.value?.detail?.takeIf {
                current.openedCase?.route == InboxCaseRoute.Responder && it.caseId == current.openedCase.id
            }
            if (detail?.working != true && detail?.recovering != true) inbox.closeCase(ownerId)
        }
    }
    RouteBackHandler(onBack = back)
    when (openedCase?.route) {
        InboxCaseRoute.Reporter -> OwnerCaseScreen(
            cases, ownerId, openedCase.id, onBack = back,
            chat = controller.chat, blocks = controller.blocks,
        )
        InboxCaseRoute.Responder -> InboxAssignmentCaseScreen(
            checkNotNull(controller.assignments), ownerId, openedCase.id, openedCase.allowEligible,
            chat = controller.chat, blocks = controller.blocks, onBack = back,
        )
        null -> InboxScreen(inbox, ownerId, visibleState, controller.devicePush, cases, back)
    }
}
