package animalsos.policy

import animalsos.auth.DocumentVersions

internal enum class PolicyDocument(val filename: String) {
    Terms("terms.txt"),
    Privacy("privacy.txt"),
    Rules("community-rules.txt"),
}

internal class PolicyCatalog(
    val versions: DocumentVersions,
    val rulesVersion: String,
    val translations: Map<String, Map<PolicyDocument, String>>,
    val preferredLanguage: String,
) {
    val isDevelopment: Boolean get() = translations.isEmpty()

    fun version(document: PolicyDocument): String = when (document) {
        PolicyDocument.Terms -> versions.terms
        PolicyDocument.Privacy -> versions.privacy
        PolicyDocument.Rules -> rulesVersion
    }

    companion object {
        val Development = PolicyCatalog(
            DocumentVersions("demo-terms-v1", "demo-privacy-v1"), "demo-ugc-v1", emptyMap(), "en",
        )
        val PilotLanguages = listOf("en", "bg", "uk", "ru")
    }
}
