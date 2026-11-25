package dev.animalsos.spike.push

import android.os.Handler
import android.os.Looper
import com.google.firebase.messaging.FirebaseMessagingService
import com.google.firebase.messaging.RemoteMessage
import dev.animalsos.spike.AnimalSosApplication

class AnimalMessagingService : FirebaseMessagingService() {
    override fun onNewToken(token: String) {
        // Read the SDK's current token only after the account and opt-in have been restored.
        Handler(Looper.getMainLooper()).post { (application as AnimalSosApplication).appController.pushTokenChanged() }
    }

    override fun onMessageReceived(message: RemoteMessage) {
        val id = message.data["notification_id"] ?: return
        Handler(Looper.getMainLooper()).post { (application as AnimalSosApplication).appController.pushReceived(id) }
    }
}
