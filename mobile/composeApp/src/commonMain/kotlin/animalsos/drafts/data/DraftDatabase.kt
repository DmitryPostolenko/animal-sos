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
import androidx.room.migration.Migration
import androidx.sqlite.SQLiteConnection
import androidx.sqlite.driver.bundled.BundledSQLiteDriver
import androidx.sqlite.execSQL
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.IO

internal const val ActiveDraftSlot = 1
internal const val OfflineGuestSlot = 2
internal const val ArchivedDraftSlot = 3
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
    @ColumnInfo(name = "animal_type", defaultValue = "'unknown'") val animalType: String,
    @ColumnInfo(defaultValue = "'unknown'") val situation: String,
    @ColumnInfo(defaultValue = "'unknown'") val urgency: String,
    @ColumnInfo(defaultValue = "''") val observations: String,
    @ColumnInfo(name = "private_landmark", defaultValue = "''") val privateLandmark: String,
    @ColumnInfo(name = "reporter_is_nearby", defaultValue = "0") val reporterIsNearby: Boolean,
    @ColumnInfo(name = "ugc_rules_version") val ugcRulesVersion: String?,
    @ColumnInfo(name = "location_source", defaultValue = "'manual'") val locationSource: String,
    @ColumnInfo(name = "location_accuracy_m") val locationAccuracyMeters: Double?,
    @ColumnInfo(name = "observation_is_default", defaultValue = "0") val observationIsDefault: Boolean,
    @PrimaryKey val slot: Int = ActiveDraftSlot,
)

@Dao
internal interface DraftDao {
    @Query("SELECT * FROM drafts WHERE slot = :slot")
    suspend fun read(slot: Int): DraftEntity?

    @Upsert
    suspend fun write(draft: DraftEntity)

    @Query("DELETE FROM drafts WHERE slot = :slot")
    suspend fun delete(slot: Int)

    @Query("""
        UPDATE drafts SET slot = $ActiveDraftSlot, owner_id = :ownerId,
            point_confirmed = 0, requires_review = 1, ugc_rules_version = NULL
        WHERE slot = $OfflineGuestSlot AND owner_id IS NULL AND state = 'Draft'
          AND client_request_id = :requestId
          AND NOT EXISTS (SELECT 1 FROM drafts WHERE slot = $ActiveDraftSlot)
    """)
    suspend fun attachGuest(requestId: String, ownerId: String): Int

    @Query("""
        UPDATE drafts SET slot = $ArchivedDraftSlot, last_activity_epoch_millis = :archivedAt
        WHERE slot = $ActiveDraftSlot AND owner_id = :ownerId AND state = 'Conflict'
          AND client_request_id = :requestId
          AND NOT EXISTS (SELECT 1 FROM drafts WHERE slot = $ArchivedDraftSlot)
    """)
    suspend fun archiveConflict(requestId: String, ownerId: String, archivedAt: Long): Int

    @Query("""
        DELETE FROM drafts WHERE slot = $ArchivedDraftSlot AND owner_id = :ownerId
          AND client_request_id = :requestId AND state = 'Conflict'
    """)
    suspend fun deleteArchive(requestId: String, ownerId: String): Int
}

@Database(entities = [DraftEntity::class, PublicCaseSnapshot::class, InboxPreview::class], version = 5, exportSchema = true)
@ConstructedBy(DraftDatabaseConstructor::class)
internal abstract class DraftDatabase : RoomDatabase() {
    abstract fun drafts(): DraftDao
    abstract fun publicCases(): PublicCaseDao
    abstract fun inboxPreview(): InboxPreviewDao
}

@Suppress("KotlinNoActualForExpect")
internal expect object DraftDatabaseConstructor : RoomDatabaseConstructor<DraftDatabase> {
    override fun initialize(): DraftDatabase
}

private val draftMigration1To2 = object : Migration(1, 2) {
    override fun migrate(connection: SQLiteConnection) {
        connection.execSQL("ALTER TABLE drafts ADD COLUMN animal_type TEXT NOT NULL DEFAULT 'unknown'")
        connection.execSQL("ALTER TABLE drafts ADD COLUMN situation TEXT NOT NULL DEFAULT 'unknown'")
        connection.execSQL("ALTER TABLE drafts ADD COLUMN urgency TEXT NOT NULL DEFAULT 'unknown'")
        connection.execSQL("ALTER TABLE drafts ADD COLUMN observations TEXT NOT NULL DEFAULT ''")
        connection.execSQL("ALTER TABLE drafts ADD COLUMN private_landmark TEXT NOT NULL DEFAULT ''")
        connection.execSQL("ALTER TABLE drafts ADD COLUMN reporter_is_nearby INTEGER NOT NULL DEFAULT 0")
        connection.execSQL("ALTER TABLE drafts ADD COLUMN ugc_rules_version TEXT")
    }
}

private val draftMigration2To3 = object : Migration(2, 3) {
    override fun migrate(connection: SQLiteConnection) {
        connection.execSQL("""CREATE TABLE IF NOT EXISTS `public_case_snapshot` (
            `stored_at_epoch_millis` INTEGER NOT NULL,
            `payload` TEXT NOT NULL,
            `slot` INTEGER NOT NULL PRIMARY KEY
        )""".trimIndent())
        connection.execSQL("""CREATE TABLE IF NOT EXISTS `inbox_preview` (
            `owner_id` TEXT NOT NULL,
            `stored_at_epoch_millis` INTEGER NOT NULL,
            `payload` TEXT NOT NULL,
            `slot` INTEGER NOT NULL PRIMARY KEY
        )""".trimIndent())
    }
}

private val draftMigration3To4 = object : Migration(3, 4) {
    override fun migrate(connection: SQLiteConnection) {
        connection.execSQL("ALTER TABLE drafts ADD COLUMN location_source TEXT NOT NULL DEFAULT 'manual'")
        connection.execSQL("ALTER TABLE drafts ADD COLUMN location_accuracy_m REAL")
    }
}

private val draftMigration4To5 = object : Migration(4, 5) {
    override fun migrate(connection: SQLiteConnection) {
        // Earlier drafts do not record time provenance. Preserve all stored observation times.
        connection.execSQL("ALTER TABLE drafts ADD COLUMN observation_is_default INTEGER NOT NULL DEFAULT 0")
    }
}

internal fun RoomDatabase.Builder<DraftDatabase>.buildDraftDatabase(): DraftDatabase =
    setDriver(BundledSQLiteDriver())
        .addMigrations(draftMigration1To2, draftMigration2To3, draftMigration3To4, draftMigration4To5)
        .setQueryCoroutineContext(Dispatchers.IO)
        .build()
