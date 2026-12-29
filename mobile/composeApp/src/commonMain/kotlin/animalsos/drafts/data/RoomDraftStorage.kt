package animalsos.drafts.data

import animalsos.drafts.Draft
import animalsos.drafts.DraftAnimal
import animalsos.drafts.DraftObservation
import animalsos.drafts.DraftSituation
import animalsos.drafts.DraftSlot
import animalsos.drafts.DraftState
import animalsos.drafts.DraftStorage
import animalsos.drafts.DraftUrgency
import animalsos.report.LocationSelection
import animalsos.report.LocationSource
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.IO
import kotlinx.coroutines.withContext

internal class RoomDraftStorage(openDatabase: () -> DraftDatabase) : DraftStorage {
    private val dao by lazy { openDatabase().drafts() }

    override suspend fun read(slot: DraftSlot): Draft? = withContext(Dispatchers.IO) {
        dao.read(slot.key)?.toDraft()
    }

    override suspend fun write(draft: Draft, slot: DraftSlot) = withContext(Dispatchers.IO) {
        require(slot == DraftSlot.Primary ||
            (slot == DraftSlot.OfflineGuest && draft.ownerId == null && draft.state == DraftState.Draft))
        dao.write(
            DraftEntity(
                slot = slot.key,
                clientRequestId = draft.clientRequestId,
                ownerId = draft.ownerId,
                latitudeText = draft.location.latitudeText,
                longitudeText = draft.location.longitudeText,
                pointConfirmed = draft.location.isConfirmed,
                description = draft.description,
                observedAtEpochMillis = draft.observedAtEpochMillis,
                observationIsDefault = draft.observationIsDefault,
                lastActivityEpochMillis = draft.lastActivityEpochMillis,
                state = draft.state.name,
                requiresReview = draft.requiresReview,
                animalType = draft.animalType.wire,
                situation = draft.situation.wire,
                urgency = draft.urgency.wire,
                observations = draft.observations.map { it.wire }.sorted().joinToString(","),
                privateLandmark = draft.privateLandmark,
                reporterIsNearby = draft.reporterIsNearby,
                ugcRulesVersion = draft.ugcRulesVersion,
                locationSource = draft.location.source.wire,
                locationAccuracyMeters = draft.location.accuracyMeters,
            ),
        )
    }

    override suspend fun delete(slot: DraftSlot) = withContext(Dispatchers.IO) {
        dao.delete(slot.key)
    }

    override suspend fun archiveConflict(requestId: String, ownerId: String, archivedAt: Long): Boolean =
        withContext(Dispatchers.IO) { dao.archiveConflict(requestId, ownerId, archivedAt) == 1 }

    override suspend fun deleteArchive(requestId: String, ownerId: String): Boolean =
        withContext(Dispatchers.IO) { dao.deleteArchive(requestId, ownerId) == 1 }

    override suspend fun attachGuest(requestId: String, ownerId: String): Boolean = withContext(Dispatchers.IO) {
        dao.attachGuest(requestId, ownerId) == 1
    }
}

private val DraftSlot.key: Int
    get() = when (this) {
        DraftSlot.Primary -> ActiveDraftSlot
        DraftSlot.OfflineGuest -> OfflineGuestSlot
        DraftSlot.Archive -> ArchivedDraftSlot
    }

private fun DraftEntity.toDraft(): Draft {
    val selection = LocationSelection(
        latitudeText = latitudeText,
        longitudeText = longitudeText,
        source = LocationSource.entries.first { it.wire == locationSource },
        accuracyMeters = locationAccuracyMeters,
    )
    return Draft(
        clientRequestId = clientRequestId,
        ownerId = ownerId,
        location = selection.copy(confirmedPoint = selection.point.takeIf { pointConfirmed }),
        description = description,
        observedAtEpochMillis = observedAtEpochMillis,
        observationIsDefault = observationIsDefault,
        lastActivityEpochMillis = lastActivityEpochMillis,
        state = DraftState.valueOf(state),
        requiresReview = requiresReview,
        animalType = DraftAnimal.entries.first { it.wire == animalType },
        situation = DraftSituation.entries.first { it.wire == situation },
        urgency = DraftUrgency.entries.first { it.wire == urgency },
        observations = if (observations.isEmpty()) {
            emptySet()
        } else {
            observations.split(",").map { value -> DraftObservation.entries.first { it.wire == value } }.toSet()
        },
        privateLandmark = privateLandmark,
        reporterIsNearby = reporterIsNearby,
        ugcRulesVersion = ugcRulesVersion,
    )
}
