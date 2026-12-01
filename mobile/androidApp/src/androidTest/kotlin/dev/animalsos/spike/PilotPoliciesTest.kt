package dev.animalsos.spike

import androidx.compose.ui.test.assertIsNotEnabled
import androidx.compose.ui.test.assertIsOff
import androidx.compose.ui.test.assertIsOn
import androidx.compose.ui.test.assertTextContains
import androidx.compose.ui.test.assertTextEquals
import androidx.compose.ui.test.hasTestTag
import androidx.compose.ui.test.isEnabled
import androidx.compose.ui.test.junit4.v2.createAndroidComposeRule
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollTo
import androidx.compose.ui.test.performTextReplacement
import androidx.test.platform.app.InstrumentationRegistry
import java.net.InetSocketAddress
import java.net.Socket
import java.util.UUID
import javax.net.ssl.SSLHandshakeException
import javax.net.ssl.SSLSocket
import javax.net.ssl.SSLSocketFactory
import org.junit.Assert.assertEquals
import org.junit.Assert.assertThrows
import org.junit.Assume.assumeTrue
import org.junit.Rule
import org.junit.Test

class PilotPoliciesTest {
    @get:Rule
    val compose = createAndroidComposeRule<MainActivity>()

    private val args get() = InstrumentationRegistry.getArguments()

    @Test
    fun releaseTrustRejectsTheLocalCertificate() {
        assumeTrue(args.getString("pilotPolicyProbe") == "untrusted")
        Socket().use { transport ->
            transport.connect(InetSocketAddress("10.0.2.2", 18443), 5_000)
            transport.soTimeout = 5_000
            val factory = SSLSocketFactory.getDefault() as SSLSocketFactory
            val socket = factory.createSocket(transport, "api.animalsos.test", 18443, true) as SSLSocket
            socket.use {
                val parameters = it.sslParameters
                parameters.endpointIdentificationAlgorithm = "HTTPS"
                it.sslParameters = parameters
                val error = assertThrows(SSLHandshakeException::class.java, it::startHandshake)
                check(generateSequence<Throwable>(error) { cause -> cause.cause }.any { cause ->
                    cause.message?.contains("Trust anchor", ignoreCase = true) == true
                }) { "The local connection failed before certificate trust could be confirmed" }
            }
        }
    }

    @Test
    fun readsBundledPoliciesAndPublishesAfterAcceptance() {
        assumeTrue(args.getString("pilotPolicyProbe") == "trusted")
        val mailpitPort = args.getString("pilotPolicyMailpitPort")?.toInt() ?: 18444
        require(mailpitPort in 1..65535)
        val address = address()
        waitFor("draft_saved")

        node("app_nav_help").performClick()
        node("help_terms").performScrollTo().performClick()
        assertPolicy("en/terms.txt", "Synthetic Terms validation fixture (en).")
        node("policy_language_uk").performScrollTo().performClick()
        assertPolicy("uk/terms.txt", "Synthetic Terms validation fixture (uk).")
        node("help_demo_notice").assertDoesNotExist()
        node("help_back").performScrollTo().performClick()
        node("help_back").performScrollTo().performClick()

        requestCode(address)
        waitFor("auth_code")
        node("auth_verify").performScrollTo().assertIsNotEnabled()
        node("auth_privacy_link").performScrollTo().performClick()
        node("policy_language_bg").performScrollTo().performClick()
        assertPolicy("bg/privacy.txt", "Synthetic Privacy validation fixture (bg).")
        node("help_back").performScrollTo().performClick()
        node("auth_code").performScrollTo().performTextReplacement(pilotMailpitMessage(mailpitPort, address).code)
        node("auth_accept_documents").performScrollTo().assertIsOff().performClick().assertIsOn()
        node("auth_verify").performScrollTo().performClick()
        waitFor("auth_pilot_request_help")
        node("auth_pilot_request_help").performScrollTo().performClick()
        node("auth_pilot_save").performScrollTo().performClick()
        compose.waitUntil(timeoutMillis = Timeout) {
            compose.onAllNodes(hasTestTag("auth_pilot_save")).fetchSemanticsNodes().isEmpty()
        }

        node("auth_account_action").performClick()
        waitFor("auth_review_policies")
        node("auth_review_policies").performScrollTo().performClick()
        waitFor("auth_save_policies")
        node("auth_save_policies").performScrollTo().assertIsNotEnabled()
        node("auth_accept_documents").performScrollTo().assertIsOff().performClick().assertIsOn()
        node("auth_save_policies").performScrollTo().performClick()
        waitFor("auth_review_policies")
        node("auth_close").performScrollTo().performClick()

        node("draft_what_tab").performClick()
        select("draft_animal_type", "dog")
        select("draft_situation", "injured")
        node("draft_location_tab").performClick()
        node("animal_map").assertDoesNotExist()
        node("latitude_input").performScrollTo().performTextReplacement("0.005")
        node("longitude_input").performScrollTo().performTextReplacement("0.005")
        node("confirm_location").performScrollTo().performClick()
        node("draft_details_tab").performClick()
        node("draft_description").performScrollTo().performTextReplacement("DEMO policy verification")
        waitFor("draft_community_rules")
        node("draft_community_rules").performScrollTo().performClick()
        node("policy_language_ru").performScrollTo().performClick()
        assertPolicy("ru/community-rules.txt", "Synthetic Community Rules validation fixture (ru).")
        node("help_back").performScrollTo().performClick()
        node("draft_publish").performScrollTo().assertIsNotEnabled()
        node("draft_ugc_consent").performScrollTo().performClick()
        compose.waitUntil(timeoutMillis = Timeout) {
            compose.onAllNodes(hasTestTag("draft_publish") and isEnabled()).fetchSemanticsNodes().isNotEmpty()
        }
        node("draft_publish").performScrollTo().performClick()
        waitFor("owner_case_confirmation")
    }

    @Test
    fun offlineReleaseReadsPoliciesAndKeepsDraftAcrossUpdates() {
        val stage = args.getString("pilotOfflineStage")
        assumeTrue(stage in setOf("write", "restore", "isolated"))
        compose.activityRule.scenario.onActivity {
            assertEquals(2f, it.resources.configuration.fontScale, 0.01f)
        }

        waitFor("draft_saved")
        node("app_nav_help").performClick()
        node("help_community_rules").performScrollTo().performClick()
        val expectedRules = if (stage == "write") {
            "Synthetic Community Rules validation fixture (ru).\n"
        } else {
            "Synthetic updated Community Rules validation fixture (ru).\n"
        }
        node("policy_language_ru").performScrollTo().performClick()
        node("help_policy_text").performScrollTo().assertTextContains(expectedRules)
        node("help_back").performScrollTo().performClick()
        node("help_back").performScrollTo().performClick()

        node("draft_details_tab").performClick()
        val description = node("draft_description").performScrollTo()
        val draftMarker = "Synthetic offline draft retained"
        when (stage) {
            "write" -> {
                description.performTextReplacement(draftMarker)
                description.assertTextContains(draftMarker)
                waitFor("draft_saved")
            }
            "restore" -> description.assertTextContains(draftMarker)
            "isolated" -> description.assertTextContains("")
        }
    }

    private fun assertPolicy(asset: String, fixtureLine: String) {
        val assets = InstrumentationRegistry.getInstrumentation().targetContext.assets
        val expected = assets.open("pilot/$asset").bufferedReader().use { it.readText() }
        check(fixtureLine in expected.lineSequence()) { "Expected a synthetic policy fixture" }
        node("help_policy_text").performScrollTo().assertTextEquals(expected)
    }

    private fun requestCode(email: String) {
        waitFor("auth_account_action")
        node("auth_account_action").performClick()
        node("auth_email").performTextReplacement(email)
        node("auth_send_code").performScrollTo().performClick()
    }

    private fun select(tag: String, value: String) {
        node(tag).performScrollTo().performClick()
        node("${tag}_$value").performClick()
    }

    private fun waitFor(tag: String) = compose.waitUntil(timeoutMillis = Timeout) {
        compose.onAllNodes(hasTestTag(tag)).fetchSemanticsNodes().isNotEmpty()
    }

    private fun node(tag: String) = compose.onNodeWithTag(tag)
    private fun address() = "demo-policy-${UUID.randomUUID()}@example.invalid"

    private companion object { const val Timeout = 30_000L }
}
