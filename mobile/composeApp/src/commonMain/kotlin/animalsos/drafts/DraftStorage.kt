package animalsos.drafts

enum class DraftSlot { Primary, OfflineGuest, Archive }

interface DraftStorage {
    suspend fun read(slot: DraftSlot = DraftSlot.Primary): Draft?
    suspend fun write(draft: Draft, slot: DraftSlot = DraftSlot.Primary)
    suspend fun delete(slot: DraftSlot = DraftSlot.Primary)

    // One read-only copy. Neither the active nor the archived command may be overwritten.
    suspend fun archiveConflict(requestId: String, ownerId: String, archivedAt: Long): Boolean
    suspend fun deleteArchive(requestId: String, ownerId: String): Boolean

    // Move exactly this guest draft, only if the primary slot is still vacant.
    suspend fun attachGuest(requestId: String, ownerId: String): Boolean
}
