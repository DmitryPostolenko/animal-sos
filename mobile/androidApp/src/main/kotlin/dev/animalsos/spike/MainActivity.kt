package dev.animalsos.spike

import android.Manifest
import android.content.Intent
import android.content.pm.PackageManager
import android.os.Build
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import animalsos.App
import animalsos.map.MapPreviewMode
import animalsos.location.ManualOnlyLocationProvider
import animalsos.push.pushNotificationId
import dev.animalsos.spike.location.AndroidLocationProvider

internal fun consumePushId(intent: Intent): String? {
    val id = intent.getStringExtra("notification_id") ?: return null
    intent.removeExtra("notification_id")
    return pushNotificationId(id)
}

private const val NOTIFICATION_PERMISSION_REQUEST = 100

internal data class DeploymentMapModes(val report: MapPreviewMode, val nearby: MapPreviewMode = report)

class MainActivity : ComponentActivity() {
    private val deviceLocation = if (nativeLocationEnabled) AndroidLocationProvider(this) else null
    private val app get() = application as AnimalSosApplication
    private val askPermission: () -> Unit = {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            requestPermissions(arrayOf(Manifest.permission.POST_NOTIFICATIONS), NOTIFICATION_PERMISSION_REQUEST)
        }
    }

    @Suppress("OVERRIDE_DEPRECATION", "DEPRECATION")
    override fun onRequestPermissionsResult(
        requestCode: Int,
        permissions: Array<String>,
        grantResults: IntArray,
    ) {
        super.onRequestPermissionsResult(requestCode, permissions, grantResults)
        when (requestCode) {
            NOTIFICATION_PERMISSION_REQUEST ->
                app.pushRegistration.permissionResult(grantResults.firstOrNull() == PackageManager.PERMISSION_GRANTED)
            else -> deviceLocation?.onPermissionResult(requestCode)
        }
    }

    @Suppress("OVERRIDE_DEPRECATION", "DEPRECATION")
    override fun onActivityResult(requestCode: Int, resultCode: Int, data: Intent?) {
        if (!app.photoPicker.onResult(requestCode, resultCode, data)) {
            super.onActivityResult(requestCode, resultCode, data)
        }
    }

    override fun onDestroy() {
        if (isFinishing) app.photoPicker.abandon()
        app.pushRegistration.detach(askPermission)
        super.onDestroy()
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        setIntent(intent)
        openNotification(intent)
    }

    private fun openNotification(intent: Intent) {
        consumePushId(intent)?.let(app.appController::pushTapped)
    }

    override fun onStart() {
        super.onStart()
        (application as AnimalSosApplication).appController.onForeground()
    }

    override fun onResume() {
        super.onResume()
        (application as AnimalSosApplication).appController.setChatForeground(true)
        app.photoPicker.resume(this)
    }

    override fun onPause() {
        app.photoPicker.pause(this)
        (application as AnimalSosApplication).appController.setChatForeground(false)
        super.onPause()
    }

    override fun onStop() {
        deviceLocation?.cancel()
        super.onStop()
    }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        app.pushRegistration.askPermission = askPermission
        openNotification(intent)
        enableEdgeToEdge()
        val modes = app.deploymentMapModes(intent)
        val controller = (application as AnimalSosApplication).appController
        val locationProvider = deviceLocation ?: ManualOnlyLocationProvider
        setContent {
            App(controller = controller, mapMode = modes.report, locationProvider = locationProvider, nearbyMapMode = modes.nearby)
        }
    }
}
