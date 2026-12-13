package animalsos.drafts.data

import animalsos.cache.InboxPreviewCache
import animalsos.cache.PublicCaseCache
import animalsos.drafts.DraftStorage

internal class RoomAppStorage(openDatabase: () -> DraftDatabase) {
    private val database = lazy(openDatabase)

    val draftStorage: DraftStorage = RoomDraftStorage { database.value }
    val publicCaseCache: PublicCaseCache = RoomPublicCaseCache { database.value }
    val inboxPreviewCache: InboxPreviewCache = RoomInboxPreviewCache { database.value }

    fun close() {
        if (database.isInitialized()) database.value.close()
    }
}
