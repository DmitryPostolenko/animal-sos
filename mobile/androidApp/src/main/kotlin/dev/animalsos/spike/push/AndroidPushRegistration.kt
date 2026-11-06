package dev.animalsos.spike.push

import android.app.Application
import animalsos.push.PushAvailability
import animalsos.push.PushRegistration
import com.google.firebase.FirebaseApp

internal class AndroidPushRegistration(
    private val application: Application,
) : PushRegistration {
    override fun availability(): PushAvailability =
        if (FirebaseApp.getApps(application).any { it.name == FirebaseApp.DEFAULT_APP_NAME }) {
            PushAvailability.ConfigurationPresent
        } else {
            PushAvailability.NotConfigured
        }
}
