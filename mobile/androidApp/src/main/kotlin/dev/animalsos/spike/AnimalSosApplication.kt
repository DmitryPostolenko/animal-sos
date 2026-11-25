package dev.animalsos.spike

import android.app.Application
import android.os.Build
import animalsos.createAndroidAppController
import animalsos.drafts.DraftStorage
import animalsos.drafts.data.createDraftStorage
import animalsos.support.SupportBilling
import dev.animalsos.spike.media.AndroidPhotoPicker
import dev.animalsos.spike.push.AndroidPushRegistration
import dev.animalsos.spike.support.AndroidSupportBilling

class AnimalSosApplication : Application() {
    val draftStorage: DraftStorage by lazy { createDraftStorage(this) }
    val appController by lazy {
        val localAuth = BuildConfig.LOCAL_AUTH && Build.HARDWARE in setOf("ranchu", "goldfish")
        createAndroidAppController(this, draftStorage, localAuth, pushRegistration, photoPicker)
    }
    internal val photoPicker by lazy { AndroidPhotoPicker(this) }
    internal val pushRegistration: AndroidPushRegistration by lazy { AndroidPushRegistration(this) }
    val supportBilling: SupportBilling by lazy { AndroidSupportBilling() }
}
