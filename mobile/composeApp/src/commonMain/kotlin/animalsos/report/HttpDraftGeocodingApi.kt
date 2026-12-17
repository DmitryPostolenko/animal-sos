package animalsos.report

import animalsos.cases.RegionsPage
import animalsos.cases.ServiceRegion
import animalsos.cases.caseUuid
import animalsos.cases.toPoint
import animalsos.location.GeoPoint
import animalsos.network.ApiTransport
import animalsos.wire.items
import animalsos.wire.nullableObject
import animalsos.wire.primitive
import animalsos.wire.string
import io.ktor.http.HttpMethod
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.boolean
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.int
import kotlinx.serialization.json.jsonArray
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import kotlinx.serialization.json.long
import kotlinx.serialization.json.put

internal fun JsonObject.toGeocodingConfig(): GeocodingConfig? = runCatching {
    if (getValue("flags").jsonObject["geocoding_enabled"]?.jsonPrimitive?.boolean != true) return null
    val limits = getValue("limits").jsonObject
    GeocodingConfig(
        enabledRegions = getValue("enabled_region_ids").jsonArray.map { item ->
            val id = item.jsonPrimitive
            require(id.isString)
            caseUuid(id.content)
        }.distinct(),
        minChars = limits.primitive("geocode_min_query_chars").int,
        maxChars = limits.primitive("geocode_max_query_chars").int,
        debounceMs = limits.primitive("geocode_search_debounce_ms").long,
        maxResults = limits.primitive("geocode_search_max_results").int,
    )
}.getOrNull()

internal class HttpDraftGeocodingApi(
    private val transport: ApiTransport,
    private val regionPage: suspend (String?) -> RegionsPage,
) : DraftGeocodingApi {
    override suspend fun regions(): List<ServiceRegion> = buildList {
        val seen = mutableSetOf<String>()
        var cursor: String? = null
        // Bound optional directory reads and never repeat a damaged cursor.
        repeat(10) {
            val page = regionPage(cursor)
            addAll(page.items)
            val next = page.nextCursor ?: return@buildList
            check(seen.add(next))
            cursor = next
        }
    }

    override suspend fun search(owner: String, region: String, locale: String, query: String): List<AddressCandidate> =
        ask("/geo/search", owner, region, locale, buildJsonObject { put("query", query) }) { response ->
            response.items { addressCandidate() }.also { require(it.size <= 10) }
        }

    override suspend fun reverse(owner: String, region: String, locale: String, point: GeoPoint): String? {
        // ApiTransport's account-bind callback requires a non-null result; the wire result is optional.
        return ask("/geo/reverse", owner, region, locale, buildJsonObject {
            put("point", buildJsonObject { put("lat", point.lat); put("lon", point.lon) })
        }) { ReverseLabel(it.nullableObject("result")?.addressCandidate()?.label) }.label
    }

    private suspend fun <T : Any> ask(
        path: String,
        owner: String,
        region: String,
        locale: String,
        fields: JsonObject,
        decode: (JsonObject) -> T,
    ): T = transport.authenticatedForOwner(owner) { token ->
        transport.request(
            path, method = HttpMethod.Post, token = token,
            body = buildJsonObject {
                put("region_id", region)
                put("locale", locale)
                fields.forEach { (name, value) -> put(name, value) }
            },
            decode = decode,
        )
    }
}

private class ReverseLabel(val label: String?)

private fun JsonObject.addressCandidate() = AddressCandidate(
    label = string("label").also { require(it.isNotBlank() && it.count { ch -> !ch.isLowSurrogate() } <= 300) },
    point = getValue("point").jsonObject.toPoint(),
)
