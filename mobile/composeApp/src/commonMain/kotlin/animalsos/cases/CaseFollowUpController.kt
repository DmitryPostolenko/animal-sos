package animalsos.cases

import animalsos.auth.AuthApiError
import animalsos.drafts.Draft
import animalsos.drafts.DraftAnimal
import animalsos.drafts.DraftState
import animalsos.location.GeoPoint
import animalsos.report.DraftUiState
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.launch
import kotlin.time.Instant
import kotlin.uuid.Uuid

internal data class DuplicateQuery(
    val ownerId: String,
    val draftId: String,
    val animal: DraftAnimal,
    val confirmedPoint: GeoPoint,
) {
    override fun toString(): String = "DuplicateQuery"

    companion object {
        fun from(ownerId: String?, draft: Draft?): DuplicateQuery? {
            val current = draft?.takeIf {
                ownerId != null && it.ownerId == ownerId && it.state == DraftState.Draft && it.location.isConfirmed
            } ?: return null
            return DuplicateQuery(
                requireNotNull(ownerId), current.clientRequestId, current.animalType,
                requireNotNull(current.location.confirmedPoint),
            )
        }
    }
}

internal data class DuplicateSuggestions(
    val query: DuplicateQuery,
    val page: CaseBrowserPage<CaseSummary>,
)

internal data class CaseFollowUp(
    val following: Boolean? = null,
    val observationReceiptKey: String? = null,
    val working: Boolean = false,
    val failed: Boolean = false,
    val canRetry: Boolean = false,
)

internal data class CaseFollowUpSession(
    val ownerId: String? = null,
    val revision: Long = 0,
    val cases: Map<String, CaseFollowUp> = emptyMap(),
)

// Actions and results run on the same UI dispatcher as scope.
internal class CaseFollowUpController(
    private val api: CaseApi,
    private val drafts: StateFlow<DraftUiState>,
    private val scope: CoroutineScope,
    private val newKey: () -> String = { Uuid.random().toString() },
) {
    private val mutableSession = MutableStateFlow(CaseFollowUpSession())
    val session = mutableSession.asStateFlow()
    private val mutableSuggestions = MutableStateFlow<DuplicateSuggestions?>(null)
    val suggestions = mutableSuggestions.asStateFlow()
    private val owner = MutableStateFlow(Actor(null))
    private var duplicateRequest: Job? = null
    private val writes = mutableMapOf<String, CaseWrite>()
    private val writeJobs = mutableMapOf<String, Job>()

    init {
        scope.launch {
            combine(owner, drafts) { actor, draft -> actor to DuplicateQuery.from(actor.id, draft.draft) }
                .distinctUntilChanged().collect { (_, query) ->
                    duplicateRequest?.cancel()
                    mutableSuggestions.value = null
                    if (query != null) loadDuplicates(query)
                }
        }
    }

    fun onSessionChanged(ownerId: String?) {
        if (ownerId == owner.value.id) return
        duplicateRequest?.cancel()
        mutableSuggestions.value = null
        writeJobs.values.forEach { it.cancel() }
        writeJobs.clear()
        writes.clear()
        mutableSession.value = CaseFollowUpSession(ownerId, revision = session.value.revision + 1)
        owner.value = Actor(ownerId)
    }

    fun loadDuplicates(query: DuplicateQuery, append: Boolean = false) {
        if (query != currentQuery()) return
        val current = suggestions.value?.takeIf { it.query == query }?.page ?: CaseBrowserPage()
        if (current.loading) return
        val cursor = if (append) current.nextCursor ?: return else null
        val previous = if (append) current else CaseBrowserPage()
        mutableSuggestions.value = DuplicateSuggestions(query, previous.copy(loading = true, failed = false))
        duplicateRequest = scope.launch {
            val next = try {
                val result = api.possibleDuplicates(query.animal, query.confirmedPoint, cursor)
                CaseBrowserPage(
                    items = (previous.items + result.items).distinctBy { it.id },
                    nextCursor = result.nextCursor,
                    loaded = true,
                )
            } catch (cancelled: CancellationException) {
                throw cancelled
            } catch (_: Exception) {
                previous.copy(failed = true)
            }
            currentCoroutineContext().ensureActive()
            if (query == currentQuery()) mutableSuggestions.value = DuplicateSuggestions(query, next)
        }
    }

    fun setFollow(ownerId: String, caseId: String, following: Boolean, query: DuplicateQuery? = null) {
        if (!canWrite(ownerId, caseId, query) || caseId in writes) return
        val key = if (following) newKey() else null
        val command = CaseWrite(following) { api.setFollow(caseId, ownerId, following, key) }
        execute(ownerId, caseId, command, retry = false)
    }

    fun addObservation(
        ownerId: String,
        caseId: String,
        note: String,
        observedAt: Instant,
        query: DuplicateQuery? = null,
    ) {
        if (!canWrite(ownerId, caseId, query) || caseId in writes) return
        val normalized = note.trim()
        if (normalized.isEmpty() || normalized.length > ObservationNoteLimit) return
        val observation = CaseObservation(observedAt, normalized)
        val key = newKey()
        val command = CaseWrite(following = true, observationKey = key) {
            api.addObservation(caseId, ownerId, key, observation)
        }
        execute(ownerId, caseId, command, retry = false)
    }

    fun retry(ownerId: String, caseId: String, query: DuplicateQuery? = null) {
        if (!canWrite(ownerId, caseId, query) || session.value.cases[caseId]?.canRetry != true) return
        val command = writes[caseId] ?: return
        execute(ownerId, caseId, command, retry = true)
    }

    private fun execute(ownerId: String, caseId: String, command: CaseWrite, retry: Boolean) {
        val previous = session.value.cases[caseId] ?: CaseFollowUp()
        writes[caseId] = command
        setCase(caseId, previous.copy(working = true, failed = false, canRetry = false))
        val job = scope.launch {
            val result = try {
                command.send()
                previous.copy(
                    // A replay can confirm the original write after another client has unfollowed.
                    following = command.following.takeUnless { retry && command.following },
                    observationReceiptKey = command.observationKey ?: previous.observationReceiptKey,
                    working = false,
                    failed = false,
                    canRetry = false,
                )
            } catch (cancelled: CancellationException) {
                throw cancelled
            } catch (error: Exception) {
                val rejected = error is AuthApiError && error.status in definitiveWriteRejections
                previous.copy(
                    following = previous.following.takeIf { rejected },
                    working = false,
                    failed = true,
                    canRetry = !rejected,
                )
            }
            currentCoroutineContext().ensureActive()
            if (ownerId == owner.value.id && writes[caseId] === command) {
                if (!result.canRetry) writes.remove(caseId)
                writeJobs.remove(caseId)
                setCase(caseId, result)
            }
        }
        if (job.isActive) writeJobs[caseId] = job
    }

    private fun currentQuery(): DuplicateQuery? = DuplicateQuery.from(owner.value.id, drafts.value.draft)

    private fun canWrite(ownerId: String, caseId: String, query: DuplicateQuery?): Boolean {
        if (ownerId != owner.value.id) return false
        if (query == null) return true
        val matching = suggestions.value?.takeIf { it.query == query && query == currentQuery() }
        return matching?.page?.items?.any { it.id == caseId } == true
    }

    private fun setCase(caseId: String, state: CaseFollowUp) {
        val current = mutableSession.value
        mutableSession.value = current.copy(cases = current.cases + (caseId to state))
    }

    private class CaseWrite(
        val following: Boolean,
        val observationKey: String? = null,
        val send: suspend () -> Unit,
    )

    private class Actor(val id: String?)
}

internal const val ObservationNoteLimit = 2000

private val definitiveWriteRejections = setOf(400, 403, 404, 409, 422)
