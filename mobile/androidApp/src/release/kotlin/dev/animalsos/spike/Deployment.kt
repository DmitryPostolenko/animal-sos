package dev.animalsos.spike

import android.content.Intent
import animalsos.createAndroidPilotAppController
import animalsos.map.MapPreviewMode
import java.util.Properties

internal fun AnimalSosApplication.createDeploymentController() =
    createAndroidPilotAppController(this, pushRegistration, photoPicker)

@Suppress("UNUSED_PARAMETER")
internal fun AnimalSosApplication.deploymentMapModes(intent: Intent): DeploymentMapModes {
    val config = Properties().apply { assets.open("pilot/configuration.properties").use(::load) }
    val mode = MapPreviewMode.Configured(
        apiOrigin = requireNotNull(config.getProperty("apiOrigin")),
        style = requireNotNull(config.getProperty("mapStyle")),
    )
    return DeploymentMapModes(report = if (mode.rehearsal) MapPreviewMode.Manual else mode, nearby = mode)
}

internal const val nativeLocationEnabled = true
