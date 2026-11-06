package animalsos.drafts.data

import androidx.room.ColumnInfo
import androidx.room.ConstructedBy
import androidx.room.Dao
import androidx.room.Database
import androidx.room.Entity
import androidx.room.PrimaryKey
import androidx.room.Query
import androidx.room.RoomDatabase
import androidx.room.RoomDatabaseConstructor
import androidx.room.Upsert
import androidx.sqlite.driver.bundled.BundledSQLiteDriver
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.IO

private const val ActiveDraftSlot = 1
internal const val DraftDatabaseName = "drafts.db"

@Entity(tableName = "drafts")
internal data class DraftEntity(
    @ColumnInfo(name = "client_request_id") val clientRequestId: String,
    @ColumnInfo(name = "owner_id") val ownerId: String?,
    @ColumnInfo(name = "latitude_text") val latitudeText: String,
    @ColumnInfo(name = "longitude_text") val longitudeText: String,
    @ColumnInfo(name = "point_confirmed") val pointConfirmed: Boolean,
    val description: String,
    @ColumnInfo(name = "observed_at_epoch_millis") val observedAtEpochMillis: Long,
    @ColumnInfo(name = "last_activity_epoch_millis") val lastActivityEpochMillis: Long,
    val state: String,
    @ColumnInfo(name = "requires_review") val requiresReview: Boolean,
    @PrimaryKey val slot: Int = ActiveDraftSlot,
)

@Dao
internal interface DraftDao {
    @Query("SELECT * FROM drafts WHERE slot = $ActiveDraftSlot")
    suspend fun read(): DraftEntity?

    @Upsert
    suspend fun write(draft: DraftEntity)

    @Query("DELETE FROM drafts WHERE slot = $ActiveDraftSlot")
    suspend fun delete()
}

@Database(entities = [DraftEntity::class], version = 1, exportSchema = true)
@ConstructedBy(DraftDatabaseConstructor::class)
internal abstract class DraftDatabase : RoomDatabase() {
    abstract fun drafts(): DraftDao
}

@Suppress("KotlinNoActualForExpect")
internal expect object DraftDatabaseConstructor : RoomDatabaseConstructor<DraftDatabase> {
    override fun initialize(): DraftDatabase
}

internal fun RoomDatabase.Builder<DraftDatabase>.buildDraftDatabase(): DraftDatabase =
    setDriver(BundledSQLiteDriver())
        .setQueryCoroutineContext(Dispatchers.IO)
        .build()
