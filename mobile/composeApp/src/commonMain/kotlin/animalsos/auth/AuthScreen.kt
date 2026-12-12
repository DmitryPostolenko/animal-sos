package animalsos.auth

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.selection.toggleable
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.BasicText
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.window.Dialog
import animalsos.cases.CaseBrowserController
import animalsos.help.HelpDestination
import animalsos.help.PolicyDialog
import animalsos.policy.PolicyCatalog
import animalsos.report.ActionButton
import animalsos.resources.*
import animalsos.time.localTimestamp
import kotlinx.coroutines.delay
import org.jetbrains.compose.resources.stringResource
import kotlin.time.Clock
import kotlin.time.Instant

private val AuthInk = Color(0xFF1D5D6F)
private val AuthBody = Color(0xFF37474F)

@Composable
internal fun AuthAction(controller: AuthController, caseBrowser: CaseBrowserController, onOpenResponder: (() -> Unit)?) {
    val state by controller.state.collectAsState()
    val title = when (state.stage) {
        AuthStage.Starting -> Res.string.auth_restoring
        AuthStage.SigningOut -> Res.string.auth_signing_out
        AuthStage.SignedIn -> Res.string.auth_profile
        AuthStage.DeletionCleanup -> Res.string.auth_deletion_requested
        AuthStage.RestoreUnavailable, AuthStage.SignOutIncomplete -> Res.string.auth_session_help
        else -> Res.string.auth_sign_in
    }
    Column(verticalArrangement = Arrangement.spacedBy(4.dp)) {
        if (state.stage == AuthStage.Starting || state.stage == AuthStage.SigningOut) {
            AuthText(stringResource(title))
        } else {
            ActionButton(stringResource(title), "auth_account_action", controller::openPanel)
        }
        if (state.stage == AuthStage.Guest) {
            state.notice?.let { AuthText(authNoticeText(it), error = true) }
        }
    }
    if (state.panelOpen) {
        Dialog(onDismissRequest = controller::closePanel) {
            AuthPanel(state, controller, caseBrowser, onOpenResponder)
        }
    }
}

@Composable
private fun AuthPanel(
    state: AuthUiState,
    controller: AuthController,
    caseBrowser: CaseBrowserController,
    onOpenResponder: (() -> Unit)?,
) {
    var now by remember { mutableStateOf(Clock.System.now()) }
    LaunchedEffect(Unit) {
        while (true) {
            now = Clock.System.now()
            delay(1_000)
        }
    }

    Column(
        Modifier.background(Color.White, RoundedCornerShape(16.dp)).imePadding()
            .verticalScroll(rememberScrollState()).padding(20.dp).testTag("auth_panel"),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        val panelTitle = when {
            state.deletionReceipt != null -> Res.string.auth_deletion_requested
            state.stage != AuthStage.SignedIn -> Res.string.auth_sign_in
            state.accountPage == AccountPage.Policies -> Res.string.auth_review_policies
            state.accountPage == AccountPage.PilotOnboarding -> Res.string.auth_pilot_question
            state.accountPage == AccountPage.Profile -> Res.string.auth_profile
            state.accountPage == AccountPage.Account -> Res.string.auth_account
            else -> Res.string.auth_delete
        }
        BasicText(
            stringResource(panelTitle), Modifier.semantics { heading() },
            style = TextStyle(color = AuthInk, fontSize = 20.sp),
        )
        state.notice?.let {
            val message = if (state.stage == AuthStage.DeletionCleanup) stringResource(Res.string.auth_cleanup_incomplete) else authNoticeText(it)
            AuthText(message, error = it != AuthNotice.DocumentsAccepted)
        }
        if (state.busy) AuthText(stringResource(Res.string.auth_working))
        val rateLimited = state.retryAfter?.let { now < it } == true
        when (state.stage) {
            AuthStage.Email -> {
                var email by remember { mutableStateOf("") }
                if (controller.policies.isDevelopment) AuthText(stringResource(Res.string.auth_demo_label))
                AuthField(Res.string.auth_email, email, "auth_email", KeyboardType.Email) { email = it }
                ActionButton(
                    stringResource(Res.string.auth_send_code), "auth_send_code", !state.busy && !rateLimited,
                ) { controller.requestCode(email) }
            }
            AuthStage.Code -> {
                val challenge = state.challenge ?: return
                var code by remember(challenge.id) { mutableStateOf("") }
                var accepted by remember(challenge.id, state.consentRevision) { mutableStateOf(false) }
                AuthText(stringResource(Res.string.auth_code_neutral))
                AuthField(Res.string.auth_code, code, "auth_code", KeyboardType.Number) { code = it.take(6) }
                val documents = state.documents
                if (documents != null) {
                    ConsentDocuments(controller.policies, accepted) { accepted = it }
                } else {
                    ActionButton(stringResource(Res.string.auth_reload_documents), "auth_reload_documents", !state.busy) {
                        controller.reloadDocuments()
                    }
                }
                if (now >= challenge.expiresAt) AuthText(stringResource(Res.string.auth_code_expired), error = true)
                ActionButton(
                    stringResource(Res.string.auth_verify),
                    "auth_verify",
                    !state.busy && accepted && code.length == 6 && !rateLimited && now < challenge.expiresAt,
                ) { controller.verify(code, accepted) }
                val resendAt = maxOf(challenge.resendAfter, state.retryAfter ?: challenge.resendAfter)
                val seconds = (resendAt - now).inWholeSeconds + 1
                val resend = if (now < resendAt) {
                    stringResource(Res.string.auth_resend_wait, seconds.toInt())
                } else {
                    stringResource(Res.string.auth_resend)
                }
                ActionButton(resend, "auth_resend", !state.busy && now >= resendAt, controller::resendCode)
            }
            AuthStage.ConfirmedCode -> {
                ActionButton(
                    stringResource(Res.string.auth_finish), "auth_finish", !state.busy, controller::finishSignIn,
                )
            }
            AuthStage.SignedIn -> {
                when (state.accountPage) {
                    AccountPage.Profile -> ProfilePanel(state, controller, onOpenResponder)
                    AccountPage.Policies -> {
                        if (state.documents == null) {
                            ActionButton(stringResource(Res.string.auth_reload_documents), "auth_reload_policies", !state.busy) {
                                controller.reloadPolicies()
                            }
                        } else {
                            var accepted by remember(state.consentRevision, state.documents) { mutableStateOf(false) }
                            ConsentDocuments(controller.policies, accepted) { accepted = it }
                            ActionButton(
                                stringResource(Res.string.auth_save_policies), "auth_save_policies", accepted && !state.busy,
                            ) { controller.acceptCurrentPolicies(accepted) }
                        }
                    }
                    AccountPage.PilotOnboarding -> PilotOnboardingPanel(state, caseBrowser) { onboarding ->
                        controller.savePilotOnboarding(onboarding) {
                            if (onboarding.intent != UsageIntent.RequestHelp) onOpenResponder?.invoke()
                        }
                    }
                    AccountPage.Account ->
                        ActionButton(stringResource(Res.string.auth_delete), "auth_delete", !state.busy, controller::explainDeletion)
                    AccountPage.Delete -> {
                        AuthText(stringResource(Res.string.auth_delete_immediate))
                        AuthText(stringResource(
                            if (controller.policies.isDevelopment) Res.string.auth_delete_retention
                            else Res.string.auth_pilot_delete_retention,
                        ))
                        AuthText(stringResource(Res.string.auth_delete_purchases))
                        ActionButton(
                            stringResource(Res.string.auth_send_deletion_code), "auth_send_deletion_code",
                            !state.busy && !rateLimited, controller::requestDeletionCode,
                        )
                    }
                    AccountPage.DeletionCode -> DeletionCodePanel(state, controller, now, rateLimited)
                    AccountPage.SubmittingDeletion -> Unit
                }
            }
            AuthStage.Guest, AuthStage.DeletionCleanup -> {
                state.deletionReceipt?.let { receipt ->
                    AuthText(stringResource(Res.string.auth_delete_due, localTimestamp(receipt.cleanupDueAt, now)))
                    if (receipt.exceptions.isEmpty()) AuthText(stringResource(Res.string.auth_delete_no_exceptions))
                    if (RetentionException.MandatoryPaymentRecords in receipt.exceptions) {
                        AuthText(stringResource(Res.string.auth_delete_financial_exception))
                    }
                    if (RetentionException.LawfulPreservation in receipt.exceptions) {
                        AuthText(stringResource(Res.string.auth_delete_legal_exception))
                    }
                    if (state.stage == AuthStage.DeletionCleanup && !state.busy) {
                        ActionButton(stringResource(Res.string.auth_retry), "auth_retry_cleanup", controller::retryDeletionCleanup)
                    }
                }
            }
            AuthStage.RestoreUnavailable -> {
                ActionButton(stringResource(Res.string.auth_retry), "auth_restore_retry", !state.busy, controller::restore)
                SignOutActions(controller)
            }
            AuthStage.SignOutIncomplete -> {
                ActionButton(
                    stringResource(Res.string.auth_retry),
                    "auth_sign_out_retry",
                    !state.busy,
                    controller::retrySignOut,
                )
            }
            else -> Unit
        }
        if (state.accountPage != AccountPage.SubmittingDeletion && state.stage != AuthStage.DeletionCleanup) {
            ActionButton(stringResource(Res.string.auth_close), "auth_close", controller::closePanel)
        }
    }
}

@Composable
private fun ProfilePanel(state: AuthUiState, controller: AuthController, onOpenResponder: (() -> Unit)?) {
    val profile = state.profile ?: return
    if (profile.hasResponderProfile != null) {
        ActionButton(
            stringResource(Res.string.auth_edit_pilot_choice), "auth_edit_pilot_choice",
            !state.busy, controller::openPilotOnboarding,
        )
    }
    var name by remember(profile.id, profile.displayName) { mutableStateOf(profile.displayName.orEmpty()) }
    AuthField(Res.string.auth_display_name, name, "auth_display_name") { name = it }
    ActionButton(
        stringResource(Res.string.auth_save_profile),
        "auth_save_profile",
        !state.busy && name.isNotBlank() && name.trim() != profile.displayName,
    ) { controller.updateDisplayName(name) }
    if (onOpenResponder != null) {
        ActionButton(stringResource(Res.string.responder_entry), "responder_entry") {
            controller.closePanel()
            onOpenResponder()
        }
    }
    if (!controller.policies.isDevelopment) {
        ActionButton(stringResource(Res.string.auth_review_policies), "auth_review_policies", !state.busy, controller::openPolicies)
    }
    ActionButton(stringResource(Res.string.auth_account), "auth_account_settings", !state.busy, controller::openAccount)
    SignOutActions(controller)
}

@Composable
private fun DeletionCodePanel(state: AuthUiState, controller: AuthController, now: Instant, rateLimited: Boolean) {
    val challenge = state.deletionChallenge ?: return
    var code by remember(challenge.id) { mutableStateOf("") }
    AuthText(stringResource(Res.string.auth_delete_code_hint))
    AuthField(Res.string.auth_code, code, "auth_deletion_code", KeyboardType.Number) {
        code = it.filter { character -> character in '0'..'9' }.take(6)
    }
    if (now >= challenge.expiresAt) AuthText(stringResource(Res.string.auth_code_expired), error = true)
    ActionButton(
        stringResource(Res.string.auth_confirm_deletion), "auth_confirm_deletion",
        !state.busy && !rateLimited && code.length == 6 && now < challenge.expiresAt,
    ) { controller.confirmDeletion(code) }
    ActionButton(
        stringResource(Res.string.auth_resend), "auth_resend_deletion_code",
        !state.busy && !rateLimited && now >= challenge.resendAfter, controller::requestDeletionCode,
    )
}

@Composable
private fun ConsentDocuments(policies: PolicyCatalog, accepted: Boolean, onAccept: (Boolean) -> Unit) {
    var openDocument by remember(policies) { mutableStateOf<HelpDestination?>(null) }
    if (policies.isDevelopment) {
        AuthText(stringResource(Res.string.auth_demo_terms, policies.versions.terms))
        AuthText(stringResource(Res.string.auth_demo_privacy, policies.versions.privacy))
    }
    ActionButton(stringResource(Res.string.help_terms), "auth_terms_link") { openDocument = HelpDestination.Terms }
    ActionButton(stringResource(Res.string.help_privacy), "auth_privacy_link") { openDocument = HelpDestination.Privacy }
    openDocument?.let { PolicyDialog(policies, it) { openDocument = null } }
    val label = if (policies.isDevelopment) {
        if (accepted) Res.string.auth_accepted else Res.string.auth_accept
    } else {
        Res.string.auth_pilot_accept
    }
    Row(
        Modifier.fillMaxWidth().heightIn(min = 48.dp).border(1.dp, AuthInk, RoundedCornerShape(8.dp))
            .toggleable(value = accepted, role = Role.Checkbox, onValueChange = onAccept)
            .padding(12.dp).testTag("auth_accept_documents"),
        horizontalArrangement = Arrangement.spacedBy(8.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        val style = TextStyle(color = AuthInk, fontSize = 16.sp)
        BasicText(if (accepted) "☑" else "☐", Modifier.clearAndSetSemantics {}, style = style)
        BasicText(stringResource(label), Modifier.weight(1f), style = style)
    }
}

@Composable
private fun SignOutActions(controller: AuthController) {
    ActionButton(stringResource(Res.string.auth_sign_out), "auth_sign_out") { controller.signOut(all = false) }
    ActionButton(stringResource(Res.string.auth_sign_out_all), "auth_sign_out_all") { controller.signOut(all = true) }
}

@Composable
private fun AuthField(
    label: org.jetbrains.compose.resources.StringResource,
    value: String,
    tag: String,
    keyboard: KeyboardType = KeyboardType.Text,
    onChange: (String) -> Unit,
) {
    val title = stringResource(label)
    AuthText(title)
    BasicTextField(
        value,
        onChange,
        modifier = Modifier.fillMaxWidth().border(1.dp, AuthInk, RoundedCornerShape(8.dp))
            .padding(12.dp).semantics { contentDescription = title }.testTag(tag),
        singleLine = true,
        keyboardOptions = KeyboardOptions(keyboardType = keyboard),
        textStyle = TextStyle(color = AuthBody, fontSize = 16.sp),
    )
}

@Composable
private fun AuthText(text: String, error: Boolean = false) {
    BasicText(text, style = TextStyle(color = if (error) Color(0xFF9E3030) else AuthBody, fontSize = 14.sp))
}

@Composable
internal fun authNoticeText(notice: AuthNotice): String = stringResource(when (notice) {
    AuthNotice.DocumentsAccepted -> Res.string.auth_policies_saved
    AuthNotice.InvalidInput -> Res.string.auth_invalid_input
    AuthNotice.CodeInvalid -> Res.string.auth_code_invalid
    AuthNotice.DocumentChanged -> Res.string.auth_document_changed
    AuthNotice.DocumentsUnavailable -> Res.string.auth_documents_unavailable
    AuthNotice.RateLimited -> Res.string.auth_rate_limited
    AuthNotice.Unavailable -> Res.string.auth_unavailable
    AuthNotice.StorageUnavailable -> Res.string.auth_storage_unavailable
    AuthNotice.SessionEnded -> Res.string.auth_session_ended
    AuthNotice.SignOutUnconfirmed -> Res.string.auth_sign_out_unconfirmed
})
