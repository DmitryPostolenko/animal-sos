package animalsos.drafts.data

import androidx.room.ColumnInfo
import androidx.room.Dao
import androidx.room.Entity
import androidx.room.PrimaryKey
import androidx.room.Query
import androidx.room.Upsert
import animalsos.cache.CachedNearby
import animalsos.cache.PublicCaseCache
import animalsos.cases.CaseSummary
import animalsos.cases.toPublicSummary
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonNull
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.buildJsonArray
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.jsonArray
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.put
import kotlin.time.Instant

@Entity(tableName = "public_case_snapshot")
internal data class PublicCaseSnapshot(
    @ColumnInfo(name = "stored_at_epoch_millis") val storedAtEpochMillis: Long,
    val payload: String,
    @PrimaryKey val slot: Int = 1,
)

@Dao
internal interface PublicCaseDao {
    @Query("SELECT * FROM public_case_snapshot WHERE slot=1")
    suspend fun read(): PublicCaseSnapshot?

    @Upsert
    suspend fun write(snapshot: PublicCaseSnapshot)

    @Query("DELETE FROM public_case_snapshot WHERE slot=1")
    suspend fun clear()
}

internal class RoomPublicCaseCache(openDatabase: () -> DraftDatabase) : PublicCaseCache {
    private val dao by lazy { openDatabase().publicCases() }

    override suspend fun readNearby(): CachedNearby? {
        val snapshot = dao.read() ?: return null
        val entries = try {
            Json.parseToJsonElement(snapshot.payload).jsonArray.map { it.jsonObject.toPublicSummary() }
        } catch (_: IllegalArgumentException) {
            dao.clear()
            return null
        }
        return CachedNearby(entries, Instant.fromEpochMilliseconds(snapshot.storedAtEpochMillis))
    }

    override suspend fun writeNearby(items: List<CaseSummary>, storedAt: Instant) {
        val payload = buildJsonArray { items.forEach { add(it.toCachedJson()) } }.toString()
        dao.write(PublicCaseSnapshot(storedAt.toEpochMilliseconds(), payload))
    }

    override suspend fun clearNearby() = dao.clear()
}

// Persist the same public projection the wire decoder accepts.
private fun CaseSummary.toCachedJson(): JsonObject = buildJsonObject {
    put("id", id)
    put("animal_type", animalType.wire)
    put("situation", situation.wire)
    put("status", status.wire)
    put("observed_at", observedAt.toString())
    put("updated_at", updatedAt.toString())
    put("district", district)
    put("approximate_point", approximatePoint?.let { point ->
        buildJsonObject {
            put("lat", point.lat)
            put("lon", point.lon)
        }
    } ?: JsonNull)
}
