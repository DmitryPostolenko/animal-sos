package animalsos.drafts

interface DraftStorage {
    suspend fun read(): Draft?
    suspend fun write(draft: Draft)
    suspend fun delete()
}
