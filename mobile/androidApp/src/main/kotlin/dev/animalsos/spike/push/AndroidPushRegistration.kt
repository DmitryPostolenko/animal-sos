package dev.animalsos.spike.push

import android.Manifest
import android.app.Application
import android.app.NotificationManager
import android.content.Context
import android.content.pm.PackageManager
import android.os.Build
import animalsos.push.PushAvailability
import animalsos.push.PushRegistration
import animalsos.push.PushTokenCallback
import com.google.android.gms.tasks.Task
import com.google.firebase.FirebaseApp
import com.google.firebase.FirebaseOptions
import com.google.firebase.messaging.FirebaseMessaging

internal class AndroidPushRegistration(private val application: Application) : PushRegistration {
    private val preferences = application.getSharedPreferences("device-push", Context.MODE_PRIVATE)
    private var pending: PushTokenCallback? = null
    private var deletion: Task<Void>? = null
    private var generation = 0
    var askPermission: (() -> Unit)? = null

    override fun availability(): PushAvailability =
        if (FirebaseOptions.fromResource(application) != null || configured()) PushAvailability.ConfigurationPresent
        else PushAvailability.NotConfigured

    override fun requestToken(prompt: Boolean, callback: PushTokenCallback) {
        val previous = deletion
        if (previous != null && !previous.isComplete) {
            val request = generation
            previous.addOnCompleteListener { if (request == generation) requestToken(prompt, callback) }
            return
        }
        if (availability() == PushAvailability.NotConfigured) return callback.unavailable()
        if (Build.VERSION.SDK_INT >= 33 &&
            application.checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS) != PackageManager.PERMISSION_GRANTED) {
            val ask = askPermission
            if (prompt && ask != null) {
                pending = callback
                ask()
            } else callback.denied()
            return
        }
        val notifications = application.getSystemService(NotificationManager::class.java) ?: return callback.unavailable()
        if (!notifications.areNotificationsEnabled()) return callback.denied()
        if (!configured() && FirebaseApp.initializeApp(application) == null) return callback.unavailable()
        FirebaseMessaging.getInstance().token.addOnCompleteListener { task ->
            if (task.isSuccessful && !task.result.isNullOrBlank()) callback.received(task.result) else callback.unavailable()
        }
    }

    fun permissionResult(granted: Boolean) {
        val callback = pending ?: return
        pending = null
        if (granted) requestToken(false, callback) else callback.denied()
    }

    fun detach(ask: () -> Unit) {
        if (askPermission !== ask) return
        askPermission = null
        pending?.unavailable()
        pending = null
    }

    override fun stop() {
        generation++
        pending = null
        application.getSystemService(NotificationManager::class.java)?.cancelAll()
        if (configured()) deletion = FirebaseMessaging.getInstance().deleteToken()
    }

    override fun readPreference(): String? = preferences.getString("registration", null)

    override fun savePreference(value: String?) {
        preferences.edit().putString("registration", value).apply()
    }

    private fun configured() = FirebaseApp.getApps(application).any { it.name == FirebaseApp.DEFAULT_APP_NAME }
}
