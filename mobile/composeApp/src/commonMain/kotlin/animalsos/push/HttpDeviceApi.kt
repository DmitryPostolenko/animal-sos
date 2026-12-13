package animalsos.push

import animalsos.cases.caseUuid
import animalsos.network.ApiTransport
import animalsos.wire.string
import io.ktor.http.HttpMethod
import io.ktor.http.HttpStatusCode
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put

internal class HttpDeviceApi(
    private val transport: ApiTransport,
) : DeviceApi {
    override suspend fun registerDevice(owner: String, installation: String, platform: String, token: String, locale: String): String =
        transport.authenticatedForOwner(caseUuid(owner)) { access ->
            transport.request("/devices", method = HttpMethod.Post, token = access, body = buildJsonObject {
                put("device_id", caseUuid(installation))
                put("platform", platform)
                put("provider_token", token)
                put("locale", locale)
            }) { json ->
                require(json.keys == setOf("id", "device_id", "platform", "locale", "state", "updated_at"))
                require(json.string("device_id") == installation && json.string("platform") == platform &&
                    json.string("locale") == locale && json.string("state") == "active")
                caseUuid(json.string("id"))
            }
        }

    override suspend fun removeDevice(owner: String, binding: String) {
        transport.authenticatedForOwner(caseUuid(owner)) { token ->
            transport.requestResponse("/devices/${caseUuid(binding)}", method = HttpMethod.Delete,
                expectedStatus = HttpStatusCode.NoContent, token = token)
        }
    }
}
