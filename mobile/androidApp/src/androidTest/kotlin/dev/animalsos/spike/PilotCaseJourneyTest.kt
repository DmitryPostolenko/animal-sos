package dev.animalsos.spike

import android.Manifest
import android.app.NotificationManager
import android.content.ContentValues
import android.content.Intent
import android.content.pm.PackageManager
import android.graphics.Bitmap
import android.graphics.Color
import android.os.Build
import android.os.Bundle
import android.os.SystemClock
import android.provider.MediaStore
import android.view.accessibility.AccessibilityNodeInfo
import androidx.compose.ui.semantics.SemanticsProperties
import androidx.compose.ui.semantics.getOrNull
import androidx.compose.ui.test.ComposeTimeoutException
import androidx.compose.ui.test.SemanticsMatcher
import androidx.compose.ui.test.SemanticsNodeInteraction
import androidx.compose.ui.test.assertCountEquals
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.assertIsNotEnabled
import androidx.compose.ui.test.assertIsOn
import androidx.compose.ui.test.assertTextEquals
import androidx.compose.ui.test.click
import androidx.compose.ui.test.hasAnyAncestor
import androidx.compose.ui.test.hasContentDescription
import androidx.compose.ui.test.hasSetTextAction
import androidx.compose.ui.test.hasTestTag
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.isEnabled
import androidx.compose.ui.test.junit4.v2.createAndroidComposeRule
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performImeAction
import androidx.compose.ui.test.performScrollTo
import androidx.compose.ui.test.performScrollToNode
import androidx.compose.ui.test.performTextReplacement
import androidx.compose.ui.test.performTouchInput
import androidx.core.view.ViewCompat
import androidx.core.view.WindowInsetsCompat
import androidx.test.platform.app.InstrumentationRegistry
import java.io.File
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
    fun checksContactConsentOnAnOpenAssignment() {
        val role = args.getString("pilotLiveContactRole")
        assumeTrue(role == "reporter" || role == "volunteer")
        val context = InstrumentationRegistry.getInstrumentation().targetContext
        check(context.applicationInfo.flags and android.content.pm.ApplicationInfo.FLAG_DEBUGGABLE != 0)
        check(Build.HARDWARE in setOf("ranchu", "goldfish"))
        val replacement = args.getString("pilotContactReplacement") == "true"
        val directory = checkNotNull(context.getExternalFilesDir(null))
        signIn("demo-$role-${UUID.randomUUID()}@example.invalid", debugMail = true)
        if (role == "reporter") {
            finishReporterOnboarding()
            val case = publishCase("$Description ${UUID.randomUUID()}", loseReceipt = false)
            reportContactChanges(case, directory, replacement)
        } else {
            val case = UUID.fromString(requireNotNull(args.getString("pilotCaseId"))).toString()
            observeContactChanges(case, directory, replacement)
        }
    }

    private fun reportContactChanges(case: String, directory: File, replacement: Boolean) {
        signalContact("PUBLISHED", case)
        waitForContact(directory, "claimed", case)
        openReportedFromList(case)
        await("case_chat_input")
        tap("case_edit", scroll = true)
        shareDemoPhone()
        waitForContact(directory, "visible", case)
        tap("case_edit", scroll = true)
        if (replacement) {
            // Leave a valid but unsubmitted edit open while the first assignment ends.
            fill("case_edit_phone", DemoPhone + "5")
            await(hasTestTag("case_edit_share") and isEnabled())
            signalContact("EDITING", case)
            waitForContact(directory, "replaced", case)
            await("case_edit")
            await("case_chat_input")
            tap("case_edit", scroll = true)
            await("case_edit_phone")
            check(manualFieldMatches("case_edit_phone", "")) { "An old contact edit survived replacement" }
            node("case_edit_share").assertIsNotEnabled()
            node("case_edit_remove_phone").assertExists()
            shareDemoPhone()
        } else {
            tap("case_edit_remove_phone", scroll = true)
            await("case_edit")
            tap("case_edit", scroll = true)
            await("case_edit_phone")
            node("case_edit_remove_phone").assertDoesNotExist()
        }
    }

    private fun shareDemoPhone() {
        fill("case_edit_phone", DemoPhone)
        tap("case_edit_share", scroll = true)
        await("case_edit")
    }

    private fun observeContactChanges(case: String, directory: File, replacement: Boolean) {
        fun claimWithoutContact() {
            finishResponderOnboarding()
            tap("assignment_claim_$case", scroll = true)
            await("assignment_release_reason")
            compose.onNode(demoPhoneText()).assertDoesNotExist()
            expectAssignedContact(case, visible = false)
        }

        claimWithoutContact()
        signalContact("CLAIMED", case)
        // Stay on this detail. A manual refresh or navigation would mask a broken foreground poll.
        expectAssignedContact(case, visible = true)
        compose.onNode(demoPhoneText()).performScrollTo().assertIsDisplayed()
        signalContact("VISIBLE", case)
        if (!replacement) {
            expectAssignedContact(case, visible = false)
            return
        }

        waitForContact(directory, "editing", case)
        fill("assignment_release_reason", "DEMO end of shift")
        tap("assignment_release", scroll = true)
        await(hasText("Assignment released") or hasText("Назначението е освободено"))
        assertPublicOnly()
        compose.onNode(demoPhoneText()).assertDoesNotExist()
        node("assignment_release_reason").assertDoesNotExist()
        signOut()
        signIn("demo-replacement-${UUID.randomUUID()}@example.invalid", debugMail = true)
        claimWithoutContact()
        signalContact("REPLACED", case)
        expectAssignedContact(case, visible = true)
        compose.onNode(demoPhoneText()).performScrollTo().assertIsDisplayed()
    }

    private fun waitForContact(directory: File, stage: String, case: String) {
        val receipt = File(directory, "contact-$stage-$case")
        compose.waitUntil(150_000L) { receipt.exists() }
        check(receipt.delete())
    }

    private fun signalContact(stage: String, case: String) {
        InstrumentationRegistry.getInstrumentation().sendStatus(2, Bundle().apply {
            putString("stream", "\nPILOT_CONTACT_$stage=$case\n")
        })
    }

    private fun demoPhoneText() = SemanticsMatcher("shared demo contact") { node ->
        node.config.getOrNull(SemanticsProperties.Text)?.any { DemoPhone in it.text } == true
    }

    private fun expectAssignedContact(case: String, visible: Boolean) {
        val required = listOf(
            hasText("Case ID $case") or hasText("Номер на сигнала $case"),
            privatePoint(), hasTestTag("case_chat_input"), hasTestTag("assignment_release_reason"),
        )
        val phone = demoPhoneText()
        val all = SemanticsMatcher("assignment detail nodes") { true }
        compose.waitUntil(60_000L) {
            // Check one tree so a temporary loss of all private data cannot pass as withdrawal.
            val nodes = compose.onAllNodes(all).fetchSemanticsNodes()
            required.all { nodes.any(it::matches) } && nodes.any(phone::matches) == visible
        }
    }

    @Test
    fun reporterMovesTheSameCaseBeforeAndAfterClaim() {
        assumeTrue(args.getString("pilotReporterEditProbe") == "true")
        val context = InstrumentationRegistry.getInstrumentation().targetContext
        check(context.applicationInfo.flags and android.content.pm.ApplicationInfo.FLAG_DEBUGGABLE != 0)
        val run = UUID.randomUUID()
        val reporter = "demo-edit-$run@example.invalid"
        val volunteer = "demo-claim-$run@example.invalid"
        fun moveTo(lat: String) {
            tap("case_edit", scroll = true)
            fill("case_edit_lat", "91")
            node("case_edit_move").assertIsNotEnabled()
            fill("case_edit_lat", lat)
            tap("case_edit_move", scroll = true)
            await(hasText("$lat, $Longitude", substring = true))
        }

        signIn(reporter, debugMail = true)
        finishReporterOnboarding()
        val case = publishCase("$Description $run", loseReceipt = false)
        openReportedFromList(case)
        moveTo("0.0053")
        tap("case_edit", scroll = true)
        tap("case_edit_nearby", scroll = true)
        await("case_edit")
        signOut()

        signIn(volunteer, debugMail = true)
        finishResponderOnboarding()
        tap("assignment_claim_$case", scroll = true)
        await(hasText("0.0053, $Longitude", substring = true))
        node("case_edit").assertDoesNotExist()
        signOut()

        signIn(reporter, debugMail = true)
        openReported(case)
        moveTo("0.0054")
        tap("case_edit", scroll = true)
        fill("case_edit_phone", DemoPhone)
        tap("case_edit_share", scroll = true)
        await("case_edit")
        signOut()

        fun openAccepted() {
            signIn(volunteer, debugMail = true)
            tap("app_nav_mine")
            tap("case_mine_accepted")
            tap("case_card_$case", scroll = true)
            await(hasText("0.0054, $Longitude", substring = true))
        }
        openAccepted()
        await(hasText(DemoPhone, substring = true))
        signOut()

        signIn(reporter, debugMail = true)
        openReported(case)
        tap("case_edit", scroll = true)
        tap("case_edit_remove_phone", scroll = true)
        await("case_edit")
        signOut()

        openAccepted()
        compose.onNode(hasText(DemoPhone, substring = true)).assertDoesNotExist()
        node("case_edit").assertDoesNotExist()
        signOut()

        signIn("demo-guest-$run@example.invalid", debugMail = true)
        finishReporterOnboarding()
        tap("app_nav_nearby")
        tap("case_card_$case")
        await(hasTestTag("case_timeline") and hasAnyAncestor(hasTestTag("case_public_detail")))
        assertPublicOnly()
        compose.onNode(hasText("0.0054, $Longitude", substring = true)).assertDoesNotExist()
        node("case_edit").assertDoesNotExist()
    }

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
        val case = publishCase("$Description $run", loseReceipt = true)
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
    fun recoversAndReassignsOneCase() {
        assumeTrue(args.getString("pilotOptimizedJourney") == "true")
        requireRehearsal()
        check(Build.VERSION.SDK_INT == 36 && Build.HARDWARE in setOf("ranchu", "goldfish"))
        check(args.getString("pilotEmptyDemoGallery") == "true") { "Use a fresh disposable emulator with an empty gallery" }
        val app = InstrumentationRegistry.getInstrumentation().targetContext.applicationInfo
        check(app.flags and android.content.pm.ApplicationInfo.FLAG_DEBUGGABLE == 0)
        try {
            runOptimizedJourney()
        } catch (failure: AssertionError) {
            // Compose assertion errors can include the entire private semantics tree.
            throw sanitizedFailure(failure)
        } catch (failure: Exception) {
            throw sanitizedFailure(failure)
        }
    }

    private fun sanitizedFailure(failure: Throwable) =
        AssertionError("Optimized journey failed (${failure.javaClass.simpleName})").apply {
            stackTrace = failure.stackTrace
        }

    private fun runOptimizedJourney() {
        val run = UUID.randomUUID()
        val reporter = "demo-owner-$run@example.invalid"
        val first = "demo-first-$run@example.invalid"
        val replacement = "demo-next-$run@example.invalid"

        signIn(reporter)
        finishReporterOnboarding()
        val case = UUID.fromString(publishCase(Description, loseReceipt = true)).toString()
        fun mark(phase: String) {
            InstrumentationRegistry.getInstrumentation().sendStatus(2, Bundle().apply {
                putString("stream", "\nPILOT_OPTIMIZED_${phase}=$case\n")
            })
        }
        fun claimAs(volunteer: String) {
            signIn(volunteer)
            finishResponderOnboarding()
            await(hasTestTag("assignment_claim_$case") and isEnabled())
            tap("assignment_claim_$case", scroll = true)
            await(hasText(case, substring = true) and hasAnyAncestor(hasTestTag("responder_screen")))
            await("assignment_release_reason")
            await(privatePoint())
        }

        mark("PUBLISHED")
        openReportedFromList(case)
        selectGalleryFixture()
        tap("photo_sensitivity_non_graphic", scroll = true)
        tap("photo_upload", scroll = true)
        val photo = revealPhotoAfterRefresh("case_refresh_owner_detail")
        signOut()

        claimAs(first)
        assertPhotoHidden(photo)
        // The host may approve only the single ready, pending DEMO photo on this case.
        mark("AWAITING_APPROVAL")
        check(revealPhotoAfterRefresh("assignment_refresh", timeoutMillis = 75_000) == photo)
        mark("PHOTO_RENDERED")
        tap("photo_close", scroll = true)
        fill("case_chat_input", ResponderMessage)
        tap("case_chat_send", scroll = true)
        tap("case_chat_retry_send", scroll = true)
        // Polling can show the committed message before the retry receipt clears the draft.
        compose.waitUntil(timeoutMillis = Timeout) { manualFieldMatches("case_chat_input", "") }
        await(message(ResponderMessage))
        compose.onAllNodes(message(ResponderMessage)).assertCountEquals(1)
        node("case_chat_retry_send").assertDoesNotExist()
        mark("MESSAGE_RECOVERED")
        signOut()

        signIn(reporter)
        openReported(case)
        await(message(ResponderMessage))
        tap("case_block_participant", scroll = true)
        tap("case_block_confirm")
        await("case_unblock_participant")
        mark("BLOCKED")
        signOut()

        signIn(first)
        tap("app_nav_mine")
        tap("auth_account_action")
        tap("responder_entry", scroll = true)
        await(hasText("You have no active assignments.") or hasText("Нямате активни назначения."))
        await(hasText("There are no matching cases right now.") or hasText("В момента няма подходящи случаи."))
        node("assignment_list_retry").assertDoesNotExist()
        node("responder_cases_retry").assertDoesNotExist()
        node("responder_case_$case").assertDoesNotExist()
        node("assignment_claim_$case").assertDoesNotExist()
        tap("app_nav_nearby")
        tap("case_card_$case")
        val publicDetail = hasAnyAncestor(hasTestTag("case_public_detail"))
        await(publicDetail and hasTestTag("case_timeline"))
        await(publicDetail and (hasText("Open") or hasText("Отворен")))
        assertPublicOnly()
        assertPhotoHidden(photo)
        compose.onAllNodes(openPhotoAction()).assertCountEquals(0)
        compose.onAllNodes(SemanticsMatcher("private photo metadata") {
            it.config.getOrNull(SemanticsProperties.TestTag)?.startsWith("photo_status_") == true
        }).assertCountEquals(0)
        // Nearby is public. Recheck the former participant's server grants separately.
        mark("PUBLIC_ONLY")
        signOut()

        claimAs(replacement)
        await(hasText("No messages yet.") or hasText("Все още няма съобщения."))
        node("case_chat_message").assertDoesNotExist()
        mark("REASSIGNED")
        tap("case_complete_form", scroll = true)
        select("case_outcome", "assistance_provided")
        fill("case_lifecycle_note", "DEMO replacement provided assistance")
        await(hasTestTag("case_complete_submit") and isEnabled())
        tap("case_complete_submit", scroll = true)
        val outcome = hasText("Outcome · Assistance provided") or hasText("Резултат · Оказана е помощ")
        await(hasAnyAncestor(hasTestTag("case_closure")) and outcome)
        assertPublicOnly()
        assertPhotoHidden(photo)
        mark("CLOSED")
    }

    @Test
    fun addsAWitnessObservationFromADuplicateSuggestion() {
        assumeTrue(args.getString("pilotWitnessProbe") == "true")
        requireRehearsal()
        val run = UUID.randomUUID()
        val reporter = "demo-witness-reporter-$run@example.invalid"
        val witness = "demo-witness-$run@example.invalid"
        val chatText = "DEMO assigned responder update $run"
        val description = "DEMO reporter-only detail $run"
        val observation = "DEMO witness note $run"

        signIn(reporter)
        finishReporterOnboarding()
        val case = publishCase(description, loseReceipt = false)
        openReportedFromList(case)
        await(hasText(description))
        await(privatePoint())
        signOut()

        signIn(witness)
        finishReporterOnboarding()
        prepareReportDetails()
        tap("draft_duplicate_$case", scroll = true)
        tap("case_observation_add", scroll = true)
        fill("case_observation_note", observation)
        tap("case_observation_send", scroll = true)
        await("case_observation_saved")
        val following = hasTestTag("case_follow_status") and
            (hasText("Following public updates.") or hasText("Следите публичните обновления."))
        await(following)

        tap("app_nav_nearby")
        tap("case_card_$case")
        val timeline = hasAnyAncestor(hasTestTag("case_timeline"))
        await(timeline and (hasText("Case reported") or hasText("Подаден сигнал")))
        compose.onNode(following).performScrollTo().assertIsDisplayed()
        signOut()

        signIn("demo-witness-volunteer-$run@example.invalid")
        finishResponderOnboarding()
        tap("assignment_claim_$case", scroll = true)
        await(privatePoint())
        fill("case_chat_input", chatText)
        tap("case_chat_send", scroll = true)
        await(message(chatText))
        signOut()

        signIn(witness)
        tap("app_nav_nearby")
        tap("case_card_$case")
        await(timeline and (hasText("Responder assigned") or hasText("Назначен е помощник")))
        node("case_chat").assertDoesNotExist()
        compose.onNode(hasText(chatText, substring = true)).assertDoesNotExist()
        compose.onNode(hasText(reporter, substring = true)).assertDoesNotExist()
        node("case_owner_contacts").assertDoesNotExist()
        node("assignment_open_directions").assertDoesNotExist()
        compose.onNode(privatePoint()).assertDoesNotExist()
        compose.onNode(hasText(description, substring = true)).assertDoesNotExist()
        compose.onNode(hasText(observation, substring = true)).assertDoesNotExist()
        signOut()

        signIn(reporter)
        openReported(case)
        await(message(chatText))
        await(timeline and hasText(observation))
        compose.onNode(timeline and hasText(observation)).performScrollTo().assertIsDisplayed()
        InstrumentationRegistry.getInstrumentation().sendStatus(2, Bundle().apply {
            putString("stream", "\nPILOT_WITNESS_CASE=$case\n")
        })
    }

    @Test
    fun requiresAnOutcomeAndShowsClinicHandoverAfterReopeningDetails() {
        assumeTrue(args.getString("pilotClinicHandoverProbe") == "true")
        requireRehearsal()
        val run = UUID.randomUUID()
        val bulgarian = compose.activity.resources.configuration.locales[0].language == "bg"
        val note = "DEMO clinic accepted the animal for care"
        signIn("demo-handover-$run@example.invalid")
        finishReporterOnboarding()
        val case = publishCase("DEMO clinic handover $run", loseReceipt = false)
        openReportedFromList(case)
        tap("case_complete_form", scroll = true)
        fill("case_lifecycle_note", note)
        node("case_complete_submit").performScrollTo().assertIsNotEnabled()
        tap("owner_case_back", scroll = true)
        openReportedFromList(case)
        await(hasText(if (bulgarian) "Отворен" else "Open"))
        node("case_closure").assertDoesNotExist()

        tap("case_complete_form", scroll = true)
        select("case_outcome", "handed_over")
        node("case_complete_submit").performScrollTo().assertIsNotEnabled()
        fill("case_lifecycle_note", note)
        await(hasTestTag("case_complete_submit") and isEnabled())
        tap("case_complete_submit", scroll = true)
        await("case_closure")
        tap("owner_case_back", scroll = true)
        openReportedFromList(case)
        val closure = hasAnyAncestor(hasTestTag("case_closure"))
        val outcome = if (bulgarian) "Резултат · Предадено за грижа" else "Outcome · Handed over for care"
        val explanation = if (bulgarian) {
            "Предаването отбелязва поемане на грижата. Възстановяването не е потвърдено."
        } else {
            "Handover records a transfer. Recovery is unconfirmed."
        }
        await(closure and hasText(outcome))
        compose.onNode(closure and hasText(outcome)).performScrollTo().assertIsDisplayed()
        compose.onNode(closure and hasText(explanation)).performScrollTo().assertIsDisplayed()
        node("case_outcome_note").performScrollTo().assertTextEquals(note)
        InstrumentationRegistry.getInstrumentation().sendStatus(2, Bundle().apply {
            putString("stream", "\nPILOT_HANDOVER_CASE=$case\n")
        })
    }

    @Test
    fun savesAConfirmedManualPointInTheReporterDraft() {
        assumeTrue(args.getString("pilotManualPointProbe") == "true")
        requireRehearsal()
        signIn("demo-manual-point-${UUID.randomUUID()}@example.invalid")
        finishReporterOnboarding()
        prepareReportDetails()
        await("draft_saved")
    }

    @Test
    fun reopensTheConfirmedReporterPointAfterProcessRestart() {
        assumeTrue(args.getString("pilotManualPointProbe") == "true")
        requireRehearsal()
        await(hasTestTag("auth_account_action") and (hasText("Profile") or hasText("Профил")))
        await("draft_saved")
        tap("draft_location_tab")
        await("location_confirmed")
        check(manualFieldMatches("latitude_input", Latitude)) { "Restored latitude differs from the entered value" }
        check(manualFieldMatches("longitude_input", Longitude)) { "Restored longitude differs from the entered value" }

        fill("latitude_input", "91")
        node("location_confirmed").assertDoesNotExist()
        tapManualPointConfirmation("latitude_input")
        await("coordinate_error")
        node("location_confirmed").assertDoesNotExist()
    }

    @Test
    fun appliesForWildlifeAndChecksPendingOffers() {
        val (caseA, caseB) = specialistCases("pending")
        val email = "demo-ac08-volunteer@example.invalid"
        signIn(email)
        finishResponderOnboarding(intentTag = "auth_pilot_offer_help")
        tap("responder_specialist_apply", scroll = true)
        fill("responder_name", "DEMO Wildlife Volunteer")
        fill("responder_contact", email)
        tap("responder_animal_bird", scroll = true)
        node("responder_animal_bird").assertIsOn()
        tap("responder_capability_wildlife_handling", scroll = true)
        node("responder_capability_wildlife_handling").assertIsOn()
        node("responder_availability").assertIsOn()
        await(hasTestTag("responder_submit") and isEnabled())
        tap("responder_submit", scroll = true)
        val pending = hasText("Verification: Awaiting manual review") or hasText("Проверка: Очаква преглед")
        await(pending)
        refreshSpecialistProfile()
        await(pending)
        await(hasText("There are no matching cases right now.") or hasText("В момента няма подходящи случаи."))
        for (id in listOf(caseA, caseB)) {
            node("responder_case_$id").assertDoesNotExist()
            node("assignment_claim_$id").assertDoesNotExist()
        }
    }

    @Test
    fun claimsAndReleasesWildlifeAfterApproval() {
        val (caseA, caseB) = specialistCases("approved")
        openSpecialistProfile()
        await(hasText("Verification: Approved") or hasText("Проверка: Одобрено"))
        val bird = hasText("Bird") or hasText("Птица")
        await(bird and hasAnyAncestor(hasTestTag("responder_case_$caseA")))
        await(hasTestTag("assignment_claim_$caseA") and isEnabled())
        tap("assignment_claim_$caseA", scroll = true)
        await(hasText("Assigned to you") or hasText("Случаят е възложен на вас"))
        await(hasText(caseA, substring = true) and hasAnyAncestor(hasTestTag("responder_screen")))
        fill("assignment_release_reason", "DEMO specialist available for another case")
        tap("assignment_release", scroll = true)
        await(hasText("Assignment released") or hasText("Назначението е освободено"))
        tap("assignment_detail_back", scroll = true)
        await(hasText("You have no active assignments.") or hasText("Нямате активни назначения."))
        await(bird and hasAnyAncestor(hasTestTag("responder_case_$caseB")))
        val offerB = hasTestTag("assignment_claim_$caseB") and isEnabled()
        await(offerB)
        compose.onNode(offerB).performScrollTo().assertIsDisplayed()
    }

    @Test
    fun checksWildlifeOfferAfterSuspension() {
        val (_, caseB) = specialistCases("suspended")
        openSpecialistProfile()
        val suspended = hasText("Verification: Suspended") or hasText("Проверка: Временно спряно")
        await(suspended)
        compose.onNode(suspended).performScrollTo().assertIsDisplayed()
        node("responder_case_$caseB").assertDoesNotExist()
        node("assignment_claim_$caseB").assertDoesNotExist()
        compose.onNode(hasText("Cases you can help with") or hasText("Случаи, по които можете да помогнете"))
            .assertDoesNotExist()
    }

    @Test
    fun handsOffAnOpenWildlifeAssignmentAfterSuspension() {
        assumeTrue(args.getString("pilotSpecialistHandoff") == "true")
        requireRehearsal()
        val case = UUID.fromString(requireNotNull(args.getString("pilotCaseId"))).toString()
        val original = requireNotNull(args.getString("pilotOriginalEmail"))
        val replacement = requireNotNull(args.getString("pilotReplacementEmail"))
        require(original != replacement && listOf(original, replacement).all { it.endsWith("@example.invalid") })
        val instrumentation = InstrumentationRegistry.getInstrumentation()
        val directory = checkNotNull(instrumentation.targetContext.getExternalFilesDir(null))
        val proceed = File(directory, "handoff-continue-$case")
        check(!proceed.exists() || proceed.delete()) { "Could not clear the handoff signal" }

        val assigned = hasText("Assigned to you") or hasText("Случаят е възложен на вас")
        val reference = hasText(case, substring = true) and hasAnyAncestor(hasTestTag("responder_screen"))
        val privateFields = listOf(
            privatePoint(), hasText("DEMO specialist handoff"), hasText("DEMO handoff landmark", substring = true),
        )
        val privateControls = listOf(
            "assignment_open_directions", "assignment_release_reason", "assignment_release",
            "case_progress_form", "case_complete_form", "case_chat", "case_chat_input", "case_chat_send",
        )
        fun present(matcher: SemanticsMatcher) = compose.onAllNodes(matcher).fetchSemanticsNodes().isNotEmpty()
        fun mark(phase: String) {
            instrumentation.sendStatus(2, Bundle().apply { putString("stream", "\nPILOT_HANDOFF_${phase}=$case\n") })
        }
        fun claimAs(email: String) {
            // Both accounts were enrolled through the local API, so their mailboxes already contain a code.
            val port = args.getString("pilotPolicyMailpitPort")?.toInt() ?: 18444
            require(port in 1..65535)
            previousMailIds[email] = pilotMailpitMessage(port, email).id
            signIn(email)
            openSpecialistProfile()
            await(hasText("Verification: Approved") or hasText("Проверка: Одобрено"))
            val offer = hasTestTag("responder_case_$case")
            await((hasText("Bird") or hasText("Птица")) and hasAnyAncestor(offer))
            await(hasTestTag("assignment_claim_$case") and isEnabled())
            tap("assignment_claim_$case", scroll = true)
            await(reference)
            await(assigned)
            compose.waitUntil(timeoutMillis = Timeout) { privateFields.all(::present) }
            privateControls.forEach { await(it) }
        }

        try {
            claimAs(original)
            fill("case_chat_input", ResponderMessage)
            tap("case_chat_send", scroll = true)
            compose.waitUntil(timeoutMillis = Timeout) { present(message(ResponderMessage)) }
            mark("AWAITING_SUSPENSION")

            // The dashboard suspends this volunteer while the assignment stays in the foreground.
            await(hasText("Open") or hasText("Отворен"), timeoutMillis = 240_000)
            await(reference)
            await("assignment_detail_back")
            check(!present(assigned) && privateFields.none(::present)) { "Private assignment details remained visible" }
            check(privateControls.none { present(hasTestTag(it)) }) { "An assignment or chat control remained visible" }
            check(!present(hasText(ResponderMessage, substring = true))) { "Private chat content remained visible" }
            check(!present(hasTestTag("assignment_claim_$case"))) { "The revoked case could be claimed on its detail" }
            mark("REVOKED")

            tap("assignment_detail_back", scroll = true)
            refreshSpecialistProfile()
            await(hasText("Verification: Suspended") or hasText("Проверка: Временно спряно"))
            check(!present(hasTestTag("responder_case_$case")) && !present(hasTestTag("assignment_claim_$case"))) {
                "The suspended profile still offered the case"
            }
            // The operator signals after checking the reopened case, before the replacement can claim it.
            compose.waitUntil(timeoutMillis = 240_000) { proceed.exists() }
            signOut()
            claimAs(replacement)
            mark("REASSIGNED")
        } finally {
            proceed.delete()
        }
    }

    @Test
    fun reportsNoCandidatesToTheAuthorAfterSpecialistSuspension() {
        assumeTrue(args.getString("pilotNoReplacement") == "true")
        requireRehearsal()
        val case = UUID.fromString(requireNotNull(args.getString("pilotCaseId"))).toString()
        val author = "demo-handoff-owner@example.invalid"
        val port = args.getString("pilotPolicyMailpitPort")?.toInt() ?: 18444
        require(port in 1..65535)
        val instrumentation = InstrumentationRegistry.getInstrumentation()
        val directory = checkNotNull(instrumentation.targetContext.getExternalFilesDir(null))
        val notices = File(directory, "author-notices-$case")
        val resolved = File(directory, "operator-observed-$case")
        val reference = hasText(case, substring = true) and hasAnyAncestor(hasTestTag("owner_case_detail"))
        val noCandidates = hasTestTag("case_response_no_candidates") and
            (hasText("No eligible responders were found.") or hasText("Няма намерени подходящи доброволци."))
        val emptyContacts = hasAnyAncestor(hasTestTag("case_owner_contacts")) and
            (hasText("There are no currently verified contacts for this region.") or
                hasText("Няма контакти с валидно потвърждение за този регион."))
        fun mark(phase: String) {
            instrumentation.sendStatus(2, Bundle().apply { putString("stream", "\nPILOT_AUTHOR_${phase}=$case\n") })
        }
        fun checkOpenCase() {
            await(reference)
            await(hasText("Open") or hasText("Отворен"))
            await(noCandidates)
            await(emptyContacts)
            await(hasTestTag("case_complete_form") and isEnabled())
            await(hasTestTag("case_cancel_form") and isEnabled() and
                (hasText("Cancel case") or hasText("Анулирайте случая")))
        }

        check(listOf(notices, resolved).all { !it.exists() || it.delete() }) { "Could not clear the rehearsal signals" }
        try {
            previousMailIds[author] = pilotMailpitMessage(port, author).id
            signIn(author)
            openReported(case)
            await(reference)
            await(hasText("Accepted") or hasText("Поет"))
            await("case_chat_input")
            await(hasTestTag("case_cancel_form") and
                (hasText("Request cancellation") or hasText("Поискайте анулиране")))
            mark("WATCHING")

            // The case stays open on this screen throughout the staff decision and the worker's new matching round.
            await(noCandidates, timeoutMillis = 300_000)
            checkOpenCase()
            compose.onNode(noCandidates).performScrollTo().assertIsDisplayed()
            compose.onNode(emptyContacts).performScrollTo().assertIsDisplayed()
            await(hasText("You can send messages when a responder is assigned.") or
                hasText("Можете да изпращате съобщения, когато има назначен доброволец."))
            node("case_chat_input").assertDoesNotExist()
            node("case_block_participant").assertDoesNotExist()
            mark("REOPENED")

            // Match the exact notification IDs recorded for the reopened case, even if older notices exist.
            compose.waitUntil(timeoutMillis = 300_000) { notices.exists() }
            val ids = notices.readLines().map { UUID.fromString(it).toString() }
            check(ids.size == 2 && ids[0] != ids[1])
            tap("app_nav_inbox")
            val inbox = node("notification_inbox")
            val releaseCard = hasTestTag("inbox_entry_${ids[0]}")
            val noCandidatesCard = hasTestTag("inbox_entry_${ids[1]}")
            await(hasTestTag("inbox_refresh") and isEnabled())
            inbox.performScrollToNode(releaseCard)
            val releasedTitle = if (compose.activity.resources.configuration.locales[0].language == "bg") {
                "Доброволецът вече не е назначен по този случай"
            } else {
                "The responder is no longer assigned to this case"
            }
            await(hasAnyAncestor(releaseCard) and hasText(releasedTitle))
            inbox.performScrollToNode(noCandidatesCard)
            await(hasAnyAncestor(noCandidatesCard) and
                (hasText("No eligible responders found") or hasText("Няма намерени подходящи доброволци")))
            tap("inbox_open_case_${ids[1]}", scroll = true)
            checkOpenCase()
            mark("OBSERVED")

            compose.waitUntil(timeoutMillis = 300_000) { resolved.exists() }
            tap("case_refresh_owner_detail", scroll = true)
            checkOpenCase()
            mark("AFTER_RESOLUTION")
        } finally {
            notices.delete()
            resolved.delete()
        }
    }

    @Test
    fun authorSeesLateSpecialistApprovalAndStaffAssignmentOnTheOpenCase() {
        assumeTrue(args.getString("pilotLateSpecialist") == "true")
        requireRehearsal()
        val case = UUID.fromString(requireNotNull(args.getString("pilotCaseId"))).toString()
        val author = "demo-handoff-owner@example.invalid"
        val port = args.getString("pilotPolicyMailpitPort")?.toInt() ?: 18444
        require(port in 1..65535)
        val instrumentation = InstrumentationRegistry.getInstrumentation()
        val directory = checkNotNull(instrumentation.targetContext.getExternalFilesDir(null))
        val notice = File(directory, "new-assignment-notice-$case")
        val reference = hasText(case, substring = true) and hasAnyAncestor(hasTestTag("owner_case_detail"))
        val none = hasTestTag("case_response_no_candidates") and
            (hasText("No eligible responders were found.") or hasText("Няма намерени подходящи доброволци."))
        val waiting = hasTestTag("case_response_waiting_for_acceptance") and
            (hasText("Waiting for a responder to accept.") or hasText("Изчаква се доброволец да приеме сигнала."))
        val emptyContacts = hasAnyAncestor(hasTestTag("case_owner_contacts")) and
            (hasText("There are no currently verified contacts for this region.") or
                hasText("Няма контакти с валидно потвърждение за този регион."))
        val accepted = hasText("Accepted") or hasText("Поет")
        fun present(matcher: SemanticsMatcher) = compose.onAllNodes(matcher).fetchSemanticsNodes().isNotEmpty()
        fun mark(phase: String) {
            instrumentation.sendStatus(2, Bundle().apply { putString("stream", "\nPILOT_LATE_${phase}=$case\n") })
        }
        fun checkUnassigned() {
            await(reference)
            await(hasText("Open") or hasText("Отворен"))
            await(hasText("You can send messages when a responder is assigned.") or
                hasText("Можете да изпращате съобщения, когато има назначен доброволец."))
            check(!present(hasTestTag("case_chat_input")))
        }
        fun checkAssigned() {
            await(reference)
            await(accepted)
            await(hasTestTag("case_chat_input") and isEnabled())
            await(hasTestTag("case_cancel_form") and isEnabled() and
                (hasText("Request cancellation") or hasText("Поискайте анулиране")))
            check(!present(none) && !present(waiting) && !present(hasTestTag("case_owner_contacts")))
        }

        check(!notice.exists() || notice.delete()) { "Could not clear the assignment notice signal" }
        try {
            previousMailIds[author] = pilotMailpitMessage(port, author).id
            signIn(author)
            openReported(case)
            checkUnassigned()
            await(none)
            await(emptyContacts)
            compose.onNode(none).performScrollTo().assertIsDisplayed()
            compose.onNode(emptyContacts).performScrollTo().assertIsDisplayed()
            mark("WATCHING")

            // Staff approve an eligible specialist before assigning them; the author stays on the open case.
            await(waiting, timeoutMillis = 300_000)
            checkUnassigned()
            compose.onNode(waiting).performScrollTo().assertIsDisplayed()
            check(!present(none))
            mark("WAITING")

            await(accepted, timeoutMillis = 300_000)
            checkAssigned()
            val sent = "DEMO specialist coordination ${UUID.randomUUID()}"
            fill("case_chat_input", sent)
            tap("case_chat_send", scroll = true)
            compose.waitUntil(timeoutMillis = Timeout) { present(message(sent)) }
            mark("CHAT_SENT")

            compose.waitUntil(timeoutMillis = 300_000) { notice.exists() }
            val noticeId = UUID.fromString(notice.readText().trim()).toString()
            tap("app_nav_inbox")
            val card = hasTestTag("inbox_entry_$noticeId")
            await(hasTestTag("inbox_refresh") and isEnabled())
            node("notification_inbox").performScrollToNode(card)
            await(hasAnyAncestor(card) and
                (hasText("A responder was assigned to the case") or hasText("Към случая е назначен доброволец")))
            tap("inbox_open_case_$noticeId", scroll = true)
            checkAssigned()
            compose.waitUntil(timeoutMillis = Timeout) { present(message(sent)) }
            mark("OBSERVED")
        } finally {
            notice.delete()
        }
    }

    @Test
    fun keepsTheOriginalReportWhenAPublicationRetryConflicts() {
        val phase = args.getString("pilotPublicationConflictPhase")
        assumeTrue(phase == "submit" || phase == "recover")
        requireRehearsal()
        val instrumentation = InstrumentationRegistry.getInstrumentation()
        val email = "demo-publication-conflict@example.invalid"
        val original = "DEMO AC-06 publication conflict"
        val retry = hasTestTag("draft_publish") and isEnabled() and
            (hasText("Retry publication") or hasText("Опитай публикуването отново"))
        val conflict = hasTestTag("draft_publication_error") and
            (hasText("The service found a conflicting request. Check My cases for the original report.") or
                hasText("Услугата установи конфликт със съществуваща заявка. Проверете за първоначалния сигнал в „Моите сигнали“."))
        fun mark(stage: String) {
            instrumentation.sendStatus(2, Bundle().apply { putString("stream", "\nPILOT_PUBLICATION_$stage\n") })
        }
        fun checkFrozen(conflicted: Boolean) {
            if (conflicted) {
                await(conflict)
                await(hasTestTag("draft_archive") and isEnabled())
                node("draft_retry_needed").assertDoesNotExist()
                node("draft_publish").assertDoesNotExist()
            } else {
                await(retry)
                await(hasText("Publication needs confirmation.") or hasText("Публикуването очаква потвърждение."))
                await("draft_retry_needed")
                node("draft_archive").assertDoesNotExist()
            }
            tap("draft_details_tab", scroll = true)
            await("draft_description")
            check(manualFieldMatches("draft_description", original)) { "The frozen report text changed" }
            compose.onAllNodes(hasTestTag("draft_description") and hasSetTextAction()).assertCountEquals(0)
            node("draft_location_tab").assertDoesNotExist()
            node("draft_ugc_consent").assertDoesNotExist()
            node("owner_case_confirmation").assertDoesNotExist()
        }
        fun checkOriginalDetail(case: String) {
            val detail = hasAnyAncestor(hasTestTag("owner_case_detail"))
            await(detail and hasText(case, substring = true))
            await(detail and (hasText("Open") or hasText("Отворен")))
            compose.waitUntil(timeoutMillis = Timeout) {
                compose.onAllNodes(detail and hasText(original)).fetchSemanticsNodes().isNotEmpty()
            }
        }
        fun checkSingleReport(case: String) {
            val card = hasTestTag("case_card_$case") and hasAnyAncestor(hasTestTag("case_mine_list"))
            await(card)
            val reportCard = SemanticsMatcher("reported case card") {
                it.config.getOrNull(SemanticsProperties.TestTag)?.startsWith("case_card_") == true
            }
            compose.onAllNodes(reportCard and hasAnyAncestor(hasTestTag("case_mine_list"))).assertCountEquals(1)
            node("case_mine_more").assertDoesNotExist()
        }
        if (phase == "submit") {
            val receipt = File(checkNotNull(instrumentation.targetContext.getExternalFilesDir(null)), "publication-original-id")
            check(!receipt.exists() || receipt.delete()) { "Could not clear the case receipt signal" }
            try {
                val port = args.getString("pilotPolicyMailpitPort")?.toInt() ?: 18444
                require(port in 1..65535)
                previousMailIds[email] = pilotMailpitMessage(port, email).id
                signIn(email)
                prepareReportDetails()
                fill("draft_description", original)
                tap("draft_ugc_consent", scroll = true)
                await("draft_saved")
                tap("draft_publish", scroll = true)
                checkFrozen(conflicted = false)
                await(hasTestTag("draft_publication_error") and
                    (hasText("Could not reach the reporting service.") or hasText("Услугата за сигнали е недостъпна.")))
                mark("LOST_RECEIPT")
                compose.waitUntil(timeoutMillis = 180_000) { receipt.isFile }
                val case = UUID.fromString(receipt.readText().trim()).toString()
                tap("draft_publish", scroll = true)
                await(conflict)
                compose.onNode(conflict).assertIsDisplayed()
                checkFrozen(conflicted = true)
                mark("CONFLICT")
                tap("app_nav_mine")
                checkSingleReport(case)
                tap("case_card_$case")
                checkOriginalDetail(case)
                node("owner_case_confirmation").assertDoesNotExist()
                tap("app_nav_report")
                checkFrozen(conflicted = true)
                mark("ORIGINAL_FOUND")
            } finally {
                receipt.delete()
            }
        } else {
            val case = UUID.fromString(requireNotNull(args.getString("pilotCaseId"))).toString()
            await(hasTestTag("auth_account_action") and (hasText("Profile") or hasText("Профил")))
            checkFrozen(conflicted = true)
            mark("READY_ARCHIVE")
            tap("draft_archive", scroll = true)
            await("draft_archive_view")
            tap("draft_archive_view")
            await("draft_archive_description")
            check(manualFieldMatches("draft_archive_description", original)) { "Archived report text changed" }
            compose.onAllNodes(hasTestTag("draft_archive_description") and hasSetTextAction()).assertCountEquals(0)
            tap("draft_archive_cancel", scroll = true)
            node("owner_case_confirmation").assertDoesNotExist()
            await("draft_saved")
            tap("draft_details_tab")
            await("draft_description")
            check(manualFieldMatches("draft_description", "")) { "The archived report was copied into the new draft" }
            compose.onNode(hasTestTag("draft_description") and hasSetTextAction()).assertExists()
            node("draft_retry_needed").assertDoesNotExist()
            node("draft_publication_error").assertDoesNotExist()
            node("draft_publish").assertIsNotEnabled()
            tap("app_nav_mine")
            checkSingleReport(case)
            tap("case_card_$case")
            checkOriginalDetail(case)
            node("owner_case_confirmation").assertDoesNotExist()
            mark("RECOVERED")
        }
    }

    @Test
    fun keepsGuestDraftAndPublicDirectoryUsableWhenNearbyStyleFails() {
        val phase = args.getString("pilotMapUnavailablePhase")
        assumeTrue(phase == "prepare" || phase == "restart")
        requireRehearsal()
        val case = UUID.fromString(requireNotNull(args.getString("pilotCaseId"))).toString()
        val region = UUID.fromString(requireNotNull(args.getString("pilotRegionId"))).toString()
        val description = "DEMO unsent draft during map outage"
        val contactName = "Synthetic Map Directory Fixture"
        val guest = hasTestTag("auth_account_action") and (hasText("Sign in") or hasText("Вход"))
        val failed = hasTestTag("case_nearby_map_status") and
            (hasText("Map unavailable. The list and regional contacts are still available.") or
                hasText("Картата е недостъпна. Списъкът и регионалните контакти са достъпни."))
        fun mark(stage: String) {
            InstrumentationRegistry.getInstrumentation().sendStatus(2, Bundle().apply {
                putString("stream", "\nPILOT_MAP_UNAVAILABLE_$stage\n")
            })
        }
        fun checkDraft() {
            tap("app_nav_report")
            await("draft_saved")
            tap("draft_location_tab")
            await("location_confirmed")
            check(manualFieldMatches("latitude_input", Latitude) && manualFieldMatches("longitude_input", Longitude)) {
                "The confirmed draft point changed"
            }
            tap("draft_details_tab")
            await("draft_description")
            check(manualFieldMatches("draft_description", description)) { "The unsent draft text changed" }
            node("owner_case_confirmation").assertDoesNotExist()
        }

        await(guest)
        if (phase == "prepare") {
            prepareReportDetails()
            fill("draft_description", description)
            await("draft_saved")
        }
        checkDraft()
        mark("DRAFT")
        tap("app_nav_nearby")
        val list = node("case_nearby_list")
        list.performScrollToNode(hasTestTag("case_nearby_map"))
        await(failed)
        compose.onNode(failed).performScrollTo().assertIsDisplayed()
        node("case_search_area").assertDoesNotExist()
        mark("STYLE_FAILED")
        list.performScrollToNode(hasTestTag("case_nearby_refresh"))
        tap("case_nearby_refresh")
        list.performScrollToNode(hasTestTag("case_card_$case"))
        tap("case_card_$case")
        val detail = hasAnyAncestor(hasTestTag("case_public_detail"))
        await(detail and (hasText("Open") or hasText("Отворен")))
        await(detail and (hasText("Case reported") or hasText("Подаден сигнал")))
        node("assignment_open_directions").assertDoesNotExist()
        mark("CASE")
        list.performScrollToNode(hasTestTag("case_close_public_detail"))
        tap("case_close_public_detail")
        list.performScrollToNode(hasTestTag("case_regional_contacts_toggle"))
        tap("case_regional_contacts_toggle")
        tap("case_region_$region", scroll = true)
        val directoryEntry = hasAnyAncestor(hasTestTag("case_regional_contacts")) and hasText(contactName)
        await(directoryEntry)
        compose.onNode(directoryEntry).performScrollTo().assertIsDisplayed()
        mark("CONTACT")
        checkDraft()
        await(guest)
        mark("RETURNED")
    }

    @Test
    fun searchesTwoNativeMapViewportsAndRestoresThePublicList() {
        assumeTrue(args.getString("pilotViewportSearch") == "true")
        requireRehearsal()
        val a = UUID.fromString(requireNotNull(args.getString("pilotCaseA"))).toString()
        val b = UUID.fromString(requireNotNull(args.getString("pilotCaseB"))).toString()
        require(a != b)
        val list = node("case_nearby_list")
        val dog = hasText("Dog") or hasText("Куче")
        val cat = hasText("Cat") or hasText("Котка")
        fun mark(stage: String) {
            InstrumentationRegistry.getInstrumentation().sendStatus(2, Bundle().apply {
                putString("stream", "\nPILOT_VIEWPORT_$stage\n")
            })
        }
        fun scrollTo(tag: String) {
            compose.waitUntil(timeoutMillis = Timeout) {
                runCatching { list.performScrollToNode(hasTestTag(tag)) }.isSuccess
            }
        }
        fun checkList(hasA: Boolean, hasB: Boolean) {
            scrollTo("case_nearby_refresh")
            compose.waitUntil(timeoutMillis = Timeout) {
                val cardsA = compose.onAllNodes(hasTestTag("case_card_$a")).fetchSemanticsNodes()
                val cardsB = compose.onAllNodes(hasTestTag("case_card_$b")).fetchSemanticsNodes()
                cardsA.size == (if (hasA) 1 else 0) && cardsB.size == (if (hasB) 1 else 0)
            }
        }
        fun searchAround(case: String, animal: SemanticsMatcher) {
            scrollTo("case_card_$case")
            tap("case_card_$case")
            await(animal and hasAnyAncestor(hasTestTag("case_public_detail")))
            scrollTo("case_center_map")
            tap("case_center_map")
            scrollTo("case_search_area")
            await(hasTestTag("case_search_area") and isEnabled())
            tap("case_search_area")
            checkList(hasA = case == a, hasB = case == b)
            // Hit the actual drawn marker after the area search closed the previously selected detail.
            scrollTo("case_nearby_map")
            node("case_nearby_map").performScrollTo().performTouchInput { click(center) }
            await(animal and hasAnyAncestor(hasTestTag("case_public_detail")))
        }
        fun clearArea() {
            scrollTo("case_clear_area")
            tap("case_clear_area")
            checkList(hasA = true, hasB = true)
        }

        tap("app_nav_nearby")
        scrollTo("case_nearby_map")
        await(hasTestTag("case_search_area") and isEnabled())
        checkList(hasA = true, hasB = true)
        mark("INITIAL")
        searchAround(a, dog)
        mark("A")
        clearArea()
        searchAround(b, cat)
        mark("B")
        tap("app_nav_mine")
        tap("app_nav_nearby")
        checkList(hasA = false, hasB = true)
        clearArea()
        mark("RESET")
    }

    @Test
    fun keepsTheEligibilityInboxAvailableWhenSystemNotificationsAreDenied() {
        val phase = args.getString("pilotDeniedPushPhase")
        assumeTrue(phase in setOf("allowed", "receive", "restart"))
        requireRehearsal()
        check(Build.VERSION.SDK_INT >= 33)
        val instrumentation = InstrumentationRegistry.getInstrumentation()
        val context = instrumentation.targetContext
        val allowed = phase == "allowed"
        val permission = context.checkSelfPermission(Manifest.permission.POST_NOTIFICATIONS)
        check(permission == if (allowed) PackageManager.PERMISSION_GRANTED else PackageManager.PERMISSION_DENIED) {
            "The installed app's notification permission differs from the requested rehearsal phase"
        }
        check(context.getSystemService(NotificationManager::class.java).areNotificationsEnabled() == allowed) {
            "The system notification switch differs from the requested rehearsal phase"
        }
        val empty = hasText("You have no notifications yet.") or hasText("Все още нямате известия.")
        val unread = hasText("Unread") or hasText("Непрочетено")
        val read = hasText("Read") or hasText("Прочетено")
        fun mark(stage: String) {
            instrumentation.sendStatus(2, Bundle().apply { putString("stream", "\nPILOT_DENIED_$stage\n") })
        }
        if (allowed) {
            val email = "demo-denied-volunteer@example.invalid"
            val port = args.getString("pilotPolicyMailpitPort")?.toInt() ?: 18444
            require(port in 1..65535)
            previousMailIds[email] = pilotMailpitMessage(port, email).id
            signIn(email)
        }
        tap("app_nav_inbox")
        await(hasText("Push is unavailable in this build.") or hasText("Насочените известия са недостъпни в тази версия."))
        node("push_enable").assertDoesNotExist()
        node("push_disable").assertDoesNotExist()
        if (phase != "restart") {
            await(empty)
            compose.onAllNodes(unread).assertCountEquals(0)
            compose.onAllNodes(read).assertCountEquals(0)
        }
        if (allowed) return

        val (case, notice) = if (phase == "receive") {
            val signal = File(checkNotNull(context.getExternalFilesDir(null)), "denied-inbox-ids")
            check(!signal.exists() || signal.delete()) { "Could not clear the inbox rehearsal signal" }
            mark("EMPTY")
            try {
                compose.waitUntil(timeoutMillis = 180_000) { signal.exists() }
                val ids = signal.readLines().map { UUID.fromString(it).toString() }
                check(ids.size == 2 && ids[0] != ids[1])
                if (compose.onAllNodes(empty).fetchSemanticsNodes().isNotEmpty()) {
                    compose.onNode(empty).assertIsDisplayed()
                    tap("inbox_refresh")
                    mark("REFRESHED")
                }
                ids[0] to ids[1]
            } finally {
                signal.delete()
            }
        } else {
            UUID.fromString(requireNotNull(args.getString("pilotCaseId"))).toString() to
                UUID.fromString(requireNotNull(args.getString("pilotNoticeId"))).toString()
        }
        val card = hasTestTag("inbox_entry_$notice")
        val inCard = hasAnyAncestor(card)
        val fresh = hasTestTag("inbox_open_case_$notice") and isEnabled()
        val title = hasText("New case you may be able to help with") or hasText("Нов случай, по който може да помогнете")
        fun findCard() {
            await(hasTestTag("inbox_refresh") and isEnabled())
            node("notification_inbox").performScrollToNode(card)
            await(title and inCard)
            await(fresh and inCard)
            node("inbox_cached").assertDoesNotExist()
        }
        fun openOffer() {
            tap("inbox_open_case_$notice", scroll = true)
            await(hasText(case, substring = true) and hasAnyAncestor(hasTestTag("inbox_assignment_case")))
            val accept = hasTestTag("assignment_claim_$case") and isEnabled()
            await(accept)
            compose.onNode(accept).performScrollTo().assertIsDisplayed()
            node("assignment_release_reason").assertDoesNotExist()
            node("case_chat_input").assertDoesNotExist()
        }
        findCard()
        if (phase == "receive") {
            await(unread and inCard)
            compose.onAllNodes(unread).assertCountEquals(1)
            mark("UNREAD")
            openOffer()
            tap("assignment_detail_back", scroll = true)
            findCard()
            await(unread and inCard)
            tap("inbox_mark_read_$notice", scroll = true)
        }
        await(read and inCard)
        compose.onAllNodes(unread).assertCountEquals(0)
        node("inbox_mark_read_$notice").assertDoesNotExist()
        if (phase == "restart") openOffer()
        mark(if (phase == "receive") "READ" else "OBSERVED")
    }

    @Test
    fun notifiesTheAuthorWhenAnUrgentCaseRemainsUnclaimed() {
        assumeTrue(args.getString("pilotUrgentNoResponse") == "true")
        requireRehearsal()
        val case = UUID.fromString(requireNotNull(args.getString("pilotCaseId"))).toString()
        val deadline = requireNotNull(args.getString("pilotDeadlineEpochMs")).toLong()
        val author = "demo-handoff-owner@example.invalid"
        val port = args.getString("pilotPolicyMailpitPort")?.toInt() ?: 18444
        require(port in 1..65535)
        val instrumentation = InstrumentationRegistry.getInstrumentation()
        val directory = checkNotNull(instrumentation.targetContext.getExternalFilesDir(null))
        val signal = File(directory, "urgent-no-response-$case")
        val reference = hasText(case, substring = true) and hasAnyAncestor(hasTestTag("owner_case_detail"))
        val waiting = hasTestTag("case_response_waiting_for_acceptance") and
            (hasText("Waiting for a responder to accept.") or hasText("Изчаква се доброволец да приеме сигнала."))
        val noticeTitle = hasText("No response yet") or hasText("Все още няма отговор")
        fun mark(phase: String) {
            instrumentation.sendStatus(2, Bundle().apply { putString("stream", "\nPILOT_URGENT_${phase}=$case\n") })
        }
        fun checkWaiting() {
            await(reference)
            await(hasText("Open") or hasText("Отворен"))
            await(waiting)
            compose.onNode(waiting).performScrollTo().assertIsDisplayed()
            await(hasText("You can send messages when a responder is assigned.") or
                hasText("Можете да изпращате съобщения, когато има назначен доброволец."))
            node("case_chat_input").assertDoesNotExist()
            node("case_response_no_candidates").assertDoesNotExist()
        }

        check(!signal.exists() || signal.delete()) { "Could not clear the notice signal" }
        try {
            previousMailIds[author] = pilotMailpitMessage(port, author).id
            signIn(author)
            tap("app_nav_inbox")
            await(hasText("You have no notifications yet.") or hasText("Все още нямате известия."))
            tap("inbox_back")
            openReported(case)
            checkWaiting()
            check(System.currentTimeMillis() < deadline) { "The pre-deadline observation was too late" }
            mark("WATCHING")

            // Keep the case open while the worker observes the real fifteen-minute urgent deadline.
            compose.waitUntil(timeoutMillis = 17 * 60_000L) { signal.exists() }
            val noticeId = UUID.fromString(signal.readText().trim()).toString()
            check(System.currentTimeMillis() >= deadline) { "The notice arrived before the configured deadline" }
            checkWaiting()
            val shownOnCase = compose.onAllNodes(noticeTitle and hasAnyAncestor(hasTestTag("owner_case_detail")))
                .fetchSemanticsNodes().isNotEmpty()
            mark(if (shownOnCase) "CASE_SHOWS_NOTICE" else "CASE_SHOWS_WAITING")

            tap("app_nav_inbox")
            await(hasTestTag("inbox_refresh") and isEnabled())
            val card = hasTestTag("inbox_entry_$noticeId")
            node("notification_inbox").performScrollToNode(card)
            val title = noticeTitle and hasAnyAncestor(card)
            await(title)
            compose.onNode(title).performScrollTo().assertIsDisplayed()
            tap("inbox_open_case_$noticeId", scroll = true)
            checkWaiting()
            mark("OBSERVED")
        } finally {
            signal.delete()
        }
    }

    @Test
    fun retriesLostProgressAndReconcilesConflictsOnTheSameCase() {
        assumeTrue(args.getString("pilotProgressConflict") == "true")
        requireRehearsal()
        val case = UUID.fromString(requireNotNull(args.getString("pilotCaseId"))).toString()
        val email = "demo-progress-first@example.invalid"
        val port = args.getString("pilotPolicyMailpitPort")?.toInt() ?: 18444
        require(port in 1..65535)
        val instrumentation = InstrumentationRegistry.getInstrumentation()
        val directory = checkNotNull(instrumentation.targetContext.getExternalFilesDir(null))
        val retry = File(directory, "progress-retry-$case")
        val conflict = File(directory, "progress-conflict-$case")
        val replacement = File(directory, "progress-replacement-$case")
        val signals = listOf(retry, conflict, replacement)
        val timeline = hasAnyAncestor(hasTestTag("case_timeline"))
        val departed = timeline and (hasText("On the way") or hasText("На път"))
        val arrived = timeline and (hasText("Arrived at the scene") or hasText("Пристигане на място"))
        val specialist = timeline and (hasText("Specialist requested") or hasText("Поискана е помощ от специалист"))
        val accepted = hasText("Accepted") or hasText("Поет")
        val assigned = hasText("Assigned to you") or hasText("Случаят е възложен на вас")
        val reference = hasText(case, substring = true) and hasAnyAncestor(hasTestTag("accepted_case_list"))
        val privateDescription = hasText("DEMO progress concurrency")
        val privateLandmark = hasText("DEMO progress landmark", substring = true)
        fun present(matcher: SemanticsMatcher) = compose.onAllNodes(matcher).fetchSemanticsNodes().isNotEmpty()
        fun mark(phase: String) {
            instrumentation.sendStatus(2, Bundle().apply { putString("stream", "\nPILOT_PROGRESS_${phase}=$case\n") })
        }
        fun submit(milestone: String, ready: File? = null) {
            tap("case_progress_form", scroll = true)
            select("case_milestone", milestone)
            if (ready != null) compose.waitUntil(timeoutMillis = 300_000) { ready.exists() }
            tap("case_progress_submit", scroll = true)
        }
        fun checkPrivateAccess() {
            await(reference)
            await(assigned)
            await("assignment_open_directions")
            await("case_chat_input")
            compose.waitUntil(timeoutMillis = Timeout) {
                present(privatePoint()) && present(privateDescription) && present(privateLandmark)
            }
        }
        fun checkPrivateAccessEnded() {
            val controls = listOf("case_chat", "assignment_open_directions", "case_progress_form", "case_complete_form",
                "assignment_release_reason", "assignment_retry")
            check(controls.none { present(hasTestTag(it)) }) { "A private assignment action remained available" }
            check(listOf(assigned, privatePoint(), privateDescription, privateLandmark, specialist).none(::present)) {
                "The former assignee still saw private assignment data"
            }
        }

        check(signals.all { !it.exists() || it.delete() }) { "Could not clear the progress rehearsal signals" }
        try {
            previousMailIds[email] = pilotMailpitMessage(port, email).id
            signIn(email)
            tap("app_nav_mine")
            tap("case_mine_accepted")
            tap("case_card_$case", scroll = true)
            checkPrivateAccess()
            submit("departed")
            val retryAction = hasTestTag("assignment_retry") and isEnabled() and
                (hasText("Retry original action") or hasText("Повторете първоначалното действие"))
            await(retryAction)
            await(hasText("Could not reach the service. Check your connection and try again.") or
                hasText("Няма връзка с услугата. Проверете интернет връзката си и опитайте отново."))
            await(departed)
            compose.onNode(retryAction).performScrollTo().assertIsDisplayed()
            mark("RETRY_OFFERED")
            compose.waitUntil(timeoutMillis = 300_000) { retry.exists() }
            tap("assignment_retry", scroll = true)
            await("case_progress_form")
            await(hasText("In progress") or hasText("В процес на работа"))
            await(departed)
            compose.onAllNodes(departed).assertCountEquals(1)
            node("assignment_retry").assertDoesNotExist()
            mark("DEPARTED")

            // Staff record a milestone after this Android request leaves the device.
            submit("arrived", conflict)
            await(hasText("The case changed. Review the latest status before choosing an action.") or
                hasText("Случаят е променен. Проверете текущия статус, преди да предприемете действие."))
            checkPrivateAccess()
            await(specialist)
            compose.onAllNodes(departed).assertCountEquals(1)
            compose.onAllNodes(arrived).assertCountEquals(0)
            node("assignment_retry").assertDoesNotExist()
            mark("CONFLICT")

            // The volunteer chooses the action again from the updated view. This time staff replace them.
            submit("arrived", replacement)
            await(hasText("Access to this case has changed. Refresh to check again.") or
                hasText("Достъпът до случая е променен. Обновете, за да проверите отново."))
            await(reference)
            await(accepted)
            await(departed)
            checkPrivateAccessEnded()
            compose.onAllNodes(arrived).assertCountEquals(0)
            mark("REVOKED")

            tap("assignment_detail_back", scroll = true)
            await(hasText("There are no accepted cases to show.") or hasText("Няма приети случаи за показване."))
            node("case_card_$case").assertDoesNotExist()
            tap("app_nav_nearby")
            tap("case_card_$case")
            val publicDetail = hasAnyAncestor(hasTestTag("case_public_detail"))
            await(accepted and publicDetail)
            await(departed and publicDetail)
            checkPrivateAccessEnded()
            compose.onAllNodes(arrived).assertCountEquals(0)
            mark("OBSERVED")
        } finally {
            signals.forEach { it.delete() }
        }
    }

    private fun specialistCases(phase: String): Pair<String, String> {
        assumeTrue(args.getString("pilotSpecialistPhase") == phase)
        requireRehearsal()
        val a = UUID.fromString(requireNotNull(args.getString("pilotSpecialistCaseA"))).toString()
        val b = UUID.fromString(requireNotNull(args.getString("pilotSpecialistCaseB"))).toString()
        require(a != b) { "The specialist rehearsal needs two distinct published cases" }
        return a to b
    }

    private fun openSpecialistProfile() {
        await(hasTestTag("auth_account_action") and (hasText("Profile") or hasText("Профил")))
        tap("app_nav_mine")
        tap("auth_account_action")
        tap("responder_entry", scroll = true)
        refreshSpecialistProfile()
    }

    private fun refreshSpecialistProfile() {
        val refresh = hasTestTag("responder_refresh") and isEnabled()
        await(refresh)
        compose.onNode(refresh).performScrollTo().performClick()
        await(refresh)
    }

    @Test
    fun preparesAnActiveVolunteerForAccountDeletion() {
        assumeTrue(args.getString("pilotDeletionProbe") == "true")
        requireRehearsal()
        signIn("demo-deletion-reporter-${UUID.randomUUID()}@example.invalid")
        finishReporterOnboarding()
        val case = publishCase(Description, loseReceipt = false)
        signOut()

        signIn("demo-deletion-volunteer-$case@example.invalid")
        finishResponderOnboarding()
        tap("assignment_claim_$case", scroll = true)
        await(privatePoint())
        await("assignment_release_reason")
        InstrumentationRegistry.getInstrumentation().sendStatus(2, Bundle().apply {
            putString("stream", "\nPILOT_DELETION_CASE=$case\n")
        })
    }

    @Test
    fun deletesTheSignedInVolunteerWithAnActiveAssignment() {
        assumeTrue(args.getString("pilotDeletionProbe") == "true")
        requireRehearsal()
        val case = UUID.fromString(requireNotNull(args.getString("pilotDeletionCase"))).toString()
        val email = "demo-deletion-volunteer-$case@example.invalid"
        val guest = hasTestTag("auth_account_action") and (hasText("Sign in") or hasText("Вход"))
        await(hasTestTag("auth_account_action") and (hasText("Profile") or hasText("Профил")))
        tap("app_nav_mine")
        tap("case_mine_accepted")
        tap("case_card_$case", scroll = true)
        await(hasText(Description))
        await(privatePoint())
        await("assignment_release_reason")

        tap("auth_account_action")
        tap("auth_account_settings", scroll = true)
        tap("auth_delete", scroll = true)
        val port = args.getString("pilotPolicyMailpitPort")?.toInt() ?: 18444
        require(port in 1..65535)
        val previousMail = pilotMailpitMessage(port, email).id
        tap("auth_send_deletion_code", scroll = true)
        await("auth_deletion_code")
        node("auth_confirm_deletion").assertIsNotEnabled()
        val proof = pilotMailpitMessage(port, email, previousMail)
        fill("auth_deletion_code", proof.code)
        tap("auth_confirm_deletion", scroll = true)
        await(hasText("Personal data cleanup is due by", substring = true) or
            hasText("Срокът за изчистване на личните данни е", substring = true))
        tap("auth_close", scroll = true)
        await(guest)
        tap("app_nav_mine")
        await(hasText("Sign in to view your reports.") or hasText("Влезте в профила си, за да видите своите сигнали."))
        node("case_mine_accepted").assertDoesNotExist()
        node("case_card_$case").assertDoesNotExist()
        node("assignment_release_reason").assertDoesNotExist()
        assertPublicOnly()
    }

    @Test
    fun publishesACaseForTheParticipantBlock() {
        assumeTrue(args.getString("pilotBlockProbe") == "true")
        requireRehearsal()
        val run = UUID.randomUUID()
        signIn("demo-block-reporter-$run@example.invalid")
        finishReporterOnboarding()
        val case = publishCase(Description, loseReceipt = false)
        InstrumentationRegistry.getInstrumentation().sendStatus(2, Bundle().apply {
            putString("stream", "\nPILOT_BLOCK_CASE=$case\n")
        })
    }

    @Test
    fun reporterBlocksTheVolunteerAfterExchangingMessages() {
        assumeTrue(args.getString("pilotBlockProbe") == "true")
        requireRehearsal()
        val case = UUID.fromString(requireNotNull(args.getString("pilotBlockCase"))).toString()
        openReported(case)
        await("case_block_participant")
        fill("case_chat_input", ReporterMessage)
        tap("case_chat_send", scroll = true)
        await(message(ResponderMessage), timeoutMillis = 60_000)
        tap("case_block_participant", scroll = true)
        tap("case_block_confirm")
        await("case_unblock_participant")
    }

    @Test
    fun blockedVolunteerLosesPrivateChatOnTheOpenAssignment() {
        assumeTrue(args.getString("pilotBlockProbe") == "true")
        requireRehearsal()
        val case = UUID.fromString(requireNotNull(args.getString("pilotBlockCase"))).toString()
        signIn("demo-block-volunteer-$case@example.invalid")
        finishResponderOnboarding()
        tap("assignment_claim_$case", scroll = true)
        await(privatePoint())
        await(hasText(Description))
        await("assignment_release_reason")
        InstrumentationRegistry.getInstrumentation().sendStatus(2, Bundle().apply {
            putString("stream", "\nPILOT_BLOCK_VOLUNTEER_READY=$case\n")
        })
        await(message(ReporterMessage), timeoutMillis = 150_000)
        fill("case_chat_input", ResponderMessage)
        tap("case_chat_send", scroll = true)

        // The reporter blocks after reading this reply on a second device.
        await(hasText("Open") or hasText("Отворен"), timeoutMillis = 60_000)
        await(hasText(case, substring = true) and hasAnyAncestor(hasTestTag("responder_screen")))
        node("assignment_detail_back").assertExists()
        assertPublicOnly()
        compose.onNode(message(ReporterMessage)).assertDoesNotExist()
        node("case_chat_input").assertDoesNotExist()
        node("assignment_release_reason").assertDoesNotExist()
        node("assignment_claim_$case").assertDoesNotExist()
    }

    @Test
    fun offersAnotherReportersCaseButExcludesTheVolunteersOwnCase() {
        assumeTrue(args.getString("pilotOwnCaseProbe") == "true")
        requireRehearsal()
        val run = UUID.randomUUID()
        val peer = "demo-peer-$run@example.invalid"
        val volunteer = "demo-volunteer-$run@example.invalid"
        val peerNote = "DEMO other reporter's case $run"
        val ownNote = "DEMO volunteer's own report $run"

        signIn(peer)
        finishResponderOnboarding()
        val peerCase = publishCase(peerNote, loseReceipt = false)
        signOut()

        signIn(volunteer)
        finishResponderOnboarding()
        val ownCase = publishCase(ownNote, loseReceipt = false)
        openReportedFromList(ownCase)
        await(hasText(ownNote))
        node("assignment_claim_$ownCase").assertDoesNotExist()
        signOut()

        signIn(peer)
        checkVolunteerOffers(ownCase = peerCase, otherCase = ownCase)
        signOut()

        signIn(volunteer)
        checkVolunteerOffers(ownCase, otherCase = peerCase)
        tap("assignment_claim_$peerCase", scroll = true)
        await("assignment_release_reason")
        await(hasText(peerNote))
        InstrumentationRegistry.getInstrumentation().sendStatus(2, Bundle().apply {
            putString("stream", "\nPILOT_OWN_CASE=$ownCase\nPILOT_PEER_CASE=$peerCase\n")
        })
    }

    private fun checkVolunteerOffers(ownCase: String, otherCase: String) {
        tap("app_nav_mine")
        tap("auth_account_action")
        tap("responder_entry", scroll = true)
        val offer = hasTestTag("assignment_claim_$otherCase") and isEnabled()
        await(offer)
        compose.onNode(offer).performScrollTo().assertIsDisplayed()
        node("responder_cases_next").assertDoesNotExist()
        node("responder_case_$ownCase").assertDoesNotExist()
        node("assignment_claim_$ownCase").assertDoesNotExist()
    }

    @Test
    fun showsTheOutcomeOfTwoRespondersClaimingTheSameCase() {
        assumeTrue(args.getString("pilotClaimRace") == "true")
        requireRehearsal()
        val case = UUID.fromString(requireNotNull(args.getString("pilotCaseId"))).toString()
        val role = requireNotNull(args.getString("pilotClaimRole"))
        require(role == "first" || role == "second")
        val email = "demo-claim-$role@example.invalid"
        val port = args.getString("pilotPolicyMailpitPort")?.toInt() ?: 18444
        require(port in 1..65535)
        val instrumentation = InstrumentationRegistry.getInstrumentation()
        val directory = checkNotNull(instrumentation.targetContext.getExternalFilesDir(null))
        val start = File(directory, "claim-start-$case")
        val offer = hasTestTag("assignment_claim_$case") and isEnabled()
        val assigned = hasText("Assigned to you") or hasText("Случаят е възложен на вас")
        val conflict = hasText("The case changed. Review the latest status before choosing an action.") or
            hasText("Случаят е променен. Проверете текущия статус, преди да предприемете действие.")
        val accepted = hasText("Accepted") or hasText("Поет")
        val privateFields = listOf(
            privatePoint(), hasText("DEMO simultaneous claim"), hasText("DEMO claim landmark", substring = true),
        )
        val privateActions = listOf(
            "assignment_open_directions", "assignment_release_reason", "case_progress_form", "case_complete_form",
            "case_chat", "case_chat_input", "case_chat_send",
        )
        fun present(matcher: SemanticsMatcher) = compose.onAllNodes(matcher).fetchSemanticsNodes().isNotEmpty()
        fun mark(stage: String) {
            instrumentation.sendStatus(2, Bundle().apply { putString("stream", "\nPILOT_CLAIM_${stage}=$role:$case\n") })
        }
        fun checkAssigned() {
            await(assigned)
            compose.waitUntil(timeoutMillis = Timeout) { privateFields.all(::present) }
            privateActions.forEach { await(it) }
            await(hasText("No messages yet.") or hasText("Все още няма съобщения."))
        }
        fun checkPublic() {
            val contact = hasText("Reporter’s phone:", substring = true) or hasText("Телефон", substring = true)
            check(privateFields.none(::present) && !present(assigned) && !present(contact)) {
                "The losing responder saw private case information"
            }
            check(privateActions.none { present(hasTestTag(it)) } && !present(openPhotoAction()) &&
                !present(renderedPhoto()) && !present(hasTestTag("case_owner_contacts"))) {
                "The losing responder saw private actions, contacts or media"
            }
            node("assignment_claim_$case").assertDoesNotExist()
            node("assignment_retry").assertDoesNotExist()
        }

        check(!start.exists() || start.delete()) { "Could not clear the claim rehearsal signal" }
        try {
            previousMailIds[email] = pilotMailpitMessage(port, email).id
            signIn(email)
            tap("app_nav_mine")
            tap("auth_account_action")
            tap("responder_entry", scroll = true)
            await(offer)
            compose.onNode(offer).performScrollTo().assertIsDisplayed()
            mark("READY")
            compose.waitUntil(timeoutMillis = 180_000) { start.exists() }
            compose.onNode(offer).performClick()
            await(assigned or conflict)
            val won = present(assigned)
            await(hasText(case, substring = true) and hasAnyAncestor(hasTestTag("responder_screen")))
            await(accepted)
            if (won) {
                checkAssigned()
                check(!present(conflict)) { "The successful claim also displayed a conflict" }
                mark("WON")
            } else {
                compose.onNode(conflict).performScrollTo().assertIsDisplayed()
                checkPublic()
                mark("LOST")
                tap("assignment_refresh", scroll = true)
                compose.waitUntil(timeoutMillis = Timeout) { !present(conflict) && present(accepted) }
                checkPublic()
            }

            tap("app_nav_mine")
            tap("case_mine_accepted")
            if (won) {
                tap("case_card_$case", scroll = true)
                await(hasText(case, substring = true) and hasAnyAncestor(hasTestTag("accepted_case_list")))
                checkAssigned()
            } else {
                await(hasText("There are no accepted cases to show.") or hasText("Няма приети случаи за показване."))
                node("case_card_$case").assertDoesNotExist()
                tap("app_nav_nearby")
                tap("case_card_$case")
                await(accepted and hasAnyAncestor(hasTestTag("case_public_detail")))
                checkPublic()
            }
            mark("OBSERVED")
        } finally {
            start.delete()
        }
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
        val case = publishCase("$Description $run", loseReceipt = true)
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

    @Test
    fun publishesAndAcceptsAnOrdinaryCaseWithoutPhotos() {
        assumeTrue(args.getString("pilotWithoutPhotos") == "true")
        requireRehearsal()
        val reporter = "demo-no-photo-reporter@example.invalid"
        val volunteer = "demo-no-photo-volunteer@example.invalid"
        val port = args.getString("pilotPolicyMailpitPort")?.toInt() ?: 18444
        require(port in 1..65535)
        val instrumentation = InstrumentationRegistry.getInstrumentation()
        fun mark(stage: String, case: String) {
            instrumentation.sendStatus(2, Bundle().apply { putString("stream", "\nPILOT_NO_PHOTO_${stage}=$case\n") })
        }
        fun assertEmptyPhotos() {
            val attachment = SemanticsMatcher("photo status") {
                it.config.getOrNull(SemanticsProperties.TestTag)?.startsWith("photo_status_") == true
            }
            compose.onAllNodes(attachment or openPhotoAction() or renderedPhoto()).assertCountEquals(0)
        }

        previousMailIds[reporter] = pilotMailpitMessage(port, reporter).id
        signIn(reporter)
        val case = UUID.fromString(publishCase("DEMO ordinary case without photos", loseReceipt = false)).toString()
        mark("PUBLISHED", case)
        val reference = hasText(case, substring = true)
        openReportedFromList(case)
        await(reference and hasAnyAncestor(hasTestTag("owner_case_detail")))
        await(hasText("Open") or hasText("Отворен"))
        await(hasTestTag("photo_library") and isEnabled())
        await(hasTestTag("photo_camera") and isEnabled())
        assertEmptyPhotos()
        node("photo_upload").assertDoesNotExist()

        signOut()

        previousMailIds[volunteer] = pilotMailpitMessage(port, volunteer).id
        signIn(volunteer)
        tap("app_nav_inbox")
        val title = hasText("New case you may be able to help with") or hasText("Нов случай, по който може да помогнете")
        val empty = hasText("You have no notifications yet.") or hasText("Все още нямате известия.")
        await(hasTestTag("inbox_refresh") and isEnabled())
        val deadline = SystemClock.elapsedRealtime() + Timeout
        while (compose.onAllNodes(empty).fetchSemanticsNodes().isNotEmpty() && SystemClock.elapsedRealtime() < deadline) {
            SystemClock.sleep(500)
            tap("inbox_refresh")
            await(hasTestTag("inbox_refresh") and isEnabled())
        }
        node("notification_inbox").performScrollToNode(title)
        node("inbox_cached").assertDoesNotExist()
        val open = hasText("Open case") or hasText("Отвори случая")
        node("notification_inbox").performScrollToNode(open)
        compose.onNode(open and isEnabled()).performClick()
        await(reference and hasAnyAncestor(hasTestTag("inbox_assignment_case")))
        await(hasTestTag("assignment_claim_$case") and isEnabled())
        tap("assignment_claim_$case", scroll = true)
        await(hasText("Assigned to you") or hasText("Случаят е възложен на вас"))
        await(reference and hasAnyAncestor(hasTestTag("inbox_assignment_case")))
        await("assignment_release_reason")
        assertEmptyPhotos()
        mark("ASSIGNED", case)
        signOut()

        signIn(reporter)
        openReported(case)
        await(reference and hasAnyAncestor(hasTestTag("owner_case_detail")))
        await(hasText("Accepted") or hasText("Поет"))
        await(hasTestTag("photo_library") and isEnabled())
        assertEmptyPhotos()
        mark("OBSERVED", case)
    }

    @Test
    fun picksUploadsAndRevokesAccessToARestrictedPhoto() {
        assumeTrue(args.getString("pilotPhotoProbe") == "true")
        requireRehearsal()
        check(Build.VERSION.SDK_INT == 36) { "Run the photo rehearsal on the API 36 Play system image" }
        val run = UUID.randomUUID()
        val reporter = "demo-photo-owner-$run@example.invalid"
        val observer = "demo-photo-observer-$run@example.invalid"
        val responder = "demo-photo-responder-$run@example.invalid"

        val (case, openPhotoTag) = prepareClaimedPhoto(reporter, responder, run.toString())
        // The host may now approve only this processed synthetic photo in the disposable fixture.
        InstrumentationRegistry.getInstrumentation().sendStatus(2, Bundle().apply {
            putString("stream", "\nPILOT_PHOTO_AWAITING_APPROVAL=$case\n")
        })
        check(revealPhotoAfterRefresh("assignment_refresh") == openPhotoTag)

        fill("assignment_release_reason", "DEMO release after viewing photo")
        tap("assignment_release", scroll = true)
        await(hasText("Assignment released") or hasText("Назначението е освободено"))
        assertPhotoHidden(openPhotoTag)
        assertPublicOnly()
        signOut()

        signIn(observer)
        finishReporterOnboarding()
        tap("app_nav_nearby")
        tap("case_card_$case")
        await(hasTestTag("case_timeline") and hasAnyAncestor(hasTestTag("case_public_detail")))
        assertPhotoHidden(openPhotoTag)
        signOut()

        signIn(reporter)
        openReported(case)
        tap(openPhotoTag, scroll = true)
        assertPhotoRendered()
    }

    private fun prepareClaimedPhoto(reporter: String, responder: String, description: String): Pair<String, String> {
        signIn(reporter)
        finishReporterOnboarding()
        val case = publishCase("DEMO Android photo rehearsal $description", loseReceipt = false)
        openReported(case)
        selectGalleryFixture()
        tap("photo_sensitivity_extreme", scroll = true)
        tap("photo_upload", scroll = true)
        val openPhotoTag = revealPhotoAfterRefresh("case_refresh_owner_detail")
        signOut()

        signIn(responder)
        finishResponderOnboarding()
        await("assignment_claim_$case")
        assertPhotoHidden(openPhotoTag)
        tap("assignment_claim_$case", scroll = true)
        await("assignment_release_reason")
        assertPhotoHidden(openPhotoTag)
        return case to openPhotoTag
    }

    @Test
    fun disablesReportRetryWhileAccountVerificationIsPending() {
        assumeTrue(args.getString("pilotSessionTimeoutProbe") == "true")
        requireRehearsal()
        val retry = hasTestTag("draft_session_retry")
        await(retry and isEnabled())
        compose.onNode(retry).assertIsDisplayed()
        await(hasText("The sign-in service is unavailable. Try again.") or hasText("Услугата за вход е недостъпна. Опитайте отново."))
        node("draft_details_tab").assertDoesNotExist()
        node("draft_publish").assertDoesNotExist()
        tap("draft_session_retry")
        await(retry and !isEnabled())
        compose.onNode(retry).assertIsNotEnabled()
        await(retry and isEnabled())
        node("draft_save_status").assertDoesNotExist()
        node("draft_description").assertDoesNotExist()
    }

    @Test
    fun retriesAnInterruptedGalleryUploadOnTheSameCase() {
        assumeTrue(args.getString("pilotPhotoRetryProbe") == "true")
        requireRehearsal()
        check(Build.VERSION.SDK_INT == 36)
        val run = UUID.randomUUID()
        signIn("demo-photo-retry-$run@example.invalid")
        finishReporterOnboarding()
        val case = publishCase("DEMO Android interrupted photo upload $run", loseReceipt = false)
        openReported(case)
        selectGalleryFixture()
        tap("photo_upload", scroll = true)
        await(hasTestTag("photo_upload") and (hasText("Try again") or hasText("Опитайте отново")))
        node("owner_case_detail").assertExists()
        compose.onAllNodes(openPhotoAction()).assertCountEquals(0)

        val instrumentation = InstrumentationRegistry.getInstrumentation()
        val directory = checkNotNull(instrumentation.targetContext.getExternalFilesDir(null))
        val ready = File(directory, "retry-store-${UUID.fromString(case)}")
        check(!ready.exists())
        try {
            instrumentation.sendStatus(2, Bundle().apply {
                putString("stream", "\nPILOT_UPLOAD_RETRY_CASE=$case\n")
            })
            compose.waitUntil(timeoutMillis = 90_000) { ready.exists() }
            tap("photo_upload", scroll = true)
            await("photo_library")
            revealPhotoAfterRefresh("case_refresh_owner_detail")
            compose.onAllNodes(openPhotoAction()).assertCountEquals(0)
        } finally {
            ready.delete()
        }
    }

    @Test
    fun preparesPendingPhotoForStaffModeration() {
        assumeTrue(args.getString("pilotModerationPhase") == "pending")
        requireRehearsal()
        check(Build.VERSION.SDK_INT == 36)
        val run = UUID.randomUUID()
        val (case, tag) = prepareClaimedPhoto(
            "demo-photo-owner-$run@example.invalid", "demo-photo-responder-$run@example.invalid", run.toString(),
        )
        val photo = tag.removePrefix("photo_open_")
        InstrumentationRegistry.getInstrumentation().sendStatus(2, Bundle().apply {
            putString("stream", "\nPILOT_MODERATION_CASE=$case\nPILOT_MODERATION_PHOTO=$photo\n")
        })
    }

    @Test
    fun checksAssignedVolunteerAfterStaffDecision() {
        val phase = args.getString("pilotModerationPhase")
        assumeTrue(phase == "allowed" || phase == "blocked")
        requireRehearsal()
        val case = UUID.fromString(args.getString("pilotCaseId"))
        val photo = UUID.fromString(args.getString("pilotPhotoId"))
        val openTag = "photo_open_$photo"
        await(hasTestTag("auth_account_action") and (hasText("Profile") or hasText("Профил")))
        tap("app_nav_mine")
        tap("case_mine_accepted")
        tap("case_card_$case", scroll = true)
        await(privatePoint())
        await("assignment_release_reason")
        if (phase == "allowed") {
            tap(openTag, scroll = true)
            assertPhotoRendered()
        } else {
            assertPhotoHidden(openTag)
            compose.onAllNodes(openPhotoAction()).assertCountEquals(0)
        }
    }

    private fun selectGalleryFixture() {
        withSyntheticGalleryPhoto {
            tap("photo_library", scroll = true)
            selectOnlyPickerPhoto()
            await("photo_upload")
        }
    }

    private fun withSyntheticGalleryPhoto(block: () -> Unit) {
        val resolver = InstrumentationRegistry.getInstrumentation().targetContext.contentResolver
        val image = checkNotNull(resolver.insert(MediaStore.Images.Media.EXTERNAL_CONTENT_URI, ContentValues().apply {
            put(MediaStore.Images.Media.DISPLAY_NAME, "DEMO-animal-sos-photo.jpg")
            put(MediaStore.Images.Media.MIME_TYPE, "image/jpeg")
            put(MediaStore.Images.Media.RELATIVE_PATH, "Pictures/AnimalSOSRehearsal")
            put(MediaStore.Images.Media.IS_PENDING, 1)
        }))
        try {
            val bitmap = Bitmap.createBitmap(240, 160, Bitmap.Config.ARGB_8888)
            try {
                bitmap.eraseColor(Color.rgb(38, 112, 160))
                checkNotNull(resolver.openOutputStream(image)).use { output ->
                    check(bitmap.compress(Bitmap.CompressFormat.JPEG, 85, output))
                }
            } finally {
                bitmap.recycle()
            }
            check(resolver.update(image, ContentValues().apply { put(MediaStore.Images.Media.IS_PENDING, 0) }, null, null) == 1)
            block()
        } finally {
            resolver.delete(image, null, null)
        }
    }

    private fun selectOnlyPickerPhoto() {
        val automation = InstrumentationRegistry.getInstrumentation().uiAutomation
        val deadline = SystemClock.elapsedRealtime() + Timeout
        do {
            val root = automation.rootInActiveWindow
            // API 36 Play images may serve the system picker from the MediaProvider module.
            if (root != null && root.packageName?.toString() in setOf(
                    "com.google.android.photopicker",
                    "com.google.android.providers.media.module",
                )
            ) {
                val photos = pickerNodes(root).filter {
                    it.contentDescription?.startsWith("Photo taken on ") == true
                }.toList()
                check(photos.size <= 1) { "Run the photo rehearsal on a fresh emulator with an empty gallery" }
                val thumbnail = photos.singleOrNull()
                if (thumbnail != null) {
                    val target = generateSequence(thumbnail) { it.parent }.first { it.isClickable }
                    check(target.performAction(AccessibilityNodeInfo.ACTION_CLICK))
                    return
                }
            }
            SystemClock.sleep(250)
        } while (SystemClock.elapsedRealtime() < deadline)
        error("The Android photo picker did not expose the synthetic image")
    }

    private fun pickerNodes(node: AccessibilityNodeInfo): Sequence<AccessibilityNodeInfo> =
        sequenceOf(node) + (0 until node.childCount).asSequence()
            .mapNotNull { node.getChild(it) }.flatMap { pickerNodes(it) }

    private fun openPhotoAction() = SemanticsMatcher("open photo action") {
        it.config.getOrNull(SemanticsProperties.TestTag)?.startsWith("photo_open_") == true
    }

    private fun revealPhotoAfterRefresh(refreshTag: String, timeoutMillis: Long = Timeout): String {
        val openPhoto = openPhotoAction()
        val deadline = SystemClock.elapsedRealtime() + timeoutMillis
        do {
            val photos = compose.onAllNodes(openPhoto).fetchSemanticsNodes()
            val photo = photos.singleOrNull()
            if (photo != null) {
                val tag = photo.config[SemanticsProperties.TestTag]
                tap(tag, scroll = true)
                assertPhotoRendered()
                return tag
            }
            tap(refreshTag, scroll = true)
            SystemClock.sleep(500)
        } while (SystemClock.elapsedRealtime() < deadline)
        error("The processed photo did not become available")
    }

    private fun assertPhotoRendered() {
        await(renderedPhoto())
        compose.onNode(renderedPhoto()).performScrollTo().assertIsDisplayed()
    }

    private fun assertPhotoHidden(openTag: String) {
        node(openTag).assertDoesNotExist()
        node("photo_close").assertDoesNotExist()
        compose.onNode(renderedPhoto()).assertDoesNotExist()
    }

    private fun renderedPhoto() =
        hasContentDescription("Opened case photo") or hasContentDescription("Отворена снимка към сигнала")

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

    private fun prepareReportDetails() {
        tap("app_nav_report")
        await("draft_saved")
        tap("draft_what_tab")
        select("draft_animal_type", "dog")
        select("draft_situation", "injured")
        select("draft_urgency", "standard")
        tap("draft_location_tab")
        fill("latitude_input", Latitude)
        fill("longitude_input", Longitude)
        check(manualFieldMatches("latitude_input", Latitude)) { "Latitude input did not reach the form" }
        check(manualFieldMatches("longitude_input", Longitude)) { "Longitude input did not reach the form" }
        tapManualPointConfirmation("longitude_input")
        awaitEnteredPointConfirmation()
        tap("draft_details_tab")
    }

    private fun manualFieldMatches(tag: String, expected: String): Boolean =
        compose.onAllNodes(hasTestTag(tag)).fetchSemanticsNodes().singleOrNull()
            ?.config?.getOrNull(SemanticsProperties.EditableText)?.text == expected

    private fun awaitEnteredPointConfirmation() {
        fun present(tag: String) = compose.onAllNodes(hasTestTag(tag)).fetchSemanticsNodes().isNotEmpty()
        try {
            compose.waitUntil(timeoutMillis = Timeout) { present("location_confirmed") }
        } catch (error: ComposeTimeoutException) {
            throw AssertionError(
                "Manual point confirmation timed out: latitudeMatches=${manualFieldMatches("latitude_input", Latitude)}, " +
                    "longitudeMatches=${manualFieldMatches("longitude_input", Longitude)}, " +
                    "coordinateError=${present("coordinate_error")}, observationError=${present("draft_observation_error")}, " +
                    "draftSaved=${present("draft_saved")}",
                error,
            )
        }
    }

    private fun tapManualPointConfirmation(lastField: String) {
        node(lastField).performImeAction()
        val decor = compose.activity.window.decorView
        compose.waitUntil(timeoutMillis = Timeout) {
            compose.runOnUiThread {
                ViewCompat.getRootWindowInsets(decor)?.isVisible(WindowInsetsCompat.Type.ime()) == false
            }
        }
        node("confirm_location").performScrollTo().assertIsDisplayed().performClick()
    }

    private fun publishCase(description: String, loseReceipt: Boolean): String {
        prepareReportDetails()
        fill("draft_description", description)
        if (args.getString("pilotReporterEditProbe") == "true") {
            await(hasTestTag("draft_ugc_consent") or hasTestTag("draft_rules_reload"))
            check(compose.onAllNodes(hasTestTag("draft_rules_reload")).fetchSemanticsNodes().isEmpty()) {
                "Require matching rules, enabled reports and an enabled demo region in the local API"
            }
        }
        tap("draft_ugc_consent", scroll = true)
        node("draft_ugc_consent").assertIsOn()
        await("draft_saved")
        node("draft_review_required").assertDoesNotExist()
        await(hasTestTag("draft_publish") and isEnabled())
        tap("draft_publish", scroll = true)
        if (loseReceipt) {
            await("draft_retry_needed")
            node("owner_case_confirmation").assertDoesNotExist()
            node("draft_description").performScrollTo().assertTextEquals(description)
            tap("draft_publish", scroll = true)
        }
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
        openReportedFromList(case)
    }

    private fun openReportedFromList(case: String) {
        await("case_mine_list")
        tap("case_card_$case")
        await("owner_case_detail")
    }

    private fun signIn(email: String, debugMail: Boolean = false) {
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
        val mail = if (debugMail) {
            localMailpitMessage(email, 18025, previousMailIds[email])
        } else {
            pilotMailpitMessage(port, email, previousMailIds[email])
        }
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

    private fun finishResponderOnboarding(intentTag: String = "auth_pilot_both") {
        // After an account switch the responder form may still be composed behind the dialog.
        fun control(tag: String): SemanticsNodeInteraction {
            val field = hasTestTag(tag) and hasAnyAncestor(hasTestTag("auth_panel"))
            await(field)
            return compose.onNode(field).performScrollTo()
        }
        control(intentTag).performClick()
        control("responder_region_picker").performClick()
        control("responder_region_00000000-0000-4000-8000-000000000001").performClick()
        control("responder_latitude").performTextReplacement("0.005")
        control("responder_longitude").performTextReplacement("0.005")
        control("responder_radius").performTextReplacement("2")
        control("auth_pilot_save").performClick()
        compose.waitUntil(Timeout) { compose.onAllNodes(hasTestTag("auth_panel")).fetchSemanticsNodes().isEmpty() }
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
            if (args.getString("pilotReporterEditProbe") == "true") {
                // Expose only fixed UI states, never form values, IDs or participant text.
                val visible = listOf(
                    "case_mine_list", "owner_case_detail", "case_retry_owner_detail", "case_refresh_owner_detail",
                    "case_retry_owner_action", "case_edit", "case_edit_move", "case_chat", "case_timeline",
                    "auth_pilot_save", "responder_screen", "assignment_open_directions", "case_public_detail",
                    "auth_code", "auth_send_code", "auth_verify", "draft_saved", "draft_ugc_consent",
                    "draft_description", "draft_rules_reload", "draft_publish", "draft_retry_needed",
                ).filter { compose.onAllNodes(hasTestTag(it)).fetchSemanticsNodes().isNotEmpty() }
                throw AssertionError("Reporter step timed out. Controls: $visible", error)
            }
            throw AssertionError("Timed out waiting for ${matcher.description}", error)
        }
    }

    private fun node(tag: String) = compose.onNodeWithTag(tag)

    private companion object {
        const val DemoPhone = "+1234"
        const val Timeout = 30_000L
        const val Latitude = "0.0052"
        const val Longitude = "0.0057"
        const val Description = "DEMO mobile publication pilot journey"
        const val ResponderMessage = "DEMO mobile chat responder update"
        const val ReporterMessage = "DEMO reporter reply"
        const val OutcomeNote = "DEMO reporter confirmed help was provided"
    }
}
