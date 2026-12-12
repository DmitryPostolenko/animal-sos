package dev.animalsos.spike

import androidx.compose.ui.test.assertIsNotEnabled
import androidx.compose.ui.test.assertTextEquals
import androidx.compose.ui.test.hasTestTag
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.junit4.v2.createAndroidComposeRule
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollTo
import androidx.compose.ui.test.performTextReplacement
import androidx.test.platform.app.InstrumentationRegistry
import java.net.HttpURLConnection
import java.net.URI
import java.net.URLEncoder
import java.util.UUID
import org.json.JSONObject
import org.junit.Assume.assumeTrue
import org.junit.Rule
import org.junit.Test

class LocalEmailSignInTest {
    @get:Rule
    val compose = createAndroidComposeRule<MainActivity>()

    @Test
    fun mailpitCodeAttachesTheExistingDraftAndLogoutPurgesIt() {
        assumeTrue(InstrumentationRegistry.getArguments().getString("authLocalProbe") == "true")
        val port = InstrumentationRegistry.getArguments().getString("authMailpitPort")?.toInt() ?: 18025
        val address = "demo-android-${UUID.randomUUID()}@example.invalid"
        waitFor("draft_saved")
        node("draft_details_tab").performClick()
        node("draft_description").performScrollTo().performTextReplacement("DEMO sign-in draft")
        waitFor("draft_saved")

        signIn(address, port)
        chooseReportOnly()

        waitForAccountButton()
        waitFor("draft_saved")
        node("draft_description").performScrollTo().assertTextEquals("DEMO sign-in draft")
        node("draft_review_required").performScrollTo()
        compose.activityRule.scenario.recreate()
        waitForAccountButton()
        waitFor("draft_saved")
        node("draft_details_tab").performClick()
        node("draft_description").performScrollTo().assertTextEquals("DEMO sign-in draft")

        node("auth_account_action").performClick()
        node("auth_sign_out").performScrollTo().performClick()
        waitFor("draft_saved")
        node("draft_description").performScrollTo().assertTextEquals("")
    }

    @Test
    fun newVolunteerClaimsAnOrdinaryCaseAfterChoosingBoth() {
        val arguments = InstrumentationRegistry.getArguments()
        assumeTrue(arguments.getString("pilotOnboardingProbe") == "true")
        val port = arguments.getString("authMailpitPort")?.toInt() ?: 18025
        val caseId = checkNotNull(arguments.getString("pilotOrdinaryCaseId"))
        val regionId = checkNotNull(arguments.getString("pilotRegionId"))
        signIn("demo-android-volunteer-${UUID.randomUUID()}@example.invalid", port)

        waitFor("auth_pilot_both")
        node("auth_pilot_both").performScrollTo().performClick()
        node("auth_pilot_save").performScrollTo().assertIsNotEnabled()
        node("responder_region_picker").performScrollTo().performClick()
        waitFor("responder_region_$regionId")
        node("responder_region_$regionId").performScrollTo().performClick()
        node("responder_latitude").performScrollTo().performTextReplacement("0.002")
        node("responder_longitude").performScrollTo().performTextReplacement("0.007")
        node("responder_radius").performScrollTo().performTextReplacement("2")

        node("auth_pilot_request_help").performScrollTo().performClick()
        node("responder_latitude").assertDoesNotExist()
        node("auth_pilot_both").performScrollTo().performClick()
        node("responder_latitude").performScrollTo().assertTextEquals("0.002")
        node("responder_longitude").performScrollTo().assertTextEquals("0.007")
        node("responder_radius").performScrollTo().assertTextEquals("2")
        node("auth_pilot_save").performScrollTo().performClick()

        waitFor("responder_screen")
        waitFor("assignment_claim_$caseId")
        node("assignment_claim_$caseId").performScrollTo().performClick()
        waitFor("assignment_release_reason")
    }

    private fun chooseReportOnly() {
        waitFor("auth_pilot_request_help")
        node("auth_pilot_request_help").performScrollTo().performClick()
        node("auth_pilot_save").performScrollTo().performClick()
    }

    private fun signIn(address: String, port: Int) {
        node("auth_account_action").performClick()
        node("auth_email").performTextReplacement(address)
        node("auth_send_code").performScrollTo().performClick()
        waitFor("auth_code")
        node("auth_verify").performScrollTo().assertIsNotEnabled()
        node("auth_code").performScrollTo().performTextReplacement(localMailpitCode(address, port))
        node("auth_accept_documents").performScrollTo().performClick()
        node("auth_verify").performScrollTo().performClick()
    }

    private fun waitFor(tag: String) = compose.waitUntil(timeoutMillis = 25_000) {
        compose.onAllNodes(hasTestTag(tag)).fetchSemanticsNodes().isNotEmpty()
    }

    private fun waitForAccountButton() = compose.waitUntil(timeoutMillis = 25_000) {
        compose.onAllNodes(hasTestTag("auth_account_action") and (hasText("Profile") or hasText("Профил")))
            .fetchSemanticsNodes().isNotEmpty()
    }

    private fun node(tag: String) = compose.onNodeWithTag(tag)
}

internal fun localMailpitCode(address: String, port: Int): String = localMailpitMessage(address, port, null).code

internal fun localMailpitMessage(address: String, port: Int, previousId: String?): PilotMailpitMessage {
    val encoded = URLEncoder.encode("to:$address", Charsets.UTF_8.name())
    repeat(30) {
        val messages = mailpit(port, "/api/v1/search?query=$encoded").optJSONArray("messages")
        if (messages != null && messages.length() > 0) {
            val id = messages.getJSONObject(0).getString("ID")
            if (id != previousId) {
                val body = mailpit(port, "/api/v1/message/$id").getString("Text")
                val code = checkNotNull(Regex("\\b[0-9]{6}\\b").find(body)?.value) { "Mailpit code missing" }
                return PilotMailpitMessage(id, code)
            }
        }
        Thread.sleep(500)
    }
    error("No local sign-in message arrived")
}

private fun mailpit(port: Int, path: String): JSONObject {
    val connection = URI("http://10.0.2.2:$port$path").toURL().openConnection() as HttpURLConnection
    return try {
        connection.connectTimeout = 3_000
        connection.readTimeout = 3_000
        connection.instanceFollowRedirects = false
        check(connection.responseCode == 200) { "Local Mailpit request failed" }
        JSONObject(connection.inputStream.bufferedReader().use { it.readText() })
    } finally {
        connection.disconnect()
    }
}
