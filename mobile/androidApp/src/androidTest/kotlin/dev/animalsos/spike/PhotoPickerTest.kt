package dev.animalsos.spike

import android.accessibilityservice.AccessibilityService
import android.view.accessibility.AccessibilityEvent
import androidx.test.core.app.ActivityScenario
import android.Manifest
import android.app.Activity
import android.content.Intent
import android.content.pm.PackageManager
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.provider.MediaStore
import androidx.test.platform.app.InstrumentationRegistry
import animalsos.media.PhotoSelectionCallback
import animalsos.media.PhotoSource
import dev.animalsos.spike.media.AndroidPhotoEncoding
import dev.animalsos.spike.media.AndroidPhotoPicker
import org.junit.Assert.*
import org.junit.Test
import java.io.ByteArrayOutputStream
import java.io.InputStream
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit

class PhotoPickerTest {
    private val instrumentation get() = InstrumentationRegistry.getInstrumentation()
    private val context get() = instrumentation.targetContext

    @Test
    fun mergedPermissionsAndCameraCancelDoNotRequireCameraOrLibraryAccess() {
        val permissions = context.packageManager.getPackageInfo(context.packageName, PackageManager.GET_PERMISSIONS)
            .requestedPermissions.orEmpty()
        assertFalse(Manifest.permission.CAMERA in permissions)
        assertFalse(Manifest.permission.READ_MEDIA_IMAGES in permissions)
        assertFalse(Manifest.permission.READ_EXTERNAL_STORAGE in permissions)
        instrumentation.runOnMainSync {
            val picker = AndroidPhotoPicker(context)
            val activity = RecordingCamera()
            val callback = Selection()
            picker.resume(activity)
            picker.pick(PhotoSource.Camera, callback)
            assertEquals(MediaStore.ACTION_IMAGE_CAPTURE, activity.launched?.action)
            assertFalse(activity.launched!!.hasExtra(MediaStore.EXTRA_OUTPUT))
            picker.pause(activity)
            assertTrue(picker.onResult(activity.code, Activity.RESULT_CANCELED, null))
            assertFalse(callback.cancelled)
            picker.resume(activity)
            assertTrue(callback.cancelled)
        }
    }

    @Test
    fun backFromSystemLibraryCancelsWithoutReadingAnyPhoto() {
        val automation = instrumentation.uiAutomation
        val callback = Selection()
        ActivityScenario.launch(MainActivity::class.java).use { scenario ->
            val opened = automation.executeAndWaitForEvent({
                scenario.onActivity { activity ->
                    (activity.application as AnimalSosApplication).photoPicker.pick(PhotoSource.Library, callback)
                }
            }, { event ->
                event.eventType == AccessibilityEvent.TYPE_WINDOW_STATE_CHANGED &&
                    event.packageName != null && event.packageName.toString() != context.packageName
            }, 10_000)
            @Suppress("DEPRECATION")
            opened.recycle()
            automation.waitForIdle(250, 5_000)
            assertTrue(automation.performGlobalAction(AccessibilityService.GLOBAL_ACTION_BACK))
            assertTrue(callback.finished.await(10, TimeUnit.SECONDS))
            assertTrue(callback.cancelled)
            assertNull(callback.bytes)
        }
    }

    @Test
    fun syntheticCameraResultDeliversJpegOnReturn() {
        val callback = Selection()
        instrumentation.runOnMainSync {
            val activity = RecordingCamera()
            val picker = AndroidPhotoPicker(context)
            picker.resume(activity)
            picker.pick(PhotoSource.Camera, callback)
            val bitmap = Bitmap.createBitmap(7, 4, Bitmap.Config.ARGB_8888)
            picker.onResult(activity.code, Activity.RESULT_OK, Intent().putExtra("data", bitmap))
        }
        assertTrue(callback.finished.await(10, TimeUnit.SECONDS))
        assertEquals("image/jpeg", callback.type)
        val bytes = requireNotNull(callback.bytes)
        val result = BitmapFactory.decodeByteArray(bytes, 0, bytes.size)
        assertEquals(7, result.width)
        assertEquals(4, result.height)
        result.recycle()
    }

    @Test
    fun libraryConvertsPngAndBoundsReadsBeforeDecode() {
        val bitmap = Bitmap.createBitmap(3200, 100, Bitmap.Config.ARGB_8888)
        val png = ByteArrayOutputStream()
        assertTrue(bitmap.compress(Bitmap.CompressFormat.PNG, 100, png))
        bitmap.recycle()
        val jpeg = AndroidPhotoEncoding.library(png.toByteArray().inputStream())
        val result = BitmapFactory.decodeByteArray(jpeg, 0, jpeg.size)
        assertEquals(2048, result.width)
        assertEquals(64, result.height)
        result.recycle()
        val unlimited = object : InputStream() {
            var supplied = 0
            override fun read() = 0
            override fun read(buffer: ByteArray, offset: Int, length: Int): Int {
                supplied += length
                return length
            }
        }
        assertTrue(runCatching { AndroidPhotoEncoding.library(unlimited) }.isFailure)
        assertTrue(unlimited.supplied <= 10 * 1024 * 1024 + 16 * 1024)
        assertTrue(runCatching { AndroidPhotoEncoding.library("DEMO invalid".byteInputStream()) }.isFailure)
    }

    private class RecordingCamera : Activity() {
        var launched: Intent? = null
        var code = 0
        @Suppress("OVERRIDE_DEPRECATION")
        override fun startActivityForResult(intent: Intent, requestCode: Int) {
            launched = intent
            code = requestCode
        }
    }

    private class Selection : PhotoSelectionCallback {
        val finished = CountDownLatch(1)
        var bytes: ByteArray? = null
        var type: String? = null
        var cancelled = false
        override fun selected(bytes: ByteArray, contentType: String) {
            this.bytes = bytes
            type = contentType
            finished.countDown()
        }
        override fun unavailable() { finished.countDown() }
        override fun cancelled() { cancelled = true; finished.countDown() }
    }
}
