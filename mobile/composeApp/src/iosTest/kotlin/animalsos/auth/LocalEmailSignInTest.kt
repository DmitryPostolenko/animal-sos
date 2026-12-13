package animalsos.auth

import animalsos.wire.parseObject
import io.ktor.client.HttpClient
import io.ktor.client.request.get
import io.ktor.client.request.parameter
import io.ktor.client.statement.bodyAsText
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertTrue
import kotlin.uuid.Uuid
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.test.runTest
import kotlinx.coroutines.withContext
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.jsonObject
import platform.Foundation.NSProcessInfo

class LocalEmailSignInTest {
    @Test
    fun localMailpitCodeCreatesAndRevokesASessionOverDarwin() = runTest {
        val environment = NSProcessInfo.processInfo.environment
        if (environment["ANIMAL_SOS_LOCAL_AUTH_TEST"] != "1") return@runTest
        val mailpitPort = (environment["ANIMAL_SOS_AUTH_MAILPIT_PORT"] as? String)?.toInt() ?: 18025
        val address = "demo-ios-${Uuid.random()}@example.invalid"
        platformAuthHttpClient().use { client ->
            val api = HttpAuthApi(client, "http://localhost:18080")
            val deviceId = installationId()
            val docs = api.documents()
            assertTrue(docs.isLocalDemo)
            val challenge = api.requestCode(address, "en", deviceId)
            val pair = api.verify(challenge.id, readMailpitCode(client, address, mailpitPort), docs, deviceId)
            try {
                assertTrue(api.me(pair.accessToken).id.isNotEmpty())
            } finally {
                api.logout(pair.accessToken, all = false)
            }
            val error = assertFailsWith<AuthApiError> { api.me(pair.accessToken) }
            assertEquals(401, error.status)
        }
        println("Local synthetic Mailpit sign-in and sign-out verified over Darwin")
    }

    private suspend fun readMailpitCode(client: HttpClient, address: String, port: Int): String {
        val base = "http://localhost:$port/api/v1"
        repeat(30) {
            val response = client.get("$base/search") { parameter("query", "to:$address") }
            val messages = parseObject(response.bodyAsText())["messages"] as? JsonArray
            if (!messages.isNullOrEmpty()) {
                val id = messages.first().jsonObject.text("ID")
                val text = parseObject(client.get("$base/message/$id").bodyAsText()).text("Text")
                return checkNotNull(Regex("\\b[0-9]{6}\\b").find(text)?.value) { "Mailpit code missing" }
            }
            withContext(Dispatchers.Default) { delay(500) }
        }
        error("No local sign-in message arrived")
    }
}
