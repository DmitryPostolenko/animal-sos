package animalsos

import android.content.Context
import animalsos.auth.createSecureSessionStore
import animalsos.auth.installationId
import animalsos.drafts.DraftStorage
import animalsos.push.PushRegistration
import java.util.Locale

fun createAndroidAppController(context: Context, draftStorage: DraftStorage, localAuth: Boolean, pushRegistration: PushRegistration): AppController =
    createAppController(
        draftStorage = draftStorage,
        secureSessionStore = createSecureSessionStore(context),
        localAuthUrl = "http://10.0.2.2:18080".takeIf { localAuth },
        pushRegistration = pushRegistration,
        platform = "android",
        locale = Locale.getDefault().language,
        installationId = { installationId(context) },
    )
