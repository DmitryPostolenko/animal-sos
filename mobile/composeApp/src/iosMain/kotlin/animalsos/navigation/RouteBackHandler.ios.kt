package animalsos.navigation

import androidx.compose.runtime.Composable

// UIKit uses the on-screen return actions. There is no Android system Back event.
@Composable
internal actual fun RouteBackHandler(enabled: Boolean, onBack: () -> Unit) = Unit
