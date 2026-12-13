package animalsos.auth

import animalsos.wire.parseObject
import kotlin.time.Clock
import kotlin.time.Instant
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.CoroutineDispatcher
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.asSharedFlow
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.contentOrNull
import kotlinx.serialization.json.jsonPrimitive
import kotlinx.serialization.json.put

internal class SessionStorageError : Exception()

// The request runs inside the session generation fence, including a possible refresh.
internal interface TokenProvider {
    suspend fun <T : Any> authenticatedForOwner(ownerId: String, request: suspend (String) -> T): T
}

internal class SessionRepository(
    private val api: AuthApi,
    private val store: SecureSessionStore,
    private val newRefreshKey: () -> String,
    private val now: () -> Instant = { Clock.System.now() },
    private val storageDispatcher: CoroutineDispatcher = Dispatchers.Default,
) : TokenProvider {
    private val mutex = Mutex()
    // Deletion has priority over late responses, including 401s that would cancel receipt cleanup.
    private val deletion = Mutex()
    private var deletedSessionPendingClear = false
    private var clearFailed = false
    private val invalidatedOwner = MutableSharedFlow<String>(extraBufferCapacity = 1)
    val invalidatedOwners = invalidatedOwner.asSharedFlow()

    // A new login always replaces the generation, even if the account and tokens are identical.
    private class Generation {
        var rotation = Rotation()
    }

    private class Rotation {
        var flight: Flight? = null
    }

    private class Flight(val key: String) {
        val result = CompletableDeferred<TokenPair?>()
    }

    private class Snapshot(
        val generation: Generation,
        val session: StoredSession,
        val rotation: Rotation = generation.rotation,
    )

    private var current = Generation()

    private suspend fun <T> state(deleting: Boolean = false, action: suspend () -> T): T =
        if (deleting) mutex.withLock { action() }
        else deletion.withLock { mutex.withLock { action() } }

    suspend fun confirmSignIn(tokens: TokenPair): AccountProfile {
        val generation = state {
            check(!deletedSessionPendingClear)
            current
        }
        val profile = api.me(tokens.accessToken)
        return state {
            currentCoroutineContext().ensureActive()
            if (current !== generation) throw AuthApiError(401, "AUTH_REQUIRED", null)
            try {
                withContext(NonCancellable) {
                    write(StoredSession(profile.id, tokens))
                    clearFailed = false
                    current = Generation()
                }
                currentCoroutineContext().ensureActive()
            } catch (cancelled: CancellationException) {
                clear()
                throw cancelled
            }
            profile
        }
    }

    suspend fun restore(): AccountProfile? = authenticated { api.me(it) }

    suspend fun updateDisplayName(name: String): AccountProfile? = authenticated {
        api.updateDisplayName(it, name)
    }

    suspend fun confirmDeletion(
        ownerId: String,
        challengeId: String,
        code: String,
        onAccepted: (DeletionReceipt) -> Unit,
    ) = deletion.withLock {
        authenticated(ownerId, clearOnForbidden = false, onAccepted = onAccepted) { token ->
            api.confirmDeletion(token, challengeId, code)
        } ?: throw AuthApiError(401, "AUTH_REQUIRED", null)
        Unit
    }

    suspend fun clearDeletedSession() = state {
        if (deletedSessionPendingClear) {
            clear()
            deletedSessionPendingClear = false
        }
    }

    suspend fun signOut(all: Boolean): Boolean {
        val (stored, rotation) = state {
            val session = try {
                read()
            } catch (_: SessionStorageError) {
                null
            }
            val flight = current.rotation.flight?.result
            clear()
            session to flight
        }
        if (stored == null) return false

        return try {
            // The access token can still revoke its family after an ambiguous rotation.
            if (stored.tokens.accessExpiresAt > now()) {
                try {
                    api.logout(stored.tokens.accessToken, all)
                    return true
                } catch (error: AuthApiError) {
                    if (error.status != 401) throw error
                }
            }
            if (stored.tokens.refreshExpiresAt <= now()) return false
            val tokens = rotation?.await()
                ?: api.refresh(stored.tokens.refreshToken, stored.pendingRefreshKey ?: newRefreshKey())
            api.logout(tokens.accessToken, all)
            true
        } catch (cancelled: CancellationException) {
            throw cancelled
        } catch (_: Exception) {
            false
        }
    }

    override suspend fun <T : Any> authenticatedForOwner(ownerId: String, request: suspend (String) -> T): T =
        authenticated(ownerId, clearOnForbidden = false, request = request)
            ?: throw AuthApiError(401, "AUTH_REQUIRED", null)

    private suspend fun authenticated(request: suspend (String) -> AccountProfile): AccountProfile? =
        authenticated(
            expectedOwnerId = null,
            clearOnForbidden = true,
            validate = { profile, ownerId -> profile.id == ownerId },
            request = request,
        )

    private suspend fun <T : Any> authenticated(
        expectedOwnerId: String?,
        clearOnForbidden: Boolean,
        onAccepted: ((T) -> Unit)? = null,
        validate: (T, String) -> Boolean = { _, _ -> true },
        request: suspend (String) -> T,
    ): T? {
        val deleting = onAccepted != null
        var snapshot = state(deleting) {
            if (deletedSessionPendingClear) return@state null
            if (clearFailed) throw SessionStorageError()
            val session = read() ?: return@state null
            if (expectedOwnerId != null && session.ownerId != expectedOwnerId) return@state null
            if (session.tokens.refreshExpiresAt <= now()) {
                endSession(session.ownerId)
                return@state null
            }
            Snapshot(current, session)
        } ?: return null

        val session = snapshot.session
        val needsRefresh = session.pendingRefreshKey != null || session.tokens.accessExpiresAt <= now()
        try {
            if (needsRefresh) snapshot = rotate(snapshot, deleting) ?: return null
            val result = try {
                request(snapshot.session.tokens.accessToken)
            } catch (error: AuthApiError) {
                if (error.status != 401 || needsRefresh || error.code == "AUTH_CHALLENGE_INVALID") throw error
                snapshot = rotate(snapshot, deleting) ?: return null
                request(snapshot.session.tokens.accessToken)
            }
            if (onAccepted != null) {
                // Once the server accepted deletion, cancellation must not reopen the session.
                withContext(NonCancellable) {
                    mutex.withLock {
                        deletedSessionPendingClear = true
                        current = Generation()
                        onAccepted(result)
                    }
                }
                return result
            }
            currentCoroutineContext().ensureActive()
            return state(deleting) {
                if (current !== snapshot.generation) return@state null
                if (!validate(result, session.ownerId)) {
                    endSession(session.ownerId)
                    return@state null
                }
                result
            }
        } catch (cancelled: CancellationException) {
            throw cancelled
        } catch (error: Exception) {
            currentCoroutineContext().ensureActive()
            return state(deleting) {
                if (current !== snapshot.generation) return@state null
                if (error !is AuthApiError || error.code == "AUTH_CHALLENGE_INVALID" ||
                    (error.status != 401 && !(clearOnForbidden && error.status == 403))
                ) throw error
                if (error.status != 401 || snapshot.rotation === current.rotation) endSession(session.ownerId)
                null
            }
        }
    }

    private suspend fun endSession(ownerId: String) {
        try {
            clear()
        } finally {
            invalidatedOwner.tryEmit(ownerId)
        }
    }

    // Each request retains its rotation even after completion. A delayed 401 sees the same
    // outcome as its peers, while a later request can retry an ambiguous failure.
    private suspend fun rotate(initial: Snapshot, deleting: Boolean): Snapshot? {
        var snapshot = initial
        while (true) {
            var leader = false
            val flight = state(deleting) {
                if (current !== snapshot.generation) return@state null
                snapshot.rotation.flight ?: run {
                    val session = snapshot.session
                    val key = session.pendingRefreshKey ?: newRefreshKey()
                    if (session.pendingRefreshKey == null) write(session.copy(pendingRefreshKey = key))
                    leader = true
                    Flight(key).also { snapshot.rotation.flight = it }
                }
            } ?: return null
            if (leader) refresh(snapshot, flight)
            flight.result.await()
            currentCoroutineContext().ensureActive()
            val latest = state(deleting) {
                if (current !== snapshot.generation) return@state null
                read()?.let { Snapshot(current, it) }
            } ?: return null
            // Join a newer rotation or replay the durable key left by a cancelled leader.
            if (latest.session.pendingRefreshKey == null) return latest
            snapshot = latest
        }
    }

    private suspend fun refresh(snapshot: Snapshot, flight: Flight) {
        val session = snapshot.session
        val outcome = runCatching {
            api.refresh(session.tokens.refreshToken, flight.key).also {
                currentCoroutineContext().ensureActive()
            }
        }
        // A deletion can be waiting for this flight, so publishing must only take the state lock.
        withContext(NonCancellable) {
            mutex.withLock {
                snapshot.generation.rotation = Rotation()
                try {
                    val error = outcome.exceptionOrNull()
                    val tokens = outcome.getOrNull()
                    if (current === snapshot.generation) {
                        if (tokens != null) write(StoredSession(session.ownerId, tokens))
                        if (error is AuthApiError && error.status == 401 && error.code != "AUTH_CHALLENGE_INVALID") {
                            endSession(session.ownerId)
                        }
                    }
                    if (error == null || error is CancellationException) flight.result.complete(tokens)
                    else flight.result.completeExceptionally(error)
                } catch (error: Throwable) {
                    flight.result.completeExceptionally(error)
                    throw error
                }
            }
        }
        outcome.exceptionOrNull()?.let { throw it }
    }

    private suspend fun read(): StoredSession? = storage {
        store.read()?.let { value ->
            val json = parseObject(value)
            StoredSession(
                ownerId = json.text("owner_id"),
                tokens = json.toTokenPair(),
                pendingRefreshKey = json["pending_refresh_key"]?.jsonPrimitive?.contentOrNull,
            )
        }
    }

    private suspend fun write(session: StoredSession) = storage {
        val encoded = buildJsonObject {
            put("owner_id", session.ownerId)
            put("access_token", session.tokens.accessToken)
            put("access_expires_at", session.tokens.accessExpiresAt.toString())
            put("refresh_token", session.tokens.refreshToken)
            put("refresh_expires_at", session.tokens.refreshExpiresAt.toString())
            session.pendingRefreshKey?.let { put("pending_refresh_key", it) }
        }
        store.write(encoded.toString())
    }

    private suspend fun clear() = withContext(NonCancellable) {
        // Fence in-flight work even if the platform cannot erase credentials until a retry.
        current = Generation()
        clearFailed = true
        storage { store.clear() }
        clearFailed = false
    }

    private suspend fun <T> storage(action: () -> T): T = withContext(storageDispatcher) {
        try {
            action()
        } catch (cancelled: CancellationException) {
            throw cancelled
        } catch (_: Exception) {
            throw SessionStorageError()
        }
    }

    private data class StoredSession(
        val ownerId: String,
        val tokens: TokenPair,
        val pendingRefreshKey: String? = null,
    ) {
        override fun toString(): String = "StoredSession"
    }
}
