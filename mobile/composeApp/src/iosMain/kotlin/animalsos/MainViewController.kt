package animalsos

import androidx.compose.ui.window.ComposeUIViewController
import animalsos.map.MapPreviewMode
import platform.UIKit.UIViewController

fun MainViewController(mapFailure: Boolean = false): UIViewController = ComposeUIViewController {
    App(mapMode = if (mapFailure) MapPreviewMode.StyleFailure else MapPreviewMode.Demo)
}
