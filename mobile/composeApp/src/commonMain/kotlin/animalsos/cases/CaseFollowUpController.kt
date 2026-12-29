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
import kotlinx.coroutines.delay
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.launch
import kotlin.time.Clock
import kotlin.time.Duration
import kotlin.time.Duration.Companion.hours
import kotlin.time.Duration.Companion.minutes
import kotlin.time.Duration.Companion.seconds
import kotlin.time.TimeSource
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

internal enum class CaseWriteStatus { Idle, Sending, Waiting, Retry, Unconfirmed, Rejected }

internal data class CaseFollowUp(
    val following: Boolean? = null,
    val observationReceiptKey: String? = null,
    val status: CaseWriteStatus = CaseWriteStatus.Idle,
) {
    val working: Boolean get() = status == CaseWriteStatus.Sending || status == CaseWriteStatus.Waiting
    val canRetry: Boolean get() = status == CaseWriteStatus.Retry
}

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
    private val now: () -> Instant = { Clock.System.now() },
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
        val window = ObservationWindow(now)
        val command = CaseWrite(following = true, observationKey = key, maySend = window::open) {
            api.addObservation(caseId, ownerId, key, observation, window::open)
        }
        execute(ownerId, caseId, command, retry = false)
    }

    fun retry(ownerId: String, caseId: String, query: DuplicateQuery? = null) {
        if (!canWrite(ownerId, caseId, query) || session.value.cases[caseId]?.canRetry != true) return
        val command = writes[caseId] ?: return
        if (!command.maySend()) {
            val previous = session.value.cases.getValue(caseId)
            setCase(caseId, previous.copy(status = CaseWriteStatus.Unconfirmed))
            return
        }
        execute(ownerId, caseId, command, retry = true)
    }

    fun acknowledgeUnknownOutcome(ownerId: String, caseId: String, query: DuplicateQuery?) {
        if (!canWrite(ownerId, caseId, query)) return
        val current = session.value.cases[caseId] ?: return
        if (current.status != CaseWriteStatus.Unconfirmed) return
        writes.remove(caseId)
        setCase(caseId, current.copy(status = CaseWriteStatus.Idle))
    }

    private fun execute(ownerId: String, caseId: String, command: CaseWrite, retry: Boolean) {
        val previous = session.value.cases[caseId] ?: CaseFollowUp()
        // A receipt for an earlier observation must not confirm the one being sent.
        val sending = previous.copy(
            observationReceiptKey = previous.observationReceiptKey.takeIf { command.observationKey == null },
            status = CaseWriteStatus.Sending,
        )
        writes[caseId] = command
        setCase(caseId, sending)
        val job = scope.launch {
            val result = try {
                command.send()
                previous.copy(
                    // A replay can confirm the original write after another client has unfollowed.
                    following = command.following.takeUnless { retry && command.following },
                    observationReceiptKey = command.observationKey ?: previous.observationReceiptKey,
                    status = CaseWriteStatus.Idle,
                )
            } catch (cancelled: CancellationException) {
                throw cancelled
            } catch (_: ObservationReceiptExpired) {
                sending.copy(following = null, status = CaseWriteStatus.Unconfirmed)
            } catch (error: Exception) {
                val failure = error as? AuthApiError
                if (failure?.definitiveRejection() == true) {
                    sending.copy(status = CaseWriteStatus.Rejected)
                } else {
                    val pending = sending.copy(following = null, status = CaseWriteStatus.Retry)
                    val waitSeconds = failure?.retryAfterSeconds ?: (error as? CaseSessionFailure)?.retryAfterSeconds
                        ?: if (failure?.status == 409) 1L else 0L
                    if (waitSeconds > 0) {
                        currentCoroutineContext().ensureActive()
                        if (ownerId != owner.value.id || writes[caseId] !== command) return@launch
                        setCase(caseId, pending.copy(status = CaseWriteStatus.Waiting))
                        // Only enable manual retry. Never resend from the timer.
                        delay(waitSeconds.seconds)
                    }
                    pending
                }
            }
            currentCoroutineContext().ensureActive()
            if (ownerId == owner.value.id && writes[caseId] === command) {
                if (!result.canRetry && result.status != CaseWriteStatus.Unconfirmed) writes.remove(caseId)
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
        val maySend: () -> Boolean = { true },
        val send: suspend () -> Unit,
    )

    private class ObservationWindow(private val now: () -> Instant) {
        private val started = now()
        private val elapsed = TimeSource.Monotonic.markNow()

        // Observation receipts expire after 24 hours. Reserve a minute for
        // transport and refuse replay on rollback of the device clock.
        fun open(): Boolean {
            val window = 24.hours - 1.minutes
            val age = now() - started
            return age >= Duration.ZERO && age < window && elapsed.elapsedNow() < window
        }
    }

    private class Actor(val id: String?)
}

internal const val ObservationNoteLimit = 2000

private fun AuthApiError.definitiveRejection(): Boolean = when (status) {
    400, 403, 404, 422 -> true
    // An in-flight duplicate or unreadable conflict can still leave the original write committed.
    409 -> code == "IDEMPOTENCY_KEY_REUSED" || code == "TRANSITION_NOT_ALLOWED"
    else -> false
}
