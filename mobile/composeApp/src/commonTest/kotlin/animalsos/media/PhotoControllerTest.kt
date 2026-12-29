package animalsos.media

import animalsos.auth.AuthApiError
import animalsos.wire.parseObject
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
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.test.advanceTimeBy
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import kotlinx.coroutines.withContext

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
        val controller = PhotoController(api, null, owner, "case", false, backgroundScope, { owner }, { true }, {}) { _, _ -> false }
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
        val controller = PhotoController(api, null, "reporter", "case", true, backgroundScope, { "reporter" }, { true }, {}) { _, _ -> false }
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
        val controller = PhotoController(api, null, "reporter", "case", true, backgroundScope, { "reporter" }, { true }, {}) { _, _ -> false }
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
            { "owner" }, { true }, { refreshes++ }, { (++ids).toString() }) { _, _ -> true }
        controller.projection(emptyList(), true)
        controller.loadConfiguration()
        controller.pick(PhotoSource.Library)
        controller.background()
        controller.projection(emptyList(), true)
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
    fun failedProcessingAfterUploadNeedsRemovalBeforeReplacingTheThirdPhoto() = runTest {
        val api = FakeApi(testScheduler.timeSource)
        val picker = Picker()
        var refreshes = 0
        val controller = PhotoController(api, picker, "owner", "case", true, backgroundScope,
            { "owner" }, { true }, { refreshes++ }) { _, _ -> true }
        controller.loadConfiguration()
        val failed = threePhotos("failed")
        controller.projection(failed.take(2), true)
        controller.pick(PhotoSource.Library)
        picker.callback.selected(byteArrayOf(5), "image/png")
        controller.upload()
        runCurrent()
        assertEquals(1, api.completions.size)
        assertEquals(1, refreshes)

        for (step in listOf("uploading", "queued", "processing")) {
            val pending = threePhotos(step).last()
            assertEquals(PhotoState.Pending, pending.state)
            controller.projection(failed.take(2) + pending, true)
            controller.open(pending, true)
            runCurrent()
        }
        assertTrue(failed.all { it.state == PhotoState.Failed })
        controller.projection(failed, true)
        controller.open(failed.last(), true)
        controller.pick(PhotoSource.Library)
        runCurrent()
        assertEquals(0, api.opens)
        assertEquals(1, picker.choices)
        controller.remove(failed.last())
        runCurrent()
        assertEquals(listOf(failed.last().id), api.removed)
        assertEquals(2, refreshes)
        controller.pick(PhotoSource.Library)
        assertEquals(1, picker.choices)

        controller.projection(failed.take(2), true)
        controller.pick(PhotoSource.Library)
        picker.callback.selected(byteArrayOf(9), "image/jpeg")
        controller.upload()
        runCurrent()
        assertEquals(2, api.reserveKeys.distinct().size)
        assertEquals(2, api.puts)
        assertEquals(2, api.completions.size)
        assertEquals(3, refreshes)
    }

    @Test
    fun blockedPhotosStayHiddenAndQuotaRejectionDiscardsSelectionWithoutAnUploadRetry() = runTest {
        val api = FakeApi(testScheduler.timeSource)
        api.atQuota = true
        val picker = Picker()
        var refreshes = 0
        val controller = PhotoController(api, picker, "owner", "case", true, backgroundScope,
            { "owner" }, { true }, { refreshes++ }) { _, _ -> true }
        val visible = threePhotos("ready", "blocked")
        assertTrue(visible.isEmpty())
        controller.projection(visible, true)
        controller.loadConfiguration()
        controller.pick(PhotoSource.Camera)
        val bytes = byteArrayOf(5)
        picker.callback.selected(bytes, "image/jpeg")
        controller.upload()
        runCurrent()
        controller.projection(visible, true)
        assertTrue(controller.state.value.quotaReached)
        assertFalse(controller.state.value.failure)
        assertEquals(UploadStep.Idle, controller.state.value.upload)
        assertContentEquals(byteArrayOf(0), bytes)
        assertEquals(1, refreshes)
        controller.pick(PhotoSource.Library)
        controller.upload()
        runCurrent()
        assertEquals(1, picker.choices)
        assertEquals(1, api.reserveKeys.size)
        assertEquals(0, api.puts)
        assertTrue(api.removed.isEmpty())
        controller.retryAfterQuota()
        controller.pick(PhotoSource.Library)
        assertEquals(2, picker.choices)
        assertFalse(controller.state.value.quotaReached)
        controller.clear()
    }

    @Test
    fun disabledUploadsAndLatePickerCallbacksCannotAttachToAnotherOwner() = runTest {
        val api = FakeApi(testScheduler.timeSource)
        val picker = Picker()
        var owner = "first"
        val controller = PhotoController(api, picker, owner, "case", true, backgroundScope, { owner }, { true }, {}) { _, _ -> true }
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
    fun lateSelectionWaitsForTheRestoredCaseAndLiveAccessBeforeOfferingUpload() = runTest {
        val api = FakeApi(testScheduler.timeSource)
        val picker = Picker()
        val foreground = MutableStateFlow(true)
        val verified = CompletableDeferred<Boolean>()
        val reads = mutableListOf<Pair<String, String>>()
        val support = PhotoSupport(api, picker, { "owner" }, foreground, backgroundScope,
            verifyAttachment = { owner, case ->
                reads += owner to case
                verified.await()
            }, refresh = { _, _ -> })
        val original = support.controller("owner", "case", reporter = true)
        support.attach(original)
        original.projection(listOf(photo), true)
        original.loadConfiguration()
        original.open(photo, acknowledged = true)
        runCurrent()
        val preview = checkNotNull(original.state.value.visible).bytes
        original.pick(PhotoSource.Library)
        foreground.value = false
        support.background()
        val marker = original.pickMarker()
        assertEquals(listOf("owner", "case"), marker)
        support.detach(original)
        assertNull(original.state.value.visible)
        assertContentEquals(byteArrayOf(0), preview)

        // Waiting in the system picker itself is not a timeout.
        advanceTimeBy(120_000)
        foreground.value = true
        val bytes = byteArrayOf(5)
        picker.callback.selected(bytes, "image/jpeg")
        val restored = support.controller("owner", "case", reporter = true, marker)
        support.attach(restored)
        restored.projection(emptyList(), false, checking = true)
        runCurrent()
        assertTrue(reads.isEmpty())
        assertEquals(UploadStep.CheckingAccess, restored.state.value.upload)
        restored.projection(listOf(photo), true)
        runCurrent()
        assertEquals(listOf("owner" to "case"), reads)
        restored.upload()
        runCurrent()
        assertTrue(api.reserveKeys.isEmpty())
        verified.complete(true)
        runCurrent()
        assertEquals(UploadStep.Selected, restored.state.value.upload)
        assertFalse(restored.state.value.pickInterrupted)
        assertTrue(api.reserveKeys.isEmpty())
        restored.upload()
        runCurrent()
        assertEquals(1, api.puts)
        assertContentEquals(byteArrayOf(0), bytes)
        assertNull(restored.pickMarker())
    }

    @Test
    fun cancellationBetweenDisposalAndRestorationDoesNotBecomeAProcessLossPrompt() = runTest {
        val api = FakeApi(testScheduler.timeSource)
        val picker = Picker()
        val foreground = MutableStateFlow(true)
        val support = PhotoSupport(api, picker, { "owner" }, foreground, backgroundScope,
            verifyAttachment = { _, _ -> error("A cancellation requires no read") }, refresh = { _, _ -> })
        val controller = support.controller("owner", "case", true)
        support.attach(controller)
        controller.projection(emptyList(), true)
        controller.loadConfiguration()
        controller.pick(PhotoSource.Library)
        foreground.value = false
        support.background()
        val marker = controller.pickMarker()
        support.detach(controller)
        foreground.value = true
        picker.callback.cancelled()
        val restored = support.controller("owner", "case", true, marker)
        support.attach(restored)
        assertNull(restored.pickMarker())
        assertEquals(UploadStep.Idle, restored.state.value.upload)
        assertFalse(restored.state.value.pickInterrupted)
    }

    @Test
    fun revocationCancellationAndUnavailableResultsNeverEnableAnUpload() = runTest {
        for (cause in listOf("denied", "disabled", "closed", "full", "session", "cancelled", "unavailable", "timeout")) {
            val api = FakeApi(testScheduler.timeSource)
            val picker = Picker()
            val foreground = MutableStateFlow(true)
            val support = PhotoSupport(api, picker, { "owner" }, foreground, backgroundScope,
                verifyAttachment = { _, _ -> cause != "denied" }, refresh = { _, _ -> })
            val controller = support.controller("owner", "case", reporter = true)
            support.attach(controller)
            controller.projection(emptyList(), true)
            controller.loadConfiguration()
            controller.pick(PhotoSource.Camera)
            foreground.value = false
            support.background()
            foreground.value = true
            val bytes = byteArrayOf(42)
            when (cause) {
                "disabled" -> api.enabled = false
                "session" -> support.invalidate()
                "cancelled" -> picker.callback.cancelled()
                "unavailable" -> picker.callback.unavailable()
            }
            picker.callback.selected(bytes, "image/jpeg")
            when (cause) {
                "closed" -> controller.projection(emptyList(), false)
                "full" -> controller.projection(threePhotos("ready"), true)
                "timeout" -> advanceTimeBy(60_001)
                else -> controller.projection(emptyList(), true)
            }
            runCurrent()
            controller.upload()
            runCurrent()
            assertContentEquals(byteArrayOf(0), bytes, cause)
            assertEquals(UploadStep.Idle, controller.state.value.upload, cause)
            assertEquals(cause !in setOf("cancelled", "session"), controller.state.value.pickInterrupted, cause)
            assertTrue(api.reserveKeys.isEmpty(), cause)
        }
    }

    @Test
    fun invalidationClearsUnverifiedBytesEvenIfTheAccessCheckIgnoresCancellation() = runTest {
        val api = FakeApi(testScheduler.timeSource)
        val picker = Picker()
        val verified = CompletableDeferred<Boolean>()
        val support = PhotoSupport(api, picker, { "owner" }, MutableStateFlow(true), backgroundScope,
            verifyAttachment = { _, _ -> withContext(NonCancellable) { verified.await() } }, refresh = { _, _ -> })
        val controller = support.controller("owner", "case", true)
        support.attach(controller)
        controller.projection(emptyList(), true)
        controller.loadConfiguration()
        controller.pick(PhotoSource.Library)
        val bytes = byteArrayOf(42)
        picker.callback.selected(bytes, "image/jpeg")
        runCurrent()
        support.invalidate()
        assertContentEquals(byteArrayOf(0), bytes)
        verified.complete(true)
        runCurrent()
        assertEquals(PhotoUiState(), controller.state.value)
        assertTrue(api.reserveKeys.isEmpty())
    }

    @Test
    fun lostProcessOnlyRestoresAnOwnerScopedPromptAndNeverResumesAnOldSelection() = runTest {
        val api = FakeApi(testScheduler.timeSource)
        val picker = Picker()
        var owner = "owner"
        fun process() = PhotoSupport(api, picker, { owner }, MutableStateFlow(true), backgroundScope,
            verifyAttachment = { _, _ -> true }, refresh = { _, _ -> })
        val original = process().controller(owner, "case", true)
        original.projection(emptyList(), true)
        original.loadConfiguration()
        original.pick(PhotoSource.Camera)
        val marker = checkNotNull(original.pickMarker())
        original.clear()
        val next = process()
        val restored = next.controller(owner, "case", true, marker)
        assertTrue(restored.state.value.pickInterrupted)
        assertEquals(UploadStep.Idle, restored.state.value.upload)
        assertFalse(next.controller(owner, "other", true, marker).state.value.pickInterrupted)
        assertFalse(next.controller(owner, "case", false, marker).state.value.pickInterrupted)
        owner = "another"
        assertFalse(next.controller(owner, "case", true, marker).state.value.pickInterrupted)
        assertFalse(next.controller("owner", "case", true, marker).state.value.pickInterrupted)
        val late = byteArrayOf(3)
        picker.callback.selected(late, "image/jpeg")
        assertContentEquals(byteArrayOf(0), late)
        assertTrue(api.reserveKeys.isEmpty())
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
        assertNull(parseObject(entry.replace("allowed_restricted", "blocked")).toPhoto())
        assertNull(parseObject(entry.replace("sensitive", "prohibited")).toPhoto())
        assertNull(parseObject(entry.replace("ready", "deleted")).toPhoto())
        assertFails { parseObject(entry.replace("ready", "surprise")).toPhoto() }
        assertFails { parseObject(entry.replace("sensitive", "surprise")).toPhoto() }
        assertEquals("https://media.example.invalid/signed", signedUrl("https://media.example.invalid/signed"))
        for (url in listOf("http://example.invalid/a", "//example.invalid/a", "https://demo@example.invalid/a", "https://example.invalid/a#f")) {
            assertFails { signedUrl(url) }
        }
    }
}

private val moment = Instant.parse("2026-11-24T12:00:00Z")
private val photo = Photo("24bcbbad-548e-4420-94e0-80d072df1365", warning = true, state = PhotoState.Ready)

private fun threePhotos(processing: String, moderation: String = "pending"): List<Photo> {
    val items = (1..3).joinToString(",") { number ->
        val id = photo.id.dropLast(1) + number
        """{"id":"$id","processing_state":"$processing","moderation_state":"$moderation","sensitivity":"unknown"}"""
    }
    return parseObject("""{"media":[$items]}""").photos()
}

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
    var atQuota = false
    val removed = mutableListOf<String>()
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
        if (atQuota) throw AuthApiError(409, "MEDIA_QUOTA_EXCEEDED", null)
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
    override suspend fun remove(owner: String, photoId: String) { removed += photoId }
}
