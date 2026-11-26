package animalsos.cache

import animalsos.notifications.InboxEntry
import kotlin.time.Duration.Companion.minutes
import kotlin.time.Instant

internal val InboxCacheTtl = 15.minutes

internal data class CachedInbox(val items: List<InboxEntry>, val storedAt: Instant)

internal interface InboxPreviewCache {
    suspend fun read(ownerId: String): CachedInbox?
    suspend fun write(ownerId: String, items: List<InboxEntry>, storedAt: Instant)
    suspend fun clear(ownerId: String)
}
