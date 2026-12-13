package animalsos

import android.content.Context
import animalsos.auth.AndroidSecureSessionStore
import animalsos.auth.DocumentVersions
import animalsos.auth.createSecureSessionStore
import animalsos.auth.installationId
import animalsos.drafts.data.createRoomAppStorage
import animalsos.media.PhotoPicker
import animalsos.policy.PolicyCatalog
import animalsos.policy.PolicyDocument
import animalsos.push.PushRegistration
import java.security.MessageDigest
import java.util.Locale
import java.util.Properties

fun createAndroidAppController(
    context: Context,
    backendOrigin: String?,
    pushRegistration: PushRegistration,
    photoPicker: PhotoPicker? = null,
): AppController {
    val storage = createRoomAppStorage(context)
    return createAppController(
        draftStorage = storage.draftStorage,
        publicCaseCache = storage.publicCaseCache,
        inboxPreviewCache = storage.inboxPreviewCache,
        secureSessionStore = createSecureSessionStore(context),
        backendOrigin = backendOrigin,
        pushRegistration = pushRegistration,
        platform = "android",
        photoPicker = photoPicker,
        locale = Locale.getDefault().language,
        installationId = { installationId(context) },
        messageDraftStorage = backendOrigin?.let { AndroidSecureSessionStore(context, "chat-draft-v1") },
    )
}

fun createAndroidPilotAppController(
    context: Context,
    pushRegistration: PushRegistration,
    photoPicker: PhotoPicker?,
): AppController {
    val assets = context.assets
    val config = Properties().apply { assets.open("pilot/configuration.properties").use(::load) }
    val origin = requireNotNull(config.getProperty("apiOrigin"))
    check(origin.startsWith("https://"))
    val locale = Locale.getDefault().language
    val policies = PolicyCatalog(
        versions = DocumentVersions(
            requireNotNull(config.getProperty("terms")),
            requireNotNull(config.getProperty("privacy")),
        ),
        rulesVersion = requireNotNull(config.getProperty("communityRules")),
        translations = PolicyCatalog.PilotLanguages.associateWith { language ->
            PolicyDocument.entries.associateWith { document ->
                assets.open("pilot/$language/${document.filename}").bufferedReader().use { it.readText() }
            }
        },
        preferredLanguage = locale.takeIf { it in PolicyCatalog.PilotLanguages } ?: "en",
    )
    val originKey = MessageDigest.getInstance("SHA-256").digest(origin.encodeToByteArray())
        .joinToString("") { "%02x".format(it) }

    val storage = createRoomAppStorage(context, "pilot-$originKey")
    return createAppController(
        draftStorage = storage.draftStorage,
        publicCaseCache = storage.publicCaseCache,
        inboxPreviewCache = storage.inboxPreviewCache,
        secureSessionStore = AndroidSecureSessionStore(context, "pilot-session-$originKey"),
        backendOrigin = origin,
        pushRegistration = pushRegistration,
        platform = "android",
        photoPicker = photoPicker,
        locale = locale,
        installationId = { installationId(context, "pilot-installation-$originKey") },
        messageDraftStorage = AndroidSecureSessionStore(context, "pilot-chat-$originKey"),
        policies = policies,
    )
}
