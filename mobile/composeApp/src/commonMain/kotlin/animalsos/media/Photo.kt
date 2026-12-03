package animalsos.media

import animalsos.cases.caseUuid
import animalsos.cases.primitive
import animalsos.cases.string
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.boolean
import kotlinx.serialization.json.jsonArray
import kotlinx.serialization.json.jsonObject
import kotlin.time.Instant
import kotlin.time.TimeMark

enum class PhotoSource { Library, Camera }

interface PhotoPicker {
    fun pick(source: PhotoSource, callback: PhotoSelectionCallback)
}

interface PhotoSelectionCallback {
    fun selected(bytes: ByteArray, contentType: String)
    fun cancelled()
    fun unavailable()
}

internal const val MaxPhotoBytes = 10 * 1024 * 1024
internal const val MaxRenditionBytes = 2 * 1024 * 1024
internal val photoTypes = setOf("image/jpeg", "image/png")

internal enum class Sensitivity(val wire: String) {
    Unknown("unknown"), Ordinary("non_graphic"), Sensitive("sensitive"), Extreme("extreme"), Prohibited("prohibited"),
}

internal data class Photo(val id: String, val warning: Boolean, val ready: Boolean)

internal fun JsonObject.toPhoto(): Photo {
    require(keys == setOf("id", "processing_state", "moderation_state", "sensitivity"))
    val processing = string("processing_state")
    val moderation = string("moderation_state")
    require(processing in setOf("uploading", "queued", "processing", "ready", "failed", "deleted"))
    require(moderation in setOf("pending", "allowed_restricted", "blocked"))
    val sensitivity = Sensitivity.entries.first { it.wire == string("sensitivity") }
    // The participant projection omits the separate cruelty flag. Always show the warning before opening.
    return Photo(caseUuid(string("id")), warning = true, ready =
        processing == "ready" && moderation != "blocked" && sensitivity != Sensitivity.Prohibited)
}

internal fun JsonObject.photos(placeholders: Boolean = false): List<Photo> {
    val entries = getValue(if (placeholders) "media_placeholders" else "media").jsonArray
    require(entries.size <= 3)
    return entries.map {
        val item = it.jsonObject
        if (placeholders) {
            require(item.keys == setOf("id", "warning_required"))
            Photo(caseUuid(item.string("id")), item.primitive("warning_required").boolean, true)
        } else item.toPhoto()
    }.also { list -> require(list.distinctBy { it.id }.size == list.size) }
}

internal class UploadTicket(val id: String, val url: String, val expires: Instant)
internal class OpenedPhoto(val bytes: ByteArray, val deadline: TimeMark)

internal interface PhotoApi {
    suspend fun uploadEnabled(): Boolean
    suspend fun reserve(owner: String, caseId: String, key: String, type: String, size: Int, sensitivity: Sensitivity): UploadTicket
    suspend fun put(ticket: UploadTicket, bytes: ByteArray, type: String)
    suspend fun complete(owner: String, ticketId: String, key: String)
    suspend fun open(owner: String, photo: Photo, acknowledged: Boolean): OpenedPhoto
    suspend fun remove(owner: String, photoId: String)
}
