package animalsos.cases

import animalsos.auth.AuthApiError
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch

// Reset when a detail is hidden or its projection is being reauthorized.
internal class CaseTimeline(
    private val api: CaseLifecycleApi,
    private val scope: CoroutineScope,
) {
    private val mutablePage = MutableStateFlow(CaseBrowserPage<CaseTimelineEvent>())
    val page = mutablePage.asStateFlow()
    private var job: Job? = null

    fun clear() {
        job?.cancel()
        job = null
        mutablePage.value = CaseBrowserPage()
    }

    fun load(
        caseId: String,
        ownerId: String?,
        privateView: Boolean,
        append: Boolean,
        onUnavailable: (() -> Unit)? = null,
        onGrantChanged: () -> Unit,
    ) {
        val current = page.value
        if (current.loading) return
        val cursor = if (append) current.nextCursor ?: return else null
        val prior = if (append) current else CaseBrowserPage()
        mutablePage.value = prior.copy(loading = true, failed = false)
        job = scope.launch {
            val result = try {
                api.events(caseId, ownerId, cursor)
            } catch (cancelled: CancellationException) {
                throw cancelled
            } catch (error: Exception) {
                currentCoroutineContext().ensureActive()
                val denied = (error as? AuthApiError)?.status.let { it == 401 || it == 403 || it == 404 }
                val cursorRejected = append && (error as? AuthApiError)?.status == 400
                if (denied || cursorRejected) {
                    mutablePage.value = CaseBrowserPage(failed = true)
                    onGrantChanged()
                } else {
                    mutablePage.value = if (privateView) CaseBrowserPage(failed = true) else prior.copy(failed = true)
                    onUnavailable?.invoke()
                }
                return@launch
            }
            currentCoroutineContext().ensureActive()
            if (result.privateView != privateView) {
                mutablePage.value = CaseBrowserPage(failed = true)
                onGrantChanged()
                return@launch
            }
            mutablePage.value = CaseBrowserPage(
                items = (prior.items + result.items).distinctBy { it.id },
                nextCursor = result.nextCursor,
                loaded = true,
            )
        }
    }
}
