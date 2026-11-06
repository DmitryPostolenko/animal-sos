package dev.animalsos.spike

import android.content.pm.PackageManager
import android.net.ConnectivityManager
import androidx.test.platform.app.InstrumentationRegistry
import animalsos.support.SupportBillingAvailability
import com.android.billingclient.api.BillingClient
import com.android.billingclient.api.PendingPurchasesParams
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Assume.assumeTrue
import org.junit.Test

class BillingFoundationTest {
    private val application: AnimalSosApplication
        get() = InstrumentationRegistry.getInstrumentation().targetContext.applicationContext as AnimalSosApplication

    @Test
    fun hostKeepsSupportDisabled() {
        assertEquals(SupportBillingAvailability.Disabled, application.supportBilling.availability())
    }

    @Test
    fun nativeClientCanBeCreatedAndDisposedWithoutConnecting() {
        assumeTrue(
            "Opt in with -e billingSdkProbe true on a dedicated offline emulator.",
            InstrumentationRegistry.getArguments().getString("billingSdkProbe") == "true",
        )
        val connectivity = application.getSystemService(ConnectivityManager::class.java)
        assertNull("Run the SDK probe on an emulator with networking disabled.", connectivity.activeNetwork)

        val client = BillingClient.newBuilder(application)
            .setListener { _, _ -> }
            .enablePendingPurchases(PendingPurchasesParams.newBuilder().enableOneTimeProducts().build())
            .build()

        try {
            assertEquals(BillingClient.ConnectionState.DISCONNECTED, client.connectionState)
            assertFalse(client.isReady)
        } finally {
            client.endConnection()
        }
    }

    @Test
    fun installedAppDeclaresBillingSdkVersionAndPermission() {
        val app = application
        val packageInfo = app.packageManager.getPackageInfo(
            app.packageName,
            PackageManager.GET_META_DATA or PackageManager.GET_PERMISSIONS,
        )
        val metadata = checkNotNull(packageInfo.applicationInfo?.metaData)
        assertEquals("9.1.0", metadata.getString("com.google.android.play.billingclient.version"))
        assertTrue("com.android.vending.BILLING" in packageInfo.requestedPermissions.orEmpty())
    }
}
