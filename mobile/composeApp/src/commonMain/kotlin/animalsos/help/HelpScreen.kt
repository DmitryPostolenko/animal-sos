package animalsos.help

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.window.Dialog
import animalsos.navigation.RouteBackHandler
import animalsos.policy.PolicyCatalog
import animalsos.policy.PolicyDocument

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import animalsos.cases.BrowserText
import animalsos.cases.BrowserTitle
import animalsos.report.ActionButton
import animalsos.resources.*
import org.jetbrains.compose.resources.StringResource
import org.jetbrains.compose.resources.stringResource

internal enum class HelpDestination(val title: StringResource, val titleTag: String) {
    Overview(Res.string.help_title, "help_title"),
    Onboarding(Res.string.help_onboarding, "help_onboarding_title"),
    Terms(Res.string.help_terms, "help_terms_title"),
    Privacy(Res.string.help_privacy, "help_privacy_title"),
    Rules(Res.string.help_community_rules, "help_community_rules_title"),
}

@Composable
internal fun HelpScreen(
    onClose: () -> Unit,
    onContacts: (() -> Unit)?,
    showLocalDemo: Boolean,
    initialDestination: HelpDestination = HelpDestination.Overview,
    policies: PolicyCatalog? = null,
) {
    var destinationName by rememberSaveable(initialDestination.name) { mutableStateOf(initialDestination.name) }
    val destination = HelpDestination.valueOf(destinationName)
    val back = {
        if (destination == initialDestination) onClose()
        else destinationName = initialDestination.name
    }

    RouteBackHandler(onBack = back)
    key(destination) {
        Column(
            Modifier.fillMaxSize().testTag("help_screen").padding(16.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp),
        ) {
            Column(
                Modifier.weight(1f).verticalScroll(rememberScrollState()),
                verticalArrangement = Arrangement.spacedBy(12.dp),
            ) {
                BrowserTitle(
                    stringResource(destination.title),
                    Modifier.testTag(destination.titleTag).semantics { heading() },
                )
                ActionButton(stringResource(Res.string.case_back), "help_back", back)
                if (showLocalDemo) {
                    BrowserText(stringResource(Res.string.help_demo_notice), Modifier.testTag("help_demo_notice"))
                }
                when (destination) {
                    HelpDestination.Overview -> {
                        ActionButton(stringResource(Res.string.help_onboarding), "help_onboarding") {
                            destinationName = HelpDestination.Onboarding.name
                        }
                        ActionButton(stringResource(Res.string.help_terms), "help_terms") {
                            destinationName = HelpDestination.Terms.name
                        }
                        ActionButton(stringResource(Res.string.help_privacy), "help_privacy") {
                            destinationName = HelpDestination.Privacy.name
                        }
                        if (policies?.isDevelopment == false) {
                            ActionButton(stringResource(Res.string.help_community_rules), "help_community_rules") {
                                destinationName = HelpDestination.Rules.name
                            }
                        }
                        BrowserTitle(stringResource(Res.string.help_contact_support), Modifier.semantics { heading() })
                        if (onContacts != null) {
                            ActionButton(stringResource(Res.string.help_contacts), "help_contacts", onContacts)
                        } else {
                            BrowserText(
                                stringResource(Res.string.help_contacts_unavailable),
                                Modifier.testTag("help_contacts_unavailable"),
                            )
                        }
                        BrowserText(stringResource(Res.string.help_support_unavailable))
                    }
                    HelpDestination.Onboarding -> {
                        BrowserText(stringResource(Res.string.help_onboarding_browse))
                        BrowserText(stringResource(Res.string.help_onboarding_report))
                        BrowserText(stringResource(Res.string.help_onboarding_safety))
                    }
                    HelpDestination.Terms -> HelpPolicy(policies, PolicyDocument.Terms, showLocalDemo, Res.string.auth_demo_terms)
                    HelpDestination.Privacy -> HelpPolicy(policies, PolicyDocument.Privacy, showLocalDemo, Res.string.auth_demo_privacy)
                    HelpDestination.Rules -> HelpPolicy(policies, PolicyDocument.Rules, showLocalDemo, Res.string.draft_rules_body)
                }
            }
            if (destination == HelpDestination.Onboarding) {
                ActionButton(stringResource(Res.string.help_onboarding_done), "help_onboarding_done", back)
            }
        }
    }
}

@Composable
internal fun PolicyDialog(policies: PolicyCatalog, document: HelpDestination, onClose: () -> Unit) {
    Dialog(onDismissRequest = onClose) {
        Box(Modifier.heightIn(max = 520.dp).background(Color.White, RoundedCornerShape(16.dp))) {
            HelpScreen(
                onClose = onClose,
                onContacts = null,
                showLocalDemo = policies.isDevelopment,
                initialDestination = document,
                policies = policies,
            )
        }
    }
}

@Composable
private fun HelpPolicy(
    policies: PolicyCatalog?,
    document: PolicyDocument,
    showLocalDemo: Boolean,
    demoBody: StringResource,
) {
    if (policies != null && !policies.isDevelopment) {
        var language by rememberSaveable(document.name) { mutableStateOf(policies.preferredLanguage) }
        val languages = linkedMapOf("en" to "English", "bg" to "Български", "uk" to "Українська", "ru" to "Русский")
        languages.forEach { (code, label) ->
            ActionButton(label, "policy_language_$code", language != code) { language = code }
        }
        BrowserText(stringResource(Res.string.help_policy_revision, policies.version(document)))
        SelectionContainer {
            BrowserText(policies.translations.getValue(language).getValue(document), Modifier.testTag("help_policy_text"))
        }
        return
    }
    BrowserText(stringResource(Res.string.help_policy_unavailable), Modifier.testTag("help_policy_unavailable"))
    if (showLocalDemo) {
        BrowserTitle(stringResource(Res.string.help_demo_sign_in_documents), Modifier.semantics { heading() })
        BrowserText(stringResource(demoBody, PolicyCatalog.Development.version(document)), Modifier.testTag("help_demo_policy"))
    }
}
