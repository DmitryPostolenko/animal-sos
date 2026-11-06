package animalsos.drafts.data

import animalsos.drafts.Draft
import animalsos.drafts.DraftState
import animalsos.drafts.DraftStorage
import animalsos.report.LocationSelection
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.IO
import kotlinx.coroutines.withContext

internal class RoomDraftStorage(openDatabase: () -> DraftDatabase) : DraftStorage {
    private val dao by lazy { openDatabase().drafts() }

    override suspend fun read(): Draft? = withContext(Dispatchers.IO) {
        dao.read()?.toDraft()
    }

    override suspend fun write(draft: Draft) = withContext(Dispatchers.IO) {
        dao.write(
            DraftEntity(
                clientRequestId = draft.clientRequestId,
                ownerId = draft.ownerId,
                latitudeText = draft.location.latitudeText,
                longitudeText = draft.location.longitudeText,
                pointConfirmed = draft.location.isConfirmed,
                description = draft.description,
                observedAtEpochMillis = draft.observedAtEpochMillis,
                lastActivityEpochMillis = draft.lastActivityEpochMillis,
                state = draft.state.name,
                requiresReview = draft.requiresReview,
            ),
        )
    }

    override suspend fun delete() = withContext(Dispatchers.IO) {
        dao.delete()
    }
}

private fun DraftEntity.toDraft(): Draft {
    val selection = LocationSelection(latitudeText = latitudeText, longitudeText = longitudeText)
    return Draft(
        clientRequestId = clientRequestId,
        ownerId = ownerId,
        location = selection.copy(confirmedPoint = selection.point.takeIf { pointConfirmed }),
        description = description,
        observedAtEpochMillis = observedAtEpochMillis,
        lastActivityEpochMillis = lastActivityEpochMillis,
        state = DraftState.valueOf(state),
        requiresReview = requiresReview,
    )
}
