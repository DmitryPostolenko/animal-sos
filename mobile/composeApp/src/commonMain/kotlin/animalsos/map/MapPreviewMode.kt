package animalsos.map

import org.maplibre.compose.map.DefaultMapRuntime
import org.maplibre.compose.resource.MapResourceLoad
import org.maplibre.compose.resource.MapResourceProvider
import kotlin.time.Instant

sealed interface MapPreviewMode {
    data object Demo : MapPreviewMode
    data object StyleFailure : MapPreviewMode
    data object Manual : MapPreviewMode

    // The release host reads this from its build-time asset, never from an incoming Intent.
    class Configured(apiOrigin: String, style: String) : MapPreviewMode {
        val rehearsal = apiOrigin == "https://api.animalsos.test:18443"
        private val url = style.also {
            require(if (rehearsal) it == "rehearsal" else MapTilerStyle.matches(it))
        }
        internal val styleUrl: String get() = if (rehearsal) rehearsalStyleUrl else url

        override fun toString() = "Configured map"
    }
}

private val MapTilerStyle = Regex("""https://api\.maptiler\.com/maps/[A-Za-z0-9_-]+/style\.json\?key=[A-Za-z0-9_-]+""")
private const val RehearsalStyle = "https://maps.animalsos.test/style.json"

// Exercise the native URL loader without DNS, credentials or a provider request.
// The runtime is process-wide. Activity recreation must not configure it twice.
private val rehearsalStyleUrl by lazy {
    DefaultMapRuntime.configure {
        resourceProvider = MapResourceProvider(
            accepts = { it.url == RehearsalStyle },
            load = {
                MapResourceLoad.Bytes(
                    demoStyle.json.encodeToByteArray(),
                    mustRevalidate = true,
                    expires = Instant.fromEpochMilliseconds(0),
                )
            },
        )
    }
    RehearsalStyle
}
