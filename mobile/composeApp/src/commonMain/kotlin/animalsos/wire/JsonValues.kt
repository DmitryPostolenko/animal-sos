package animalsos.wire

import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonNull
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.jsonArray
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive

internal fun parseObject(text: String): JsonObject = Json.parseToJsonElement(text).jsonObject

internal fun JsonObject.primitive(name: String): JsonPrimitive = getValue(name).jsonPrimitive.also {
    require(it != JsonNull && !it.isString)
}

internal fun JsonObject.string(name: String): String = requireNotNull(nullableString(name))

internal fun JsonObject.nullableString(name: String): String? {
    val value = getValue(name).jsonPrimitive
    if (value == JsonNull) return null
    require(value.isString)
    return value.content
}

internal fun JsonObject.nullableObject(name: String): JsonObject? = getValue(name).let {
    if (it == JsonNull) null else it.jsonObject
}

internal fun JsonObject.nextCursor(): String? = nullableString("next_cursor")?.also {
    require(it.length in 1..1024)
}

internal fun <T> JsonObject.items(decode: JsonObject.() -> T): List<T> {
    val items = getValue("items").jsonArray
    require(items.size <= 100)
    return items.map { it.jsonObject.decode() }
}
