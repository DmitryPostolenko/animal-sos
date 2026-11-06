package dev.animalsos.spike

import android.app.Application
import animalsos.createAppController
import animalsos.drafts.DraftStorage
import animalsos.drafts.data.createDraftStorage
import animalsos.push.PushRegistration
import animalsos.support.SupportBilling
import dev.animalsos.spike.push.AndroidPushRegistration
import dev.animalsos.spike.support.AndroidSupportBilling

class AnimalSosApplication : Application() {
    val draftStorage: DraftStorage by lazy { createDraftStorage(this) }
    val draftController by lazy { createAppController(draftStorage) }
    val pushRegistration: PushRegistration by lazy { AndroidPushRegistration(this) }
    val supportBilling: SupportBilling by lazy { AndroidSupportBilling() }
}
