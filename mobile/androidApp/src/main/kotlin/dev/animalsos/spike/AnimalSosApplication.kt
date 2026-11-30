package dev.animalsos.spike

import android.app.Application
import animalsos.support.SupportBilling
import dev.animalsos.spike.media.AndroidPhotoPicker
import dev.animalsos.spike.push.AndroidPushRegistration
import dev.animalsos.spike.support.AndroidSupportBilling

class AnimalSosApplication : Application() {
    val appController by lazy { createDeploymentController() }
    internal val photoPicker by lazy { AndroidPhotoPicker(this) }
    internal val pushRegistration: AndroidPushRegistration by lazy { AndroidPushRegistration(this) }
    val supportBilling: SupportBilling by lazy { AndroidSupportBilling() }
}
