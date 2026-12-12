package animalsos.auth

import io.ktor.client.HttpClient
import io.ktor.client.engine.okhttp.OkHttp
import java.net.Proxy
import java.util.concurrent.TimeUnit
import okhttp3.ConnectionPool

internal actual fun platformAuthHttpClient() = HttpClient(OkHttp) {
    configureAuthClient()
    engine {
        config {
            proxy(Proxy.NO_PROXY)
            // Retire idle connections before the API's 30-second cutoff. A missed
            // response must still go through the command's explicit retry path.
            connectionPool(ConnectionPool(5, 20, TimeUnit.SECONDS))
            retryOnConnectionFailure(false)
            followRedirects(false)
            followSslRedirects(false)
        }
    }
}
