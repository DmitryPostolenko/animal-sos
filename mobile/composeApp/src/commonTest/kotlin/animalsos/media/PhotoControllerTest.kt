package animalsos.media

import animalsos.auth.AuthApiError
import animalsos.auth.parseObject
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.delay
import kotlinx.coroutines.test.advanceTimeBy
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import kotlinx.coroutines.withContext
import kotlin.test.Test
import kotlin.test.assertContentEquals
import kotlin.test.assertEquals
import kotlin.test.assertFails
import kotlin.test.assertFalse
import kotlin.test.assertNull
import kotlin.test.assertTrue
import kotlin.time.Duration.Companion.seconds
import kotlin.time.Instant
import kotlin.time.TimeSource

@OptIn(ExperimentalCoroutinesApi::class)
class PhotoControllerTest {
    @Test
    fun photoReadWindowUsesServerTimeAndStaysBoundedWithoutIt() {
        val start = Instant.parse("2026-12-03T08:00:00Z")
        val date = "Thu, 03 Dec 2026 08:00:00 GMT"
        val expires = start + 60.seconds
        assertEquals(59.seconds, photoGrantLifetime(expires, date, start - 2.seconds))
        assertEquals(59.seconds, photoGrantLifetime(expires, date, start + 120.seconds))
        assertEquals(5.seconds, photoGrantLifetime(expires, null, expires - 5.seconds))
        assertFails { photoGrantLifetime(expires, null, start - 2.seconds) }
        assertFails { photoGrantLifetime(start, date, start) }
        assertFails { photoGrantLifetime(start + 1.seconds, date, start) }
        assertFails { photoGrantLifetime(expires + 1.seconds, date, start) }
        assertFails { photoGrantLifetime(expires, "invalid", start) }
    }

    @Test
    fun consentAndLiveProjectionGuardAnEphemeralViewer() = runTest {
        val api = FakeApi(testScheduler.timeSource)
        var owner = "reporter"
        val controller = PhotoController(api, null, owner, "case", false, backgroundScope, { owner }, { true }, {})
        controller.projection(listOf(photo), false)
        controller.open(photo, false)
        runCurrent()
        assertEquals(0, api.opens)
        controller.open(photo, true)
        runCurrent()
        val bytes = checkNotNull(controller.state.value.visible).bytes
        assertContentEquals(byteArrayOf(1), bytes)
        controller.projection(emptyList(), false)
        assertNull(controller.state.value.visible)
        assertContentEquals(byteArrayOf(0), bytes)
        controller.projection(listOf(photo), false)
        owner = "new account"
        controller.open(photo, true)
        runCurrent()
        assertEquals(1, api.opens)
        owner = "reporter"
        controller.open(photo, true)
        runCurrent()
        advanceTimeBy(60_000)
        runCurrent()
        assertNull(controller.state.value.visible)
    }

    @Test
    fun expiredReadClearsBytesAndRestoresTheOpenAction() = runTest {
        val api = FakeApi(testScheduler.timeSource)
        api.beforeOpen = { delay(61.seconds) }
        val controller = PhotoController(api, null, "reporter", "case", true, backgroundScope, { "reporter" }, { true }, {})
        controller.projection(listOf(photo), true)
        controller.open(photo, true)
        advanceTimeBy(61_000)
        runCurrent()
        assertNull(controller.state.value.opening)
        assertNull(controller.state.value.visible)
        assertTrue(controller.state.value.failure)
        assertEquals(0, api.returned?.bytes?.first()?.toInt())
    }

    @Test
    fun closeBeforeSlowResponseDiscardsLateBytesAndBackgroundClearsVisibleBytes() = runTest {
        val api = FakeApi(testScheduler.timeSource)
        val deferred = CompletableDeferred<Unit>()
        api.beforeOpen = { withContext(NonCancellable) { deferred.await() } }
        val controller = PhotoController(api, null, "reporter", "case", true, backgroundScope, { "reporter" }, { true }, {})
        controller.projection(listOf(photo), true)
        controller.open(photo, true)
        runCurrent()
        controller.close()
        deferred.complete(Unit)
        runCurrent()
        assertNull(controller.state.value.visible)
        assertEquals(0, api.returned?.bytes?.first()?.toInt())
        controller.open(photo, true)
        runCurrent()
        controller.background()
        assertNull(controller.state.value.visible)
        assertEquals(0, api.returned?.bytes?.first()?.toInt())
    }

    @Test
    fun reservationsAndAmbiguousCompletionsReuseTheirKeysWithoutAnotherPut() = runTest {
        val api = FakeApi(testScheduler.timeSource)
        val picker = Picker()
        var refreshes = 0
        var ids = 0
        val controller = PhotoController(api, picker, "owner", "case", true, backgroundScope,
            { "owner" }, { true }, { refreshes++ }, { (++ids).toString() })
        controller.projection(emptyList(), true)
        controller.loadConfiguration()
        controller.pick(PhotoSource.Library)
        controller.background()
        val bytes = byteArrayOf(5)
        picker.callback.selected(bytes, "image/png")
        controller.assess(Sensitivity.Sensitive)
        api.reserveFailure = true
        controller.upload()
        runCurrent()
        assertEquals(UploadStep.Retry, controller.state.value.upload)
        api.reserveFailure = false
        api.completionFailure = true
        controller.upload()
        runCurrent()
        assertEquals(UploadStep.Retry, controller.state.value.upload)
        assertEquals(0, refreshes)
        api.completionFailure = false
        controller.upload()
        runCurrent()
        assertEquals(listOf("1", "1"), api.reserveKeys)
        assertEquals(listOf("ticket/2", "ticket/2"), api.completions)
        assertEquals(1, api.puts)
        assertEquals(1, refreshes)
        assertEquals(UploadStep.Idle, controller.state.value.upload)
        assertContentEquals(byteArrayOf(0), bytes)
    }

    @Test
    fun disabledUploadsAndLatePickerCallbacksCannotAttachToAnotherOwner() = runTest {
        val api = FakeApi(testScheduler.timeSource)
        val picker = Picker()
        var owner = "first"
        val controller = PhotoController(api, picker, owner, "case", true, backgroundScope, { owner }, { true }, {})
        controller.projection(emptyList(), true)
        api.enabled = false
        controller.loadConfiguration()
        controller.pick(PhotoSource.Camera)
        assertEquals(0, picker.choices)
        api.enabled = true
        controller.loadConfiguration()
        controller.pick(PhotoSource.Library)
        owner = "second"
        val bytes = byteArrayOf(9)
        picker.callback.selected(bytes, "image/jpeg")
        controller.upload()
        runCurrent()
        assertContentEquals(byteArrayOf(0), bytes)
        assertTrue(api.reserveKeys.isEmpty())
        controller.clear()
        assertFalse(controller.state.value.enabled)
    }

    @Test
    fun projectionsOnlyAcceptBoundedSafeMetadataAndHttpsObjectUrls() {
        val placeholder = """{"id":"${photo.id}","warning_required":true}"""
        fun decode(item: String) = parseObject("""{"media_placeholders":[$item]}""").photos(true)
        assertEquals(listOf(photo), decode(placeholder))
        assertFails { decode(placeholder.dropLast(1) + ""","get_url":"https://example.invalid/private"}""") }
        assertFails { decode("$placeholder,$placeholder") }
        assertFails { decode(placeholder.replace("true", "\"false\"")) }
        val entry = """{"id":"${photo.id}","processing_state":"ready","moderation_state":"allowed_restricted","sensitivity":"sensitive"}"""
        assertEquals(photo, parseObject(entry).toPhoto())
        assertFalse(parseObject(entry.replace("allowed_restricted", "blocked")).toPhoto().ready)
        assertFails { parseObject(entry.replace("sensitive", "surprise")).toPhoto() }
        assertEquals("https://media.example.invalid/signed", signedUrl("https://media.example.invalid/signed"))
        for (url in listOf("http://example.invalid/a", "//example.invalid/a", "https://demo@example.invalid/a", "https://example.invalid/a#f")) {
            assertFails { signedUrl(url) }
        }
    }
}

private val moment = Instant.parse("2026-11-24T12:00:00Z")
private val photo = Photo("24bcbbad-548e-4420-94e0-80d072df1365", warning = true, ready = true)

private class Picker : PhotoPicker {
    lateinit var callback: PhotoSelectionCallback
    var choices = 0
    override fun pick(source: PhotoSource, callback: PhotoSelectionCallback) {
        choices++
        this.callback = callback
    }
}

private class FakeApi(private val time: TimeSource) : PhotoApi {
    var enabled = true
    var reserveFailure = false
    var completionFailure = false
    var opens = 0
    var puts = 0
    var returned: OpenedPhoto? = null
    var beforeOpen: suspend () -> Unit = {}
    val reserveKeys = mutableListOf<String>()
    val completions = mutableListOf<String>()
    override suspend fun uploadEnabled() = enabled
    override suspend fun reserve(owner: String, caseId: String, key: String, type: String, size: Int, sensitivity: Sensitivity): UploadTicket {
        reserveKeys += key
        if (reserveFailure) error("DEMO ambiguous reservation")
        return UploadTicket("ticket", "https://example.invalid/demo", moment + 60.seconds)
    }
    override suspend fun put(ticket: UploadTicket, bytes: ByteArray, type: String) { puts++ }
    override suspend fun complete(owner: String, ticketId: String, key: String) {
        completions += "$ticketId/$key"
        if (completionFailure) throw AuthApiError(503, null, null)
    }
    override suspend fun open(owner: String, photo: Photo, acknowledged: Boolean): OpenedPhoto {
        opens++
        val deadline = time.markNow() + 60.seconds
        beforeOpen()
        return OpenedPhoto(byteArrayOf(1), deadline).also { returned = it }
    }
    override suspend fun remove(owner: String, photoId: String) {}
}
