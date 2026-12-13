package animalsos

import androidx.compose.foundation.background
import animalsos.auth.AuthController
import animalsos.auth.AuthStage
import animalsos.cases.CaseBlockController
import animalsos.cases.CaseBrowserController
import animalsos.cases.CaseChatSupport
import animalsos.cases.CaseFollowUpController
import animalsos.media.PhotoSupport
import animalsos.moderation.ComplaintController
import animalsos.notifications.InboxController
import animalsos.push.DevicePushController
import animalsos.push.PushLinks
import animalsos.report.DraftController
import animalsos.responder.CaseAssignmentController
import animalsos.responder.ResponderController
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow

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
