package animalsos

import androidx.compose.ui.window.ComposeUIViewController
import animalsos.auth.IosSecureSessionAccess
import animalsos.auth.IosSecureSessionStore
import animalsos.auth.SecureSessionStore
import animalsos.auth.installationId
import animalsos.drafts.data.createRoomAppStorage
import animalsos.map.MapPreviewMode
import animalsos.media.PhotoPicker
import animalsos.push.PushRegistration
import platform.Foundation.NSLocale
import platform.Foundation.preferredLanguages
import platform.UIKit.UIViewController

private var appController: AppController? = null
private var launchNotification: String? = null

fun createIosSecureSessionStore(access: IosSecureSessionAccess): SecureSessionStore =
    IosSecureSessionStore(access)

fun appDidEnterForeground() {
    appController?.onForeground()
}

fun pushTokenChanged() { appController?.pushTokenChanged() }
fun pushReceived(notificationId: String) { appController?.pushReceived(notificationId) }
fun pushTapped(notificationId: String) {
    val controller = appController
    if (controller == null) launchNotification = notificationId else controller.pushTapped(notificationId)
}

fun setChatForeground(active: Boolean) {
    appController?.setChatForeground(active)
}

fun MainViewController(
    mapFailure: Boolean,
    localAuth: Boolean,
    secureSessionAccess: IosSecureSessionAccess,
    pushRegistration: PushRegistration,
    photoPicker: PhotoPicker,
    messageDraftAccess: IosSecureSessionAccess,
): UIViewController {
    val controller = appController ?: createRoomAppStorage().let { storage ->
        createAppController(
            draftStorage = storage.draftStorage,
            publicCaseCache = storage.publicCaseCache,
            inboxPreviewCache = storage.inboxPreviewCache,
            secureSessionStore = createIosSecureSessionStore(secureSessionAccess),
            backendOrigin = "http://localhost:18080".takeIf { localAuth },
            locale = NSLocale.preferredLanguages.firstOrNull()?.toString()?.substringBefore('-').orEmpty(),
            installationId = ::installationId,
            platform = "ios",
            pushRegistration = pushRegistration,
            photoPicker = photoPicker,
            messageDraftStorage = if (localAuth) createIosSecureSessionStore(messageDraftAccess) else null,
        )
    }.also { appController = it }
    launchNotification?.let(controller::pushTapped)
    launchNotification = null
    return ComposeUIViewController {
        App(
            controller = controller,
            mapMode = if (mapFailure) MapPreviewMode.StyleFailure else MapPreviewMode.Demo,
        )
    }
}
