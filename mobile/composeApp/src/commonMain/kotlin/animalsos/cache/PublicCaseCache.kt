package animalsos.cache

import animalsos.cases.CaseSummary
import kotlin.time.Instant
import kotlin.time.Duration.Companion.minutes

internal val PublicCaseCacheTtl = 15.minutes

internal data class CachedNearby(val items: List<CaseSummary>, val storedAt: Instant)

internal interface PublicCaseCache {
    suspend fun readNearby(): CachedNearby?
    suspend fun writeNearby(items: List<CaseSummary>, storedAt: Instant)
    suspend fun clearNearby()
}
