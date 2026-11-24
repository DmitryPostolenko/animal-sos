package animalsos.drafts

import animalsos.report.LocationSelection
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock

class DraftRepository(
    private val storage: DraftStorage,
    private val nowEpochMillis: () -> Long,
    private val newRequestId: () -> String,
) {
    private val mutex = Mutex()
    private var activeIdentity: Pair<String, String?>? = null

    suspend fun open(ownerId: String? = null): Draft = mutex.withLock {
        activeIdentity = null
        val now = nowEpochMillis()
        val stored = storage.read()
        val draft = if (stored == null || stored.shouldPurge(ownerId, now)) {
            if (stored != null) storage.delete()
            Draft(
                clientRequestId = newRequestId(),
                ownerId = ownerId,
                location = LocationSelection(),
                description = "",
                observedAtEpochMillis = now,
                lastActivityEpochMillis = now,
            )
        } else {
            stored.copy(
                ownerId = ownerId,
                location = if (stored.ownerId == ownerId) {
                    stored.location
                } else {
                    stored.location.copy(confirmedPoint = null)
                },
                state = if (stored.state == DraftState.Submitting) DraftState.RetryNeeded else stored.state,
                requiresReview = if (stored.state == DraftState.Draft || stored.ugcRulesVersion == null) {
                    true
                } else {
                    stored.requiresReview
                },
            ).withoutLocationError()
        }
        if (draft != stored) storage.write(draft)
        activeIdentity = draft.clientRequestId to draft.ownerId
        draft
    }

    fun markEdited(draft: Draft): Draft = draft.copy(lastActivityEpochMillis = nowEpochMillis())

    fun isExpired(draft: Draft): Boolean = draft.isExpiredAt(nowEpochMillis())

    fun isObservationInFuture(observedAtEpochMillis: Long): Boolean {
        val now = nowEpochMillis().coerceAtMost(Long.MAX_VALUE - OBSERVATION_LEEWAY_MILLIS)
        return observedAtEpochMillis > now + OBSERVATION_LEEWAY_MILLIS
    }

    suspend fun save(draft: Draft): Draft = mutex.withLock {
        check(activeIdentity == (draft.clientRequestId to draft.ownerId)) { "Draft is no longer active" }
        val stored = draft.withoutLocationError()
        storage.write(stored)
        stored
    }

    suspend fun delete() = mutex.withLock {
        storage.delete()
        activeIdentity = null
    }

    private fun Draft.shouldPurge(ownerId: String?, now: Long): Boolean =
        isExpiredAt(now) || (this.ownerId != null && this.ownerId != ownerId)

    private fun Draft.isExpiredAt(now: Long): Boolean =
        now >= Long.MIN_VALUE + RETENTION_MILLIS && lastActivityEpochMillis <= now - RETENTION_MILLIS

    private companion object {
        const val RETENTION_MILLIS = 30 * 24 * 60 * 60 * 1000L
        const val OBSERVATION_LEEWAY_MILLIS = 5 * 60 * 1000L
    }
}
