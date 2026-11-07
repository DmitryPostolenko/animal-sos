package animalsos.auth

import io.ktor.client.HttpClient
import io.ktor.client.engine.darwin.Darwin

internal actual fun platformAuthHttpClient() = HttpClient(Darwin) {
    configureAuthClient()
    engine {
        configureSession {
            URLCache = null
            HTTPCookieStorage = null
            connectionProxyDictionary = emptyMap<Any?, Any>()
        }
    }
}
