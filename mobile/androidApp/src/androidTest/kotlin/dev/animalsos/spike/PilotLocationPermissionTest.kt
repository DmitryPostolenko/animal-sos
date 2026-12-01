package dev.animalsos.spike

import android.Manifest.permission.ACCESS_FINE_LOCATION
import android.accessibilityservice.AccessibilityServiceInfo
import android.content.pm.PackageManager
import android.os.Build
import android.view.accessibility.AccessibilityNodeInfo
import androidx.compose.ui.semantics.SemanticsProperties
import androidx.compose.ui.test.hasTestTag
import androidx.compose.ui.test.junit4.v2.createAndroidComposeRule
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollTo
import androidx.compose.ui.test.performTextReplacement
import androidx.test.platform.app.InstrumentationRegistry
import animalsos.location.LocationResult
import dev.animalsos.spike.location.AndroidLocationProvider
import kotlinx.coroutines.CoroutineStart
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.async
import kotlinx.coroutines.cancelAndJoin
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withContext
import kotlinx.coroutines.yield
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Assume.assumeTrue
import org.junit.Rule
import org.junit.Test
import kotlin.math.abs

class PilotLocationPermissionTest {
    @get:Rule
    val compose = createAndroidComposeRule<MainActivity>()

    private val instrumentation get() = InstrumentationRegistry.getInstrumentation()
    private val automation get() = instrumentation.uiAutomation

    @Test
    fun decliningPermissionStillAllowsManualPointConfirmation() {
        openLocationStep()
        tap("use_location")
        choosePermission("permission_deny_button")
        await("location_unavailable")
        fill("latitude_input", "0.0053")
        fill("longitude_input", "0.0058")
        tap("confirm_location")
        await("location_confirmed")
    }

    @Test
    fun disabledLocationKeepsTheConfirmedManualPoint() {
        openLocationStep()
        fill("latitude_input", "0.0053")
        fill("longitude_input", "0.0058")
        tap("confirm_location")
        await("location_confirmed")
        tap("use_location")
        grantLocationPermission()
        await("location_unavailable")
        assertTrue(instrumentation.targetContext.checkSelfPermission(ACCESS_FINE_LOCATION) == PackageManager.PERMISSION_GRANTED)
        assertTrue(near("latitude_input", 0.0053) && near("longitude_input", 0.0058))
        await("location_confirmed")
    }

    @Test
    fun grantingPermissionProposesOneFixAndLeavesConfirmationToTheReporter() {
        openLocationStep()
        tap("use_location")
        grantLocationPermission()
        // DEMO fix injected on the dedicated emulator while this method is running.
        compose.waitUntil(20_000) {
            near("latitude_input", 0.0052) && near("longitude_input", 0.0057)
        }
        node("location_confirmed").assertDoesNotExist()
        tap("confirm_location")
        await("location_confirmed")
        fill("latitude_input", "0.0053")
        node("location_confirmed").assertDoesNotExist()
        tap("confirm_location")
        await("location_confirmed")
    }

    @Test
    fun cancelledPermissionWaitCanRetryAndIgnoresTheOldCallback() {
        assumeLocationProbe()
        assertFalse(instrumentation.targetContext.checkSelfPermission(ACCESS_FINE_LOCATION) == PackageManager.PERMISSION_GRANTED)
        val requests = mutableListOf<Int>()
        lateinit var provider: AndroidLocationProvider
        compose.activityRule.scenario.onActivity { activity ->
            provider = AndroidLocationProvider(activity) { _, code -> requests.add(code) }
        }
        runBlocking {
            withContext(Dispatchers.Main) {
                val first = async(start = CoroutineStart.UNDISPATCHED) { provider.currentLocation() }
                assertEquals(1, requests.size)
                provider.cancel()
                first.cancelAndJoin()

                val second = async(start = CoroutineStart.UNDISPATCHED) { provider.currentLocation() }
                try {
                    assertEquals(2, requests.distinct().size)
                    provider.onPermissionResult(requests.first())
                    yield()
                    assertFalse(second.isCompleted)
                    provider.onPermissionResult(requests.last())
                    assertEquals(LocationResult.Unavailable, second.await())
                } finally {
                    second.cancel()
                }
            }
        }
    }

    private fun assumeLocationProbe() {
        assumeTrue(InstrumentationRegistry.getArguments().getString("pilotLocationProbe") == "true")
    }

    private fun openLocationStep() {
        assumeLocationProbe()
        val service = automation.serviceInfo
        service.flags = service.flags or AccessibilityServiceInfo.FLAG_REPORT_VIEW_IDS
        automation.serviceInfo = service
        await("draft_saved")
        node("draft_location_tab").performClick()
        await("use_location")
        check(permissionButton("permission_deny_button") == null) { "Unexpected permission prompt before requesting location" }
    }

    private fun grantLocationPermission() {
        val buttonId = if (Build.VERSION.SDK_INT < Build.VERSION_CODES.Q) {
            "permission_allow_button"
        } else {
            "permission_allow_foreground_only_button"
        }
        choosePermission(buttonId)
    }

    private fun choosePermission(buttonId: String) {
        compose.waitUntil(10_000) { permissionButton(buttonId) != null }
        assertTrue(checkNotNull(permissionButton(buttonId)).performAction(AccessibilityNodeInfo.ACTION_CLICK))
    }

    private fun permissionButton(buttonId: String): AccessibilityNodeInfo? {
        val root = automation.rootInActiveWindow ?: return null
        val pkg = root.packageName ?: return null
        return root.findAccessibilityNodeInfosByViewId("$pkg:id/$buttonId").firstOrNull()
    }

    private fun near(tag: String, expected: Double): Boolean =
        node(tag).fetchSemanticsNode().config[SemanticsProperties.EditableText].text.toDoubleOrNull()
            ?.let { abs(it - expected) < 0.000001 } == true

    private fun await(tag: String) = compose.waitUntil(10_000) {
        compose.onAllNodes(hasTestTag(tag)).fetchSemanticsNodes().isNotEmpty()
    }

    private fun node(tag: String) = compose.onNodeWithTag(tag)
    private fun tap(tag: String) = node(tag).performScrollTo().performClick()
    private fun fill(tag: String, value: String) = node(tag).performScrollTo().performTextReplacement(value)
}
