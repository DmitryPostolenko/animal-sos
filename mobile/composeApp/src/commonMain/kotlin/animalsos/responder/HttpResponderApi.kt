package animalsos.responder

import animalsos.cases.caseUuid
import animalsos.network.ApiTransport
import io.ktor.http.HttpMethod
import io.ktor.http.HttpStatusCode

internal class HttpResponderApi(
    private val transport: ApiTransport,
) : ResponderApi {
    override suspend fun profile(ownerId: String): ResponderProfile {
        val owner = caseUuid(ownerId)
        return transport.authenticatedForOwner(owner) { token ->
            transport.request("/me/responder-profile", token = token) { it.toProfile(owner) }
        }
    }

    override suspend fun apply(ownerId: String, key: String, application: ResponderApplication): ResponderProfile {
        val owner = caseUuid(ownerId)
        val command = caseUuid(key)
        val body = application.toApplicationBody()
        return transport.authenticatedForOwner(owner) { token ->
            transport.request(
                "/responders/application",
                method = HttpMethod.Post,
                expectedStatus = HttpStatusCode.Created,
                body = body,
                token = token,
                idempotencyKey = command,
            ) { it.toProfile(owner) }
        }
    }

    override suspend fun update(ownerId: String, key: String, changes: ResponderProfilePatch): ResponderProfile {
        val owner = caseUuid(ownerId)
        val command = caseUuid(key)
        val body = changes.toProfilePatchBody()
        return transport.authenticatedForOwner(owner) { token ->
            transport.request(
                "/me/responder-profile",
                method = HttpMethod.Patch,
                body = body,
                token = token,
                idempotencyKey = command,
            ) { it.toProfile(owner) }
        }
    }

    override suspend fun eligibleCases(ownerId: String, cursor: String?): EligibleCasesPage {
        val owner = caseUuid(ownerId)
        return transport.authenticatedForOwner(owner) { token ->
            transport.request(
                "/responder/cases",
                query = mapOf("scope" to "eligible", "cursor" to cursor),
                token = token,
            ) { it.toEligibleCasesPage() }
        }
    }
}
