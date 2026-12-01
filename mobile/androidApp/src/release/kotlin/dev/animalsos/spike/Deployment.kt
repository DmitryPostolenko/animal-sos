package dev.animalsos.spike

import android.content.Intent
import animalsos.createAndroidPilotAppController
import animalsos.map.MapPreviewMode

internal fun AnimalSosApplication.createDeploymentController() =
    createAndroidPilotAppController(this, pushRegistration, photoPicker)

@Suppress("UNUSED_PARAMETER")
internal fun deploymentMapMode(intent: Intent): MapPreviewMode = MapPreviewMode.Manual

internal const val nativeLocationEnabled = true
