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

internal class AndroidLocationProvider(private val activity: ComponentActivity) : LocationProvider {
    private var request: Job? = null
    private var permissionResult: CompletableDeferred<Boolean>? = null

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

    fun onPermissionResult() {
        val result = permissionResult
        permissionResult = null
        result?.complete(hasPrecisePermission())
    }

    private fun hasPrecisePermission(): Boolean =
        ContextCompat.checkSelfPermission(activity, ACCESS_FINE_LOCATION) == PackageManager.PERMISSION_GRANTED

    private suspend fun askPermission(): Boolean {
        if (permissionResult != null) return false
        val result = CompletableDeferred<Boolean>()
        permissionResult = result
        try {
            activity.requestPermissions(arrayOf(ACCESS_FINE_LOCATION, ACCESS_COARSE_LOCATION), PermissionRequest)
        } catch (error: RuntimeException) {
            permissionResult = null
            throw error
        }
        return result.await()
    }

    @SuppressLint("MissingPermission")
    private suspend fun readFix(manager: LocationManager, provider: String): LocationResult =
        suspendCancellableCoroutine { continuation ->
            val signal = CancellationSignal()
            continuation.invokeOnCancellation { signal.cancel() }
            LocationManagerCompat.getCurrentLocation(manager, provider, signal, ContextCompat.getMainExecutor(activity)) { fix ->
                val point = fix?.let { GeoPoint.create(it.latitude, it.longitude) }
                val accuracy = fix?.takeIf { it.hasAccuracy() }?.accuracy?.toDouble()
                    ?.takeIf { it.isFinite() && it >= 0.0 }
                continuation.resume(point?.let { LocationResult.Found(it, accuracy) } ?: LocationResult.Unavailable)
            }
        }

    companion object {
        const val PermissionRequest = 101
        private const val FixTimeoutMillis = 12_000L
    }
}
