package animalsos.navigation

import android.content.ActivityNotFoundException
import android.content.Context
import android.content.Intent
import android.net.Uri
import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
import androidx.compose.ui.platform.LocalContext
import animalsos.location.GeoPoint

@Composable
internal actual fun rememberExternalNavigation(): ExternalNavigation {
    val context = LocalContext.current
    return remember(context) { AndroidExternalNavigation(context) }
}

private class AndroidExternalNavigation(private val context: Context) : ExternalNavigation {
    override fun openDirections(destination: GeoPoint): Boolean {
        val coordinates = "${destination.lat},${destination.lon}"
        val directions = Intent(Intent.ACTION_VIEW, Uri.parse("google.navigation:q=$coordinates"))
            .setPackage("com.google.android.apps.maps")
        val map = Intent(Intent.ACTION_VIEW, Uri.parse("geo:0,0?q=$coordinates"))
        return open(directions) || open(map)
    }

    private fun open(intent: Intent): Boolean = try {
        context.startActivity(intent.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
        true
    } catch (_: ActivityNotFoundException) {
        false
    } catch (_: SecurityException) {
        false
    }
}
