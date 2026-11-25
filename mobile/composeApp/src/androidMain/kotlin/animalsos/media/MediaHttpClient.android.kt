package animalsos.media

import io.ktor.client.HttpClient
import io.ktor.client.engine.okhttp.OkHttp
import java.net.Proxy

internal actual fun platformMediaHttpClient() = HttpClient(OkHttp) {
    followRedirects = false
    engine {
        config {
            cache(null)
            proxy(Proxy.NO_PROXY)
            retryOnConnectionFailure(false)
            followRedirects(false)
            followSslRedirects(false)
        }
    }
}
