package dev.animalsos.spike

import android.content.Intent
import android.os.Build
import animalsos.createAndroidAppController
import animalsos.drafts.data.createDraftStorage
import animalsos.map.MapPreviewMode

internal fun AnimalSosApplication.createDeploymentController() = createAndroidAppController(
    context = this,
    draftStorage = createDraftStorage(this),
    backendOrigin = "http://10.0.2.2:18080".takeIf { Build.HARDWARE in setOf("ranchu", "goldfish") },
    pushRegistration = pushRegistration,
    photoPicker = photoPicker,
)

internal fun AnimalSosApplication.deploymentMapModes(intent: Intent) = DeploymentMapModes(
    report = if (intent.getBooleanExtra("simulate_map_failure", false)) MapPreviewMode.StyleFailure else MapPreviewMode.Demo,
)

internal const val nativeLocationEnabled = false
