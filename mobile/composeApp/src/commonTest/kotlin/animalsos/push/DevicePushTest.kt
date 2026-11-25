package animalsos.push

import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNull
import kotlin.test.assertTrue

@OptIn(ExperimentalCoroutinesApi::class)
class DevicePushTest {
    @Test
    fun optInRotationRemovalRetryAndRestartUseTheSameAccountAndInstallation() = runTest {
        val native = DemoRegistration()
        val api = DemoDevices()
        val push = demoController(api, native, backgroundScope)
        push.sessionChanged("first")
        assertTrue(native.prompts.isEmpty())
        push.enable("first")
        runCurrent()
        assertEquals(listOf(true), native.prompts)
        native.callback.received("DEMO-first")
        runCurrent()
        assertEquals(PushStatus.On, push.status.value)
        assertFalse(native.readPreference().orEmpty().contains("DEMO-first"))

        val restored = demoController(api, native, backgroundScope)
        restored.sessionChanged("first")
        runCurrent()
        assertEquals(false, native.prompts.last())
        native.callback.received("DEMO-rotated")
        runCurrent()
        assertEquals(listOf("DEMO-first", "DEMO-rotated"), api.tokens)
        api.failRemoval = true
        restored.disable("first")
        runCurrent()
        assertEquals(PushStatus.RemovalFailed, restored.status.value)
        api.failRemoval = false
        val retry = demoController(api, native, backgroundScope)
        retry.sessionChanged("first")
        runCurrent()
        assertEquals(PushStatus.Off, retry.status.value)
        assertEquals(2, api.removals)
        assertNull(native.readPreference())
        assertEquals(2, native.prompts.size)
    }

    @Test
    fun uncertainRegistrationIsRecoveredBeforeDelete() = runTest {
        val native = DemoRegistration()
        val api = DemoDevices().also { it.loseReply = true }
        val push = DevicePushController(api, native, backgroundScope, { "installation" }, "android", "bg") { "first" }
        push.sessionChanged("first")
        push.enable("first")
        runCurrent()
        native.callback.received("DEMO-token")
        runCurrent()
        assertEquals(PushStatus.Failed, push.status.value)
        push.disable("first")
        runCurrent()
        native.callback.received("DEMO-token")
        runCurrent()
        assertEquals(PushStatus.Off, push.status.value)
        assertEquals(listOf(true, false), native.prompts)
        assertEquals(1, api.removals)
    }

    @Test
    fun lateTokenCannotBindAfterOwnerChangeAndDeniedPermissionNeverPosts() = runTest {
        var owner: String? = "first"
        val native = DemoRegistration()
        val api = DemoDevices()
        val push = DevicePushController(api, native, backgroundScope, { "installation" }, "android", "bg") { owner }
        push.sessionChanged(owner)
        push.enable("first")
        runCurrent()
        val stale = native.callback
        owner = "second"
        push.sessionChanged(owner)
        stale.received("DEMO-stale")
        push.refresh()
        runCurrent()
        assertNull(native.readPreference())
        assertTrue(api.tokens.isEmpty())
        push.enable("second")
        runCurrent()
        native.callback.denied()
        runCurrent()
        assertEquals(PushStatus.Denied, push.status.value)
        assertTrue(api.tokens.isEmpty())
        assertNull(native.readPreference())
    }

    @Test
    fun pushIdentifiersAreValidatedAndForegroundDeliveryIsDeduplicated() {
        val links = PushLinks()
        links.tapped("https://example.invalid/cases/private")
        assertNull(links.pending.value)
        val id = "AAAAAAAA-AAAA-4AAA-8AAA-AAAAAAAAAAAA"
        assertTrue(links.shouldRefresh(id))
        assertFalse(links.shouldRefresh(id.lowercase()))
        links.tapped(id)
        assertEquals(id.lowercase(), links.pending.value)
        links.consume(id.lowercase())
        assertNull(links.pending.value)
    }
}

private fun demoController(api: DemoDevices, native: DemoRegistration, scope: CoroutineScope) =
    DevicePushController(api, native, scope, { "installation" }, "android", "bg") { "first" }

private class DemoRegistration : PushRegistration {
    lateinit var callback: PushTokenCallback
    val prompts = mutableListOf<Boolean>()
    private var saved: String? = null
    override fun availability() = PushAvailability.ConfigurationPresent
    override fun requestToken(prompt: Boolean, callback: PushTokenCallback) {
        prompts += prompt
        this.callback = callback
    }
    override fun stop() = Unit
    override fun readPreference() = saved
    override fun savePreference(value: String?) { saved = value }
}

private class DemoDevices : DeviceApi {
    val tokens = mutableListOf<String>()
    var removals = 0
    var failRemoval = false
    var loseReply = false
    override suspend fun registerDevice(owner: String, installation: String, platform: String, token: String, locale: String): String {
        assertEquals(listOf("first", "installation", "android", "bg"), listOf(owner, installation, platform, locale))
        tokens += token
        if (loseReply) {
            loseReply = false
            error("DEMO lost response")
        }
        return "binding"
    }
    override suspend fun removeDevice(owner: String, binding: String) {
        assertEquals("first", owner)
        assertEquals("binding", binding)
        removals++
        if (failRemoval) error("DEMO offline")
    }
}
