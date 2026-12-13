package animalsos

import animalsos.auth.AuthStage
import animalsos.auth.AuthUiState
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.launch

internal class SessionCoordinator(
    private val authState: StateFlow<AuthUiState>,
    private val invalidatedOwners: Flow<String>,
    private val onSessionEnded: (String) -> Unit,
    private val updatePush: (String?) -> Unit,
    private val changeDraftOwner: (String?) -> Unit,
    private val clearPushLinks: () -> Unit,
    private val invalidateChat: () -> Unit,
    private val invalidatePhotos: () -> Unit,
    private val sessionListeners: List<(String?) -> Unit>,
) {
    fun start(scope: CoroutineScope) {
        // Keep pending links and stored drafts until restoration has a definite outcome.
        scope.launch {
            authState.map { it.stage to it.profile?.id }.distinctUntilChanged().collect { (stage, id) ->
                if (stage == AuthStage.Starting || stage == AuthStage.RestoreUnavailable) return@collect
                val owner = id.takeIf { stage == AuthStage.SignedIn }
                updatePush(owner)
                changeDraftOwner(owner)
                if (owner == null) clearPushLinks()
            }
        }
        // AuthController checks the previous owner against the live account before signing out.
        scope.launch { invalidatedOwners.collect { onSessionEnded(it) } }

        // Private state has no owner during restoration, even if the profile is still present.
        scope.launch {
            authState.map { state -> state.profile?.id.takeIf { state.stage == AuthStage.SignedIn } }
                .distinctUntilChanged().collect { owner ->
                    invalidateChat()
                    invalidatePhotos()
                    sessionListeners.forEach { it(owner) }
                }
        }
    }
}
