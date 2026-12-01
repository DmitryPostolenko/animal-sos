package dev.animalsos.spike

import java.net.Proxy
import java.net.URI
import java.net.URLEncoder
import javax.net.ssl.HttpsURLConnection
import org.json.JSONObject

internal class PilotMailpitMessage(val id: String, val code: String)

internal fun pilotMailpitMessage(port: Int, address: String, previousId: String? = null): PilotMailpitMessage {
    fun request(path: String): JSONObject {
        val uri = URI("https://10.0.2.2:$port$path")
        val conn = uri.toURL().openConnection(Proxy.NO_PROXY) as HttpsURLConnection
        return try {
            conn.connectTimeout = 5_000
            conn.readTimeout = 5_000
            conn.instanceFollowRedirects = false
            check(conn.responseCode == 200) { "Local verification Mailpit endpoint unavailable" }
            JSONObject(conn.inputStream.bufferedReader().use { it.readText() })
        } finally {
            conn.disconnect()
        }
    }
    val query = URLEncoder.encode("to:$address", Charsets.UTF_8.name())
    repeat(25) {
        val messages = request("/api/v1/search?query=$query").optJSONArray("messages")
        if (messages != null && messages.length() > 0) {
            val id = messages.getJSONObject(0).getString("ID")
            if (id != previousId) {
                val message = request("/api/v1/message/$id")
                val code = checkNotNull(Regex("\\b[0-9]{6}\\b").find(message.getString("Text"))?.value)
                return PilotMailpitMessage(id, code)
            }
        }
        Thread.sleep(400)
    }
    error("No synthetic sign-in message")
}
