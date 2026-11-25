package dev.animalsos.spike

import android.Manifest
import android.content.Intent
import android.content.pm.PackageManager
import androidx.test.platform.app.InstrumentationRegistry
import animalsos.push.PushAvailability
import com.google.firebase.FirebaseApp
import com.google.firebase.messaging.FirebaseMessaging
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class PushConfigurationTest {
    private val application: AnimalSosApplication
        get() = InstrumentationRegistry.getInstrumentation().targetContext.applicationContext as AnimalSosApplication

    @Test
    fun notificationTapConsumesOnlyTheTypedNotificationId() {
        val id = "AAAAAAAA-AAAA-4AAA-8AAA-AAAAAAAAAAAA"
        val intent = Intent().putExtra("notification_id", id).putExtra("case_id", "ignored")
        assertEquals(id.lowercase(), consumePushId(intent))
        assertNull(consumePushId(intent))
        assertNull(consumePushId(Intent().putExtra("notification_id", 123)))
        assertNull(consumePushId(Intent().putExtra("case_id", id)))
        assertNull(consumePushId(Intent().putExtra("notification_id", "DEMO-invalid")))
    }

    @Test
    fun unconfiguredAvailabilityLeavesFirebaseUninitialized() {
        val app = application
        assertTrue(FirebaseApp.getApps(app).isEmpty())
        assertEquals(PushAvailability.NotConfigured, app.pushRegistration.availability())
        assertTrue(FirebaseApp.getApps(app).isEmpty())
    }

    @Test
    fun installedAppLinksMessagingWithAutomaticSetupDisabled() {
        val app = application
        val messagingClass = FirebaseMessaging::class.java
        assertEquals(messagingClass, Class.forName(messagingClass.name, false, app.classLoader))

        val packageInfo = app.packageManager.getPackageInfo(
            app.packageName,
            PackageManager.GET_META_DATA or PackageManager.GET_PROVIDERS or
                PackageManager.MATCH_DISABLED_COMPONENTS or PackageManager.GET_PERMISSIONS,
        )
        val metadata = checkNotNull(packageInfo.applicationInfo?.metaData)
        assertFalse(metadata.getBoolean("firebase_messaging_auto_init_enabled", true))
        assertFalse(metadata.getBoolean("firebase_analytics_collection_enabled", true))
        assertFalse(metadata.getBoolean("firebase_data_collection_default_enabled", true))
        assertTrue(packageInfo.providers.orEmpty().none {
            it.name == "com.google.firebase.provider.FirebaseInitProvider"
        })
        assertTrue(Manifest.permission.POST_NOTIFICATIONS in packageInfo.requestedPermissions.orEmpty())
    }
}
