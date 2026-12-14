package animalsos.drafts

enum class DraftSlot { Primary, OfflineGuest }

interface DraftStorage {
    suspend fun read(slot: DraftSlot = DraftSlot.Primary): Draft?
    suspend fun write(draft: Draft, slot: DraftSlot = DraftSlot.Primary)
    suspend fun delete(slot: DraftSlot = DraftSlot.Primary)

    // Move exactly this guest draft, only if the primary slot is still vacant.
    suspend fun attachGuest(requestId: String, ownerId: String): Boolean
}
