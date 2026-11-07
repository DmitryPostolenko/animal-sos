package animalsos.auth

import io.ktor.client.HttpClient
import io.ktor.client.engine.okhttp.OkHttp
import java.net.Proxy

internal actual fun platformAuthHttpClient() = HttpClient(OkHttp) {
    configureAuthClient()
    engine {
        config {
            proxy(Proxy.NO_PROXY)
            retryOnConnectionFailure(false)
            followRedirects(false)
            followSslRedirects(false)
        }
    }
}
