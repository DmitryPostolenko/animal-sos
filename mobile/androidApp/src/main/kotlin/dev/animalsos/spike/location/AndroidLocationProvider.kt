package dev.animalsos.spike.location

import android.Manifest.permission.ACCESS_COARSE_LOCATION
import android.Manifest.permission.ACCESS_FINE_LOCATION
import android.annotation.SuppressLint
import android.content.pm.PackageManager
import android.location.LocationManager
import android.os.CancellationSignal
import androidx.activity.ComponentActivity
import androidx.core.content.ContextCompat
import androidx.core.location.LocationManagerCompat
import androidx.lifecycle.Lifecycle
import animalsos.location.GeoPoint
import animalsos.location.LocationProvider
import animalsos.location.LocationResult
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.Job
import kotlinx.coroutines.job
import kotlinx.coroutines.suspendCancellableCoroutine
import kotlinx.coroutines.withTimeoutOrNull
import kotlin.coroutines.coroutineContext
import kotlin.coroutines.resume

internal class AndroidLocationProvider(
    private val activity: ComponentActivity,
    private val requestPermissions: (Array<String>, Int) -> Unit = activity::requestPermissions,
) : LocationProvider {
    private var request: Job? = null
    private var permissionResult: CompletableDeferred<Boolean>? = null
    private var permissionRequestCode = FirstPermissionRequest - 1

    override suspend fun currentLocation(): LocationResult {
        if (request != null || !activity.lifecycle.currentState.isAtLeast(Lifecycle.State.STARTED)) {
            return LocationResult.Unavailable
        }
        request = coroutineContext.job
        return try {
            if (!hasPrecisePermission() && !askPermission()) return LocationResult.Unavailable
            if (!hasPrecisePermission()) return LocationResult.Unavailable
            val manager = activity.getSystemService(LocationManager::class.java) ?: return LocationResult.Unavailable
            val provider = LocationManager.GPS_PROVIDER
            if (!manager.isProviderEnabled(provider)) return LocationResult.Unavailable
            withTimeoutOrNull(FixTimeoutMillis) { readFix(manager, provider) } ?: LocationResult.Unavailable
        } catch (_: SecurityException) {
            LocationResult.Unavailable
        } catch (_: IllegalArgumentException) {
            LocationResult.Unavailable
        } finally {
            request = null
        }
    }

    fun cancel() {
        request?.cancel()
    }

    fun onPermissionResult(requestCode: Int) {
        if (requestCode == permissionRequestCode) permissionResult?.complete(hasPrecisePermission())
    }

    private fun hasPrecisePermission(): Boolean =
        ContextCompat.checkSelfPermission(activity, ACCESS_FINE_LOCATION) == PackageManager.PERMISSION_GRANTED

    private suspend fun askPermission(): Boolean {
        val result = CompletableDeferred<Boolean>()
        permissionResult = result
        return try {
            requestPermissions(arrayOf(ACCESS_FINE_LOCATION, ACCESS_COARSE_LOCATION), ++permissionRequestCode)
            result.await()
        } finally {
            permissionResult = null
        }
    }

    @SuppressLint("MissingPermission")
    private suspend fun readFix(manager: LocationManager, provider: String): LocationResult =
        suspendCancellableCoroutine { continuation ->
            val signal = CancellationSignal()
            continuation.invokeOnCancellation { signal.cancel() }
            LocationManagerCompat.getCurrentLocation(manager, provider, signal, ContextCompat.getMainExecutor(activity)) { fix ->
                // The platform callback is one-shot. CancellableContinuation handles a concurrent cancel and resume.
                if (!continuation.isActive) return@getCurrentLocation
                val point = fix?.let { GeoPoint.create(it.latitude, it.longitude) }
                val accuracy = fix?.takeIf { it.hasAccuracy() }?.accuracy?.toDouble()
                    ?.takeIf { it.isFinite() && it >= 0.0 }
                continuation.resume(point?.let { LocationResult.Found(it, accuracy) } ?: LocationResult.Unavailable)
            }
        }

    private companion object {
        const val FirstPermissionRequest = 101
        const val FixTimeoutMillis = 12_000L
    }
}
