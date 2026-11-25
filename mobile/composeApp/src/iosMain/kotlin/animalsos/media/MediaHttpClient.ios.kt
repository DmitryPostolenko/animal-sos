package animalsos.media

import io.ktor.client.HttpClient
import io.ktor.client.engine.darwin.Darwin
import io.ktor.client.engine.darwin.KtorNSURLSessionDelegate
import platform.Foundation.NSURLSession
import platform.Foundation.NSURLSessionConfiguration
import platform.Foundation.NSURLRequestReloadIgnoringLocalCacheData

internal actual fun platformMediaHttpClient() = HttpClient(Darwin) {
    followRedirects = false
    engine {
        val configuration = NSURLSessionConfiguration.ephemeralSessionConfiguration().apply {
            URLCache = null
            URLCredentialStorage = null
            HTTPCookieStorage = null
            HTTPShouldSetCookies = false
            requestCachePolicy = NSURLRequestReloadIgnoringLocalCacheData
            connectionProxyDictionary = emptyMap<Any?, Any>()
        }
        // Ktor 3.4.2's delegate declines NSURLSession redirects before Ktor sees the response.
        val delegate = KtorNSURLSessionDelegate(null)
        usePreconfiguredSession(NSURLSession.sessionWithConfiguration(configuration, delegate, null), delegate)
    }
}
