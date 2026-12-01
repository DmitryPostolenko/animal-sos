package animalsos.drafts.data

import animalsos.drafts.Draft
import animalsos.drafts.DraftAnimal
import animalsos.drafts.DraftObservation
import animalsos.drafts.DraftSituation
import animalsos.drafts.DraftState
import animalsos.drafts.DraftStorage
import animalsos.drafts.DraftUrgency
import animalsos.report.LocationSelection
import animalsos.report.LocationSource
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.IO
import kotlinx.coroutines.withContext

internal class RoomDraftStorage(openDatabase: () -> DraftDatabase) : DraftStorage {
    private val database by lazy(openDatabase)
    private val dao by lazy { database.drafts() }
    internal val publicCaseCache by lazy { RoomPublicCaseCache { database } }
    internal val inboxPreviewCache by lazy { RoomInboxPreviewCache { database } }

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

    override suspend fun delete() = withContext(Dispatchers.IO) {
        dao.delete()
    }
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
