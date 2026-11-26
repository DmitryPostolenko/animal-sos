package animalsos.drafts.data

import androidx.room.ColumnInfo
import androidx.room.Dao
import androidx.room.Entity
import androidx.room.PrimaryKey
import androidx.room.Query
import androidx.room.Upsert
import animalsos.cache.CachedInbox
import animalsos.cache.InboxPreviewCache
import animalsos.cases.primitive
import animalsos.cases.string
import animalsos.notifications.InboxEntry
import animalsos.notifications.NotificationType
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.boolean
import kotlinx.serialization.json.buildJsonArray
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.jsonArray
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.put
import kotlin.time.Instant

@Entity(tableName = "inbox_preview")
internal data class InboxPreview(
    @ColumnInfo(name = "owner_id") val ownerId: String,
    @ColumnInfo(name = "stored_at_epoch_millis") val storedAtEpochMillis: Long,
    val payload: String,
    @PrimaryKey val slot: Int = 1,
)

@Dao
internal interface InboxPreviewDao {
    @Query("SELECT * FROM inbox_preview WHERE slot=1 AND owner_id=:ownerId")
    suspend fun read(ownerId: String): InboxPreview?

    @Upsert
    suspend fun write(preview: InboxPreview)

    @Query("DELETE FROM inbox_preview WHERE slot=1 AND owner_id=:ownerId")
    suspend fun clear(ownerId: String)
}

internal class RoomInboxPreviewCache(openDatabase: () -> DraftDatabase) : InboxPreviewCache {
    private val dao by lazy { openDatabase().inboxPreview() }

    override suspend fun read(ownerId: String): CachedInbox? {
        val preview = dao.read(ownerId) ?: return null
        val items = try {
            Json.parseToJsonElement(preview.payload).jsonArray.mapNotNull { it.jsonObject.toPreview() }
        } catch (_: IllegalArgumentException) {
            dao.clear(ownerId)
            return null
        }
        return CachedInbox(items, Instant.fromEpochMilliseconds(preview.storedAtEpochMillis))
    }

    override suspend fun write(ownerId: String, items: List<InboxEntry>, storedAt: Instant) {
        val safe = items.filterNot { it.type == NotificationType.ReportReply || it.type == NotificationType.AccountWarning }
        val payload = buildJsonArray {
            safe.forEach { entry ->
                add(buildJsonObject {
                    put("id", entry.id)
                    put("type", entry.type.wire)
                    put("created_at", entry.createdAt.toString())
                    put("read", entry.isRead)
                })
            }
        }.toString()
        dao.write(InboxPreview(ownerId, storedAt.toEpochMilliseconds(), payload))
    }

    override suspend fun clear(ownerId: String) = dao.clear(ownerId)
}

// Offline cards have no case link, appeal, warning or action receipt.
private fun JsonObject.toPreview(): InboxEntry? {
    require(keys == setOf("id", "type", "created_at", "read"))
    val type = string("type")
    val kind = NotificationType.entries.firstOrNull { it.wire == type } ?: return null
    if (kind == NotificationType.AccountWarning || kind == NotificationType.ReportReply) return null
    return InboxEntry(
        id = string("id"),
        type = kind,
        caseId = null,
        reportId = null,
        createdAt = Instant.parse(string("created_at")),
        isRead = primitive("read").boolean,
        reportReply = null,
    )
}
