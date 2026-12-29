package animalsos.drafts

import animalsos.report.LocationSelection
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock

internal enum class DraftTarget { Primary, OfflineGuest, Unverified }

internal enum class DraftChoice { OpenGuest, OpenPrimary, AttachGuest }

internal data class DraftSelection(
    val draft: Draft,
    val slot: DraftSlot,
    val choice: DraftChoice?,
    val newGuest: Boolean,
    val archive: Draft? = null,
)

class DraftRepository(
    private val storage: DraftStorage,
    private val nowEpochMillis: () -> Long,
    private val newRequestId: () -> String,
) {
    private val mutex = Mutex()
    private data class Active(val requestId: String, val ownerId: String?, val slot: DraftSlot)

    private var active: Active? = null

    suspend fun open(ownerId: String? = null): Draft = openEditor(ownerId, DraftTarget.Primary).draft

    internal suspend fun openEditor(ownerId: String?, target: DraftTarget): DraftSelection = mutex.withLock {
        active = null
        val now = nowEpochMillis()
        // An unknown owner is not a signed-out owner. Never touch the primary row in this branch.
        val primary = if (target == DraftTarget.Unverified) {
            check(ownerId == null)
            null
        } else {
            readPrimary(ownerId, now)
        }
        val guest = storage.read(DraftSlot.OfflineGuest)?.let {
            check(it.ownerId == null && it.state == DraftState.Draft)
            if (!it.isExpiredAt(now)) it else {
                storage.delete(DraftSlot.OfflineGuest)
                null
            }
        }
        if (target == DraftTarget.Unverified) {
            return@withLock activate(guest, null, DraftSlot.OfflineGuest, null, now)
        }

        val archive = readArchive(ownerId, now)
        val selection = if (guest != null && (primary == null || target == DraftTarget.OfflineGuest)) {
            val choice = when {
                primary != null -> DraftChoice.OpenPrimary
                ownerId != null -> DraftChoice.AttachGuest
                else -> null
            }
            activate(guest, null, DraftSlot.OfflineGuest, choice, now)
        } else {
            activate(primary, ownerId, DraftSlot.Primary, DraftChoice.OpenGuest.takeIf { guest != null }, now)
        }
        selection.copy(archive = archive)
    }

    private suspend fun readPrimary(ownerId: String?, now: Long): Draft? {
        val primary = storage.read(DraftSlot.Primary) ?: return null
        if (!primary.shouldPurge(ownerId, now)) return primary
        storage.delete(DraftSlot.Primary)
        return null
    }

    private suspend fun readArchive(ownerId: String?, now: Long): Draft? {
        val archive = storage.read(DraftSlot.Archive) ?: return null
        if (ownerId != null && archive.ownerId == ownerId && archive.state == DraftState.Conflict &&
            !archive.isExpiredAt(now)
        ) return archive
        storage.delete(DraftSlot.Archive)
        return null
    }

    internal suspend fun archiveConflict(requestId: String, ownerId: String) = mutex.withLock {
        check(active == Active(requestId, ownerId, DraftSlot.Primary))
        val now = nowEpochMillis()
        val conflict = checkNotNull(storage.read(DraftSlot.Primary))
        check(conflict.state == DraftState.Conflict && conflict.clientRequestId == requestId &&
            conflict.ownerId == ownerId && !conflict.isExpiredAt(now))
        currentCoroutineContext().ensureActive()
        check(storage.archiveConflict(requestId, ownerId, now))
        active = null
    }

    internal suspend fun deleteArchive(requestId: String, ownerId: String) = mutex.withLock {
        // A prior attempt may have committed before the caller observed its result.
        storage.deleteArchive(requestId, ownerId)
    }

    // Complete confirmed cleanup even if opening the guest editor failed or never ran.
    // The primary slot can contain a guest draft too. Keep it and the separate guest slot intact.
    internal suspend fun purgePreviousOwner(ownerId: String?) = mutex.withLock {
        val now = nowEpochMillis()
        readPrimary(ownerId, now)
        readArchive(ownerId, now)
    }

    private suspend fun activate(
        stored: Draft?,
        ownerId: String?,
        slot: DraftSlot,
        choice: DraftChoice?,
        now: Long,
    ): DraftSelection {
        val draft = if (stored == null) {
            Draft(
                clientRequestId = newRequestId(),
                ownerId = ownerId,
                location = LocationSelection(),
                description = "",
                observedAtEpochMillis = now,
                observationIsDefault = true,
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
                state = when {
                    stored.ownerId != ownerId -> DraftState.Draft
                    stored.state == DraftState.Submitting -> DraftState.RetryNeeded
                    else -> stored.state
                },
                ugcRulesVersion = stored.ugcRulesVersion.takeIf { stored.ownerId == ownerId },
                requiresReview = if (stored.ownerId != ownerId || stored.state == DraftState.Draft || stored.ugcRulesVersion == null) {
                    true
                } else {
                    stored.requiresReview
                },
            ).withoutLocationError()
        }
        // A quick successful restore must not leave an empty guest entry behind.
        val newGuest = slot == DraftSlot.OfflineGuest && stored == null
        if (!newGuest && draft != stored) storage.write(draft, slot)
        active = Active(draft.clientRequestId, draft.ownerId, slot)
        return DraftSelection(draft, slot, choice, newGuest)
    }

    internal suspend fun attachGuest(requestId: String, ownerId: String) = mutex.withLock {
        check(active == Active(requestId, null, DraftSlot.OfflineGuest))
        val guest = storage.read(DraftSlot.OfflineGuest)
        currentCoroutineContext().ensureActive()
        if (guest?.clientRequestId == requestId && !isExpired(guest) && storage.attachGuest(requestId, ownerId)) {
            active = null
        }
    }

    fun markEdited(draft: Draft, reportInput: Boolean = true): Draft {
        val now = nowEpochMillis()
        return if (reportInput && draft.state == DraftState.Draft && draft.observationIsDefault) {
            draft.copy(observedAtEpochMillis = now, observationIsDefault = false, lastActivityEpochMillis = now)
        } else {
            draft.copy(lastActivityEpochMillis = now)
        }
    }

    fun isExpired(draft: Draft): Boolean = draft.isExpiredAt(nowEpochMillis())

    fun isObservationInFuture(observedAtEpochMillis: Long): Boolean {
        val now = nowEpochMillis().coerceAtMost(Long.MAX_VALUE - OBSERVATION_LEEWAY_MILLIS)
        return observedAtEpochMillis > now + OBSERVATION_LEEWAY_MILLIS
    }

    suspend fun save(draft: Draft): Draft = mutex.withLock {
        val current = active
        check(current != null && current.requestId == draft.clientRequestId && current.ownerId == draft.ownerId) {
            "Draft is no longer active"
        }
        val stored = draft.withoutLocationError()
        storage.write(stored, current.slot)
        stored
    }

    suspend fun delete(slot: DraftSlot = DraftSlot.Primary) = mutex.withLock {
        storage.delete(slot)
        if (active?.slot == slot) active = null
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
