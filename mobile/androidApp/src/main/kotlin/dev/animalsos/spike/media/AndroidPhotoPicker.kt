package dev.animalsos.spike.media

import android.app.Activity
import android.content.Context
import android.content.Intent
import android.graphics.Bitmap
import android.graphics.Canvas
import android.graphics.Color
import android.graphics.ColorSpace
import android.graphics.ImageDecoder
import android.os.Handler
import android.os.Looper
import android.provider.MediaStore
import androidx.activity.result.PickVisualMediaRequest
import androidx.activity.result.contract.ActivityResultContracts.PickVisualMedia
import animalsos.media.PhotoPicker
import animalsos.media.PhotoSelectionCallback
import animalsos.media.PhotoSource
import java.io.ByteArrayOutputStream
import java.io.InputStream
import java.nio.ByteBuffer
import java.util.concurrent.Executors

internal object AndroidPhotoEncoding {
    private const val MAX_BYTES = 10 * 1024 * 1024
    private const val MAX_EDGE = 2048
    private const val MAX_PIXELS = 40_000_000L

    fun library(input: InputStream): ByteArray {
        val data = ByteArrayOutputStream()
        val chunk = ByteArray(16 * 1024)
        while (true) {
            val read = input.read(chunk)
            if (read == -1) break
            require(read > 0 && read <= MAX_BYTES - data.size())
            data.write(chunk, 0, read)
        }
        val source = ImageDecoder.createSource(ByteBuffer.wrap(data.toByteArray()))
        val bitmap = ImageDecoder.decodeBitmap(source) { decoder, info, _ ->
            require(info.mimeType in setOf("image/jpeg", "image/png", "image/heif", "image/heic") && !info.isAnimated)
            val width = info.size.width
            val height = info.size.height
            require(width > 0 && height > 0 && width.toLong() * height <= MAX_PIXELS)
            val edge = maxOf(width, height)
            if (edge > MAX_EDGE) {
                decoder.setTargetSize(
                    maxOf(1, (width.toLong() * MAX_EDGE / edge).toInt()),
                    maxOf(1, (height.toLong() * MAX_EDGE / edge).toInt()),
                )
            }
            decoder.allocator = ImageDecoder.ALLOCATOR_SOFTWARE
            decoder.setTargetColorSpace(ColorSpace.get(ColorSpace.Named.SRGB))
        }
        return try { jpeg(bitmap) } finally { bitmap.recycle() }
    }

    fun jpeg(bitmap: Bitmap): ByteArray {
        require(bitmap.width in 1..MAX_EDGE && bitmap.height in 1..MAX_EDGE)
        val pixels = Bitmap.createBitmap(bitmap.width, bitmap.height, Bitmap.Config.ARGB_8888)
        return try {
            // Paint onto a fresh white sRGB surface, retaining no ancillary metadata.
            Canvas(pixels).apply {
                drawColor(Color.WHITE)
                drawBitmap(bitmap, null, android.graphics.Rect(0, 0, pixels.width, pixels.height), null)
            }
            val out = ByteArrayOutputStream()
            check(pixels.compress(Bitmap.CompressFormat.JPEG, 85, out))
            require(out.size() in 1..MAX_BYTES)
            out.toByteArray()
        } finally {
            pixels.recycle()
        }
    }
}

internal class AndroidPhotoPicker(private val context: Context) : PhotoPicker {
    private companion object {
        const val REQUEST = 201
    }
    private val decoder = Executors.newSingleThreadExecutor()
    private val main = Handler(Looper.getMainLooper())
    private var host: Activity? = null
    private var pending: PhotoSelectionCallback? = null
    private var source: PhotoSource? = null
    private var result: (() -> Unit)? = null

    fun resume(activity: Activity) {
        host = activity
        val deliver = result
        result = null
        deliver?.invoke()
    }

    fun pause(activity: Activity) {
        if (host === activity) host = null
    }

    fun abandon() {
        result = null
        val callback = pending
        pending = null
        source = null
        callback?.cancelled()
    }

    @Suppress("DEPRECATION")
    override fun pick(source: PhotoSource, callback: PhotoSelectionCallback) {
        val activity = host
        if (activity == null || pending != null) {
            callback.unavailable()
            return
        }
        pending = callback
        this.source = source
        try {
            val intent = when (source) {
                PhotoSource.Library -> PickVisualMedia().createIntent(activity, PickVisualMediaRequest(PickVisualMedia.ImageOnly))
                // Request the system camera's in-memory bitmap. No file or storage/camera permission is needed.
                PhotoSource.Camera -> Intent(MediaStore.ACTION_IMAGE_CAPTURE)
            }
            activity.startActivityForResult(intent, REQUEST)
        } catch (_: RuntimeException) {
            pending = null
            this.source = null
            callback.unavailable()
        }
    }

    @Suppress("DEPRECATION")
    fun onResult(requestCode: Int, resultCode: Int, intent: Intent?): Boolean {
        if (requestCode != REQUEST) return false
        val callback = pending ?: return true
        val selected = source ?: return true
        source = null
        val handle = {
            if (resultCode != Activity.RESULT_OK) {
                pending = null
                callback.cancelled()
            } else {
                decoder.execute {
                    val bytes = try {
                        when (selected) {
                            PhotoSource.Library -> {
                                val uri = requireNotNull(intent?.data)
                                require(uri.scheme == "content")
                                context.contentResolver.openInputStream(uri)?.use(AndroidPhotoEncoding::library)
                            }
                            PhotoSource.Camera -> (intent?.extras?.get("data") as? Bitmap)?.let(AndroidPhotoEncoding::jpeg)
                        }
                    } catch (_: Exception) { null }
                    main.post {
                        if (pending !== callback) {
                            bytes?.fill(0)
                        } else {
                            pending = null
                            when {
                                host == null -> {
                                    bytes?.fill(0)
                                    callback.unavailable()
                                }
                                bytes == null -> callback.unavailable()
                                else -> callback.selected(bytes, "image/jpeg")
                            }
                        }
                    }
                }
            }
        }
        if (host == null) result = handle else handle()
        return true
    }
}
