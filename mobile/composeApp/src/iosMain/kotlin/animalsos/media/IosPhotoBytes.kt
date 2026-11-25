package animalsos.media

import kotlinx.cinterop.ExperimentalForeignApi
import kotlinx.cinterop.addressOf
import kotlinx.cinterop.usePinned
import platform.Foundation.NSData
import platform.posix.memcpy

// Bulk-copy the freshly encoded JPEG into shared memory once at the native boundary.
@OptIn(ExperimentalForeignApi::class)
fun deliverIosPhoto(callback: PhotoSelectionCallback, jpeg: NSData) {
    val count = jpeg.length
    if (count == 0uL || count > 10uL * 1024uL * 1024uL) {
        callback.unavailable()
        return
    }
    val bytes = ByteArray(count.toInt())
    bytes.usePinned { memcpy(it.addressOf(0), jpeg.bytes, count) }
    callback.selected(bytes, "image/jpeg")
}
