package dev.animalsos.spike

import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import animalsos.App
import animalsos.map.MapPreviewMode

class MainActivity : ComponentActivity() {
    override fun onStart() {
        super.onStart()
        (application as AnimalSosApplication).appController.onForeground()
    }

    override fun onResume() {
        super.onResume()
        (application as AnimalSosApplication).appController.setChatForeground(true)
    }

    override fun onPause() {
        (application as AnimalSosApplication).appController.setChatForeground(false)
        super.onPause()
    }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        enableEdgeToEdge()
        val mode = if (intent.getBooleanExtra("simulate_map_failure", false)) {
            MapPreviewMode.StyleFailure
        } else {
            MapPreviewMode.Demo
        }
        val controller = (application as AnimalSosApplication).appController
        setContent { App(controller = controller, mapMode = mode) }
    }
}
