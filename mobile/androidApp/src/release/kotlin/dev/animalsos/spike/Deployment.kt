package dev.animalsos.spike

import android.content.Intent
import animalsos.createAndroidPilotAppController
import animalsos.map.MapPreviewMode

internal fun AnimalSosApplication.createDeploymentController() =
    createAndroidPilotAppController(this, pushRegistration, photoPicker)

@Suppress("UNUSED_PARAMETER")
internal fun deploymentMapModes(intent: Intent) =
    DeploymentMapModes(report = MapPreviewMode.Manual, nearby = MapPreviewMode.Demo)

internal const val nativeLocationEnabled = true
