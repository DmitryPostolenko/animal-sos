package animalsos

import androidx.compose.ui.window.ComposeUIViewController
import animalsos.drafts.data.createDraftStorage
import animalsos.map.MapPreviewMode
import platform.UIKit.UIViewController

private val draftController by lazy { createAppController(createDraftStorage()) }

fun appDidEnterForeground() {
    draftController.onForeground()
}

fun MainViewController(mapFailure: Boolean = false): UIViewController {
    val controller = draftController
    return ComposeUIViewController {
        App(
            controller = controller,
            mapMode = if (mapFailure) MapPreviewMode.StyleFailure else MapPreviewMode.Demo,
        )
    }
}
