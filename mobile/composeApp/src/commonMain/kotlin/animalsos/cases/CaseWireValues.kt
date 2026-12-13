package animalsos.cases

import kotlin.uuid.Uuid

internal fun caseUuid(value: String): String {
    require(value.length == 36)
    return Uuid.parse(value).toString()
}

internal fun caseVersion(value: Long): Long = value.also { require(it in 1L..9_007_199_254_740_991L) }
