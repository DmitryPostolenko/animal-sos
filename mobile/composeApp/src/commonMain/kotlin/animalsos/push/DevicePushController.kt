package animalsos.push

import animalsos.auth.AuthApiError
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch
import kotlinx.coroutines.suspendCancellableCoroutine
import kotlinx.coroutines.withTimeoutOrNull
import kotlin.coroutines.resume

internal interface DeviceApi {
    suspend fun registerDevice(owner: String, installation: String, platform: String, token: String, locale: String): String
    suspend fun removeDevice(owner: String, binding: String)
}

internal enum class PushStatus { Unconfigured, Off, Busy, On, Denied, Failed, RemovalFailed }

// Store intent and the server binding ID across restarts. Provider tokens stay in the SDK.
private data class Preference(val owner: String, val binding: String?, val removing: Boolean, val contacted: Boolean) {
    fun encode(): String {
        val action = when {
            removing -> "remove"
            contacted -> "register"
            else -> "enable"
        }
        return listOf(owner, binding.orEmpty(), action).joinToString("|")
    }

    companion object {
        fun read(value: String?): Preference? {
            val parts = value?.split('|') ?: return null
            if (parts.size != 3 || parts[2] !in setOf("enable", "register", "remove")) return null
            return Preference(parts[0], parts[1].ifEmpty { null }, parts[2] == "remove", parts[2] != "enable")
        }
    }
}

internal class DevicePushController(
    private val api: DeviceApi,
    private val native: PushRegistration,
    private val scope: CoroutineScope,
    private val installation: () -> String,
    private val platform: String,
    private val locale: String,
    private val currentOwner: () -> String?,
) {
    private val mutableStatus = MutableStateFlow(PushStatus.Off)
    val status = mutableStatus.asStateFlow()
    private var preference = Preference.read(native.readPreference())
    private var owner: String? = null
    private var work: Job? = null
    private var refreshPending = false

    fun sessionChanged(id: String?) {
        if (owner != id) {
            work?.cancel()
            work = null
            refreshPending = false
        }
        owner = id
        if (preference != null && preference?.owner != id) {
            save(null)
            native.stop()
        }
        mutableStatus.value = idleStatus()
        refresh()
    }

    fun refresh() {
        val saved = preference ?: return
        if (saved.owner != currentOwner() || saved.owner != owner) return
        if (work?.isActive == true) {
            refreshPending = true
            return
        }
        synchronize(saved, prompt = false)
    }

    fun enable(id: String) {
        if (id != owner || id != currentOwner() || work?.isActive == true ||
            native.availability() != PushAvailability.ConfigurationPresent) return
        val saved = Preference(id, preference?.binding, removing = false, contacted = preference?.contacted == true)
        save(saved)
        synchronize(saved, prompt = true)
    }

    fun disable(id: String) {
        val saved = preference ?: return
        if (saved.owner != id || id != currentOwner() || work?.isActive == true) return
        if (!saved.contacted) {
            native.stop()
            finishRemoval(PushStatus.Off)
            return
        }
        val removal = saved.copy(removing = true)
        save(removal)
        synchronize(removal, prompt = false)
    }

    private fun synchronize(saved: Preference, prompt: Boolean) {
        mutableStatus.value = PushStatus.Busy
        work = scope.launch {
            try {
                reconcile(saved, prompt)
            } catch (canceled: CancellationException) {
                throw canceled
            } catch (_: Exception) {
                ensureOwner(saved.owner)
                mutableStatus.value = if (preference?.removing == true) PushStatus.RemovalFailed else PushStatus.Failed
            }
            if (refreshPending) {
                refreshPending = false
                work = null
                refresh()
            }
        }
    }

    private suspend fun reconcile(saved: Preference, prompt: Boolean) {
        var removing = saved
        var result = PushStatus.Off
        if (!saved.removing) {
            try {
                register(saved, prompt)
                mutableStatus.value = PushStatus.On
                return
            } catch (denied: PermissionDenied) {
                ensureOwner(saved.owner)
                native.stop()
                if (!saved.contacted) {
                    finishRemoval(PushStatus.Denied)
                    return
                }
                removing = saved.copy(removing = true)
                save(removing)
                // A prior POST may have committed with its response lost. Keep removal pending.
                if (saved.binding == null) throw denied
                result = PushStatus.Denied
            }
        }
        val binding = removing.binding ?: register(removing, prompt = false)
        if (result != PushStatus.Denied) native.stop()
        remove(removing.owner, binding)
        finishRemoval(result)
    }

    private suspend fun register(saved: Preference, prompt: Boolean): String {
        val token = withTimeoutOrNull(60_000) { token(prompt) } ?: error("Push token unavailable")
        ensureOwner(saved.owner)
        save(saved.copy(contacted = true))
        val binding = api.registerDevice(saved.owner, installation(), platform, token, locale)
        ensureOwner(saved.owner)
        save(saved.copy(binding = binding, contacted = true))
        return binding
    }

    private suspend fun ensureOwner(owner: String) {
        currentCoroutineContext().ensureActive()
        if (currentOwner() != owner) throw CancellationException("Push registration owner changed")
    }

    private suspend fun remove(owner: String, binding: String) {
        try {
            api.removeDevice(owner, binding)
        } catch (error: AuthApiError) {
            if (error.status != 404) throw error
        }
        ensureOwner(owner)
    }

    private fun finishRemoval(result: PushStatus) {
        save(null)
        mutableStatus.value = result
    }

    private fun save(value: Preference?) {
        native.savePreference(value?.encode())
        preference = value
    }

    private fun idleStatus() = if (native.availability() == PushAvailability.NotConfigured) {
        PushStatus.Unconfigured
    } else PushStatus.Off

    private suspend fun token(prompt: Boolean): String = suspendCancellableCoroutine { continuation ->
        native.requestToken(prompt, object : PushTokenCallback {
            override fun received(token: String) {
                if (continuation.isActive) {
                    if (token.isBlank() || token.length > 4096) unavailable() else continuation.resume(token)
                }
            }
            override fun denied() {
                if (continuation.isActive) continuation.resumeWith(Result.failure(PermissionDenied()))
            }
            override fun unavailable() {
                if (continuation.isActive) continuation.resumeWith(Result.failure(IllegalStateException()))
            }
        })
    }

    private class PermissionDenied : Exception()
}
