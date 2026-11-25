package animalsos

import androidx.compose.ui.window.ComposeUIViewController
import animalsos.auth.IosSecureSessionAccess
import animalsos.auth.IosSecureSessionStore
import animalsos.auth.SecureSessionStore
import animalsos.auth.installationId
import animalsos.drafts.data.createDraftStorage
import animalsos.map.MapPreviewMode
import platform.Foundation.NSLocale
import platform.Foundation.preferredLanguages
import platform.UIKit.UIViewController

private var appController: AppController? = null

fun createIosSecureSessionStore(access: IosSecureSessionAccess): SecureSessionStore =
    IosSecureSessionStore(access)

fun appDidEnterForeground() {
    appController?.onForeground()
}

fun setChatForeground(active: Boolean) {
    appController?.setChatForeground(active)
}

fun MainViewController(
    mapFailure: Boolean,
    localAuth: Boolean,
    secureSessionAccess: IosSecureSessionAccess,
): UIViewController {
    val controller = appController ?: createAppController(
        draftStorage = createDraftStorage(),
        secureSessionStore = createIosSecureSessionStore(secureSessionAccess),
        localAuthUrl = "http://localhost:18080".takeIf { localAuth },
        locale = NSLocale.preferredLanguages.firstOrNull()?.toString()?.substringBefore('-').orEmpty(),
        installationId = ::installationId,
    ).also { appController = it }
    return ComposeUIViewController {
        App(
            controller = controller,
            mapMode = if (mapFailure) MapPreviewMode.StyleFailure else MapPreviewMode.Demo,
        )
    }
}
