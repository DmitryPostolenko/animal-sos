package animalsos.navigation

import androidx.compose.runtime.Composable

@Composable
internal expect fun RouteBackHandler(enabled: Boolean = true, onBack: () -> Unit)
