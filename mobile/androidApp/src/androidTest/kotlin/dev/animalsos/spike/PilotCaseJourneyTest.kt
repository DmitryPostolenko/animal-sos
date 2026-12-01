package dev.animalsos.spike

import android.content.Intent
import androidx.compose.ui.semantics.SemanticsProperties
import androidx.compose.ui.semantics.getOrNull
import androidx.compose.ui.test.ComposeTimeoutException
import androidx.compose.ui.test.SemanticsMatcher
import androidx.compose.ui.test.assertCountEquals
import androidx.compose.ui.test.assertIsOn
import androidx.compose.ui.test.assertTextEquals
import androidx.compose.ui.test.hasAnyAncestor
import androidx.compose.ui.test.hasTestTag
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.isEnabled
import androidx.compose.ui.test.junit4.v2.createAndroidComposeRule
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollTo
import androidx.compose.ui.test.performTextReplacement
import androidx.test.platform.app.InstrumentationRegistry
import java.util.Properties
import java.util.UUID
import org.junit.Assume.assumeTrue
import org.junit.Rule
import org.junit.Test

class PilotCaseJourneyTest {
    @get:Rule
    val compose = createAndroidComposeRule<MainActivity>()

    private val previousMailIds = mutableMapOf<String, String>()
    private val args get() = InstrumentationRegistry.getArguments()

    @Test
    fun publishesClaimsCoordinatesReleasesAndClosesTheSameCase() {
        assumeTrue(args.getString("pilotCaseJourneyProbe") == "true")
        requireRehearsal()
        val run = UUID.randomUUID()
        val reporter = "demo-reporter-$run@example.invalid"
        val responder = "demo-responder-$run@example.invalid"
        val observer = "demo-observer-$run@example.invalid"

        signIn(reporter)
        finishReporterOnboarding()
        val case = publishAfterLostReceipt("$Description $run")
        println("PILOT_JOURNEY_CASE=$case")
        signOut()

        signIn(responder)
        finishResponderOnboarding()
        tap("assignment_claim_$case", scroll = true)
        await(privatePoint())
        await("assignment_release_reason")
        fill("case_chat_input", ResponderMessage)
        tap("case_chat_send", scroll = true)
        tap("case_chat_retry_send", scroll = true)
        await(message(ResponderMessage))
        compose.onAllNodes(message(ResponderMessage)).assertCountEquals(1)
        signOut()

        signIn(observer)
        finishReporterOnboarding()
        tap("app_nav_nearby")
        tap("case_card_$case")
        await(hasTestTag("case_timeline") and hasAnyAncestor(hasTestTag("case_public_detail")))
        assertPublicOnly()
        signOut()

        signIn(reporter)
        openReported(case)
        await(message(ResponderMessage))
        fill("case_chat_input", ReporterMessage)
        tap("case_chat_send", scroll = true)
        await(message(ReporterMessage))
        signOut()

        signIn(responder)
        tap("app_nav_mine")
        tap("case_mine_accepted")
        tap("case_card_$case", scroll = true)
        await(message(ReporterMessage))
        await(privatePoint())
        fill("assignment_release_reason", "DEMO release after handover")
        tap("assignment_release", scroll = true)
        await(hasText("Assignment released") or hasText("Назначението е освободено"))
        assertPublicOnly()
        signOut()

        signIn(reporter)
        openReported(case)
        tap("case_complete_form", scroll = true)
        select("case_outcome", "assistance_provided")
        fill("case_lifecycle_note", OutcomeNote)
        tap("case_complete_submit", scroll = true)
        await("case_closure")
        node("case_outcome_note").performScrollTo().assertTextEquals(OutcomeNote)
    }

    @Test
    fun staleEligibilityTapShowsAssignedAndClosedWithoutClaiming() {
        assumeTrue(args.getString("pilotStaleNoticeProbe") == "true")
        requireRehearsal()
        val run = UUID.randomUUID()
        val recipient = "demo-notice-recipient-$run@example.invalid"
        val reporter = "demo-notice-reporter-$run@example.invalid"
        val winner = "demo-notice-winner-$run@example.invalid"

        signIn(recipient)
        finishResponderOnboarding()
        signOut()

        signIn(reporter)
        finishReporterOnboarding()
        val case = publishAfterLostReceipt("$Description $run")
        signOut()

        signIn(recipient)
        tap("app_nav_inbox")
        val notice = SemanticsMatcher("eligibility inbox entry") {
            it.config.getOrNull(SemanticsProperties.TestTag)?.startsWith("inbox_entry_") == true
        }
        await(notice)
        val id = compose.onNode(notice).fetchSemanticsNode().config[SemanticsProperties.TestTag].removePrefix("inbox_entry_")
        tapNotification(id)
        await(hasTestTag("assignment_claim_$case") and isEnabled())
        signOut()

        signIn(winner)
        finishResponderOnboarding()
        tap("assignment_claim_$case", scroll = true)
        await("assignment_release_reason")
        signOut()

        signIn(recipient)
        tapNotification(id)
        assertStaleStatus(case, id, "Current case status: Accepted", "Текущ статус на случая: Поет")
        signOut()

        signIn(winner)
        tap("app_nav_mine")
        tap("case_mine_accepted")
        tap("case_card_$case", scroll = true)
        tap("case_complete_form", scroll = true)
        select("case_outcome", "assistance_provided")
        fill("case_lifecycle_note", "DEMO assignee confirmed help was provided")
        tap("case_complete_submit", scroll = true)
        await("case_closure")
        signOut()

        signIn(recipient)
        tapNotification(id)
        assertStaleStatus(case, id, "Current case status: Completed", "Текущ статус на случая: Приключен")
    }

    private fun requireRehearsal() {
        val assets = InstrumentationRegistry.getInstrumentation().targetContext.assets
        val configuration = Properties().apply { assets.open("pilot/configuration.properties").use(::load) }
        check(configuration.getProperty("apiOrigin") == "https://api.animalsos.test:18443")
    }

    private fun tapNotification(id: String) {
        compose.activityRule.scenario.onActivity { activity ->
            val intent = Intent(activity.intent).putExtra("notification_id", id)
            InstrumentationRegistry.getInstrumentation().callActivityOnNewIntent(activity, intent)
        }
    }

    private fun assertStaleStatus(case: String, notice: String, english: String, bulgarian: String) {
        await(hasTestTag("inbox_current_case_status") and (hasText(english) or hasText(bulgarian)))
        await("inbox_mark_read_$notice")
        node("inbox_open_case_$notice").assertDoesNotExist()
        node("inbox_assignment_case").assertDoesNotExist()
        node("assignment_claim_$case").assertDoesNotExist()
        assertPublicOnly()
    }

    private fun publishAfterLostReceipt(description: String): String {
        tap("app_nav_report")
        await("draft_saved")
        tap("draft_what_tab")
        select("draft_animal_type", "dog")
        select("draft_situation", "injured")
        select("draft_urgency", "standard")
        tap("draft_location_tab")
        fill("latitude_input", Latitude)
        fill("longitude_input", Longitude)
        tap("confirm_location", scroll = true)
        await("location_confirmed")
        tap("draft_details_tab")
        fill("draft_description", description)
        tap("draft_ugc_consent", scroll = true)
        node("draft_ugc_consent").assertIsOn()
        await("draft_saved")
        node("draft_review_required").assertDoesNotExist()
        await(hasTestTag("draft_publish") and isEnabled())
        tap("draft_publish", scroll = true)
        await("draft_retry_needed")
        node("owner_case_confirmation").assertDoesNotExist()
        node("draft_description").performScrollTo().assertTextEquals(description)
        tap("draft_publish", scroll = true)
        await("owner_case_confirmation")
        tap("owner_case_back", scroll = true)
        await("case_mine_list")
        val card = SemanticsMatcher("case card") {
            it.config.getOrNull(SemanticsProperties.TestTag)?.startsWith("case_card_") == true
        }
        await(card)
        return compose.onNode(card).fetchSemanticsNode().config[SemanticsProperties.TestTag].removePrefix("case_card_")
    }

    private fun openReported(case: String) {
        tap("app_nav_mine")
        tap("case_card_$case")
        await("owner_case_detail")
    }

    private fun signIn(email: String) {
        await(hasTestTag("auth_account_action") and (hasText("Sign in") or hasText("Вход")))
        tap("auth_account_action")
        fill("auth_email", email)
        val send = hasTestTag("auth_send_code") and isEnabled()
        await(send)
        tap("auth_send_code", scroll = true)
        val code = hasTestTag("auth_code")
        val rateLimited = hasText("Too many requests. Wait before trying again.") or
            hasText("Твърде много заявки. Изчакайте и опитайте отново.")
        await(code or rateLimited)
        if (compose.onAllNodes(code).fetchSemanticsNodes().isEmpty()) {
            await(send, timeoutMillis = 70_000)
            tap("auth_send_code", scroll = true)
            await(code)
        }
        val port = args.getString("pilotPolicyMailpitPort")?.toInt() ?: 18444
        require(port in 1..65535)
        val mail = pilotMailpitMessage(port, email, previousMailIds[email])
        previousMailIds[email] = mail.id
        fill("auth_code", mail.code)
        tap("auth_accept_documents", scroll = true)
        tap("auth_verify", scroll = true)
        val profileButton = hasTestTag("auth_account_action") and (hasText("Profile") or hasText("Профил"))
        await(hasTestTag("auth_pilot_request_help") or profileButton)
    }

    private fun finishReporterOnboarding() {
        tap("auth_pilot_request_help", scroll = true)
        tap("auth_pilot_save", scroll = true)
        compose.waitUntil(timeoutMillis = Timeout) {
            compose.onAllNodes(hasTestTag("auth_pilot_save")).fetchSemanticsNodes().isEmpty()
        }
    }

    private fun finishResponderOnboarding() {
        tap("auth_pilot_both", scroll = true)
        tap("responder_region_picker", scroll = true)
        tap("responder_region_00000000-0000-4000-8000-000000000001", scroll = true)
        fill("responder_latitude", "0.005")
        fill("responder_longitude", "0.005")
        fill("responder_radius", "2")
        tap("auth_pilot_save", scroll = true)
        await("responder_screen")
    }

    private fun signOut() {
        tap("auth_account_action")
        tap("auth_sign_out", scroll = true)
        await(hasTestTag("auth_account_action") and (hasText("Sign in") or hasText("Вход")))
    }

    private fun assertPublicOnly() {
        node("case_chat").assertDoesNotExist()
        node("assignment_open_directions").assertDoesNotExist()
        compose.onNode(privatePoint()).assertDoesNotExist()
        compose.onNode(hasText(Description, substring = true)).assertDoesNotExist()
        compose.onNode(message(ResponderMessage)).assertDoesNotExist()
    }

    private fun privatePoint() = hasText("$Latitude, $Longitude", substring = true)
    private fun message(text: String) = hasTestTag("case_chat_message") and hasText(text, substring = true)

    private fun select(tag: String, value: String) {
        tap(tag, scroll = true)
        tap("${tag}_$value")
    }

    private fun fill(tag: String, value: String) {
        await(tag)
        node(tag).performScrollTo().performTextReplacement(value)
    }

    private fun tap(tag: String, scroll: Boolean = false) {
        await(tag)
        val item = node(tag)
        if (scroll) item.performScrollTo()
        item.performClick()
    }

    private fun await(tag: String) = await(hasTestTag(tag))

    private fun await(matcher: SemanticsMatcher, timeoutMillis: Long = Timeout) {
        try {
            compose.waitUntil(timeoutMillis = timeoutMillis) {
                compose.onAllNodes(matcher).fetchSemanticsNodes().isNotEmpty()
            }
        } catch (error: ComposeTimeoutException) {
            throw AssertionError("Timed out waiting for ${matcher.description}", error)
        }
    }

    private fun node(tag: String) = compose.onNodeWithTag(tag)

    private companion object {
        const val Timeout = 30_000L
        const val Latitude = "0.0052"
        const val Longitude = "0.0057"
        const val Description = "DEMO mobile publication pilot journey"
        const val ResponderMessage = "DEMO mobile chat responder update"
        const val ReporterMessage = "DEMO reporter reply"
        const val OutcomeNote = "DEMO reporter confirmed help was provided"
    }
}
