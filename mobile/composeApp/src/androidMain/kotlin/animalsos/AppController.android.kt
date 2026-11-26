package animalsos

import android.content.Context
import animalsos.auth.AndroidSecureSessionStore
import animalsos.auth.createSecureSessionStore
import animalsos.auth.installationId
import animalsos.drafts.DraftStorage
import animalsos.media.PhotoPicker
import animalsos.push.PushRegistration
import java.util.Locale

fun createAndroidAppController(context: Context, draftStorage: DraftStorage, localAuth: Boolean, pushRegistration: PushRegistration, photoPicker: PhotoPicker? = null): AppController =
    createAppController(
        draftStorage = draftStorage,
        secureSessionStore = createSecureSessionStore(context),
        localAuthUrl = "http://10.0.2.2:18080".takeIf { localAuth },
        pushRegistration = pushRegistration,
        platform = "android",
        photoPicker = photoPicker,
        locale = Locale.getDefault().language,
        installationId = { installationId(context) },
        messageDraftStorage = if (localAuth) AndroidSecureSessionStore(context, "chat-draft-v1") else null,
    )
