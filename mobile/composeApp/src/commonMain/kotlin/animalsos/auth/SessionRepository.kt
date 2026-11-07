package animalsos.auth

import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineDispatcher
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.contentOrNull
import kotlinx.serialization.json.jsonPrimitive
import kotlinx.serialization.json.put
import kotlin.time.Clock
import kotlin.time.Instant

internal class SessionStorageError : Exception()

internal class SessionRepository(
    private val api: AuthApi,
    private val store: SecureSessionStore,
    private val newRefreshKey: () -> String,
    private val now: () -> Instant = { Clock.System.now() },
    private val storageDispatcher: CoroutineDispatcher = Dispatchers.Default,
) {
    private val mutex = Mutex()

    suspend fun confirmSignIn(tokens: TokenPair): AccountProfile = mutex.withLock {
        val profile = api.me(tokens.accessToken)
        currentCoroutineContext().ensureActive()
        try {
            withContext(NonCancellable) { write(StoredSession(profile.id, tokens)) }
            currentCoroutineContext().ensureActive()
        } catch (cancelled: CancellationException) {
            withContext(NonCancellable) { clear() }
            throw cancelled
        }
        profile
    }

    suspend fun restore(): AccountProfile? = authenticated { api.me(it) }

    suspend fun updateDisplayName(name: String): AccountProfile? = authenticated {
        api.updateDisplayName(it, name)
    }

    suspend fun signOut(all: Boolean): Boolean = mutex.withLock {
        val stored = try {
            read()
        } catch (_: SessionStorageError) {
            null
        }
        withContext(NonCancellable) { clear() }
        if (stored == null) return@withLock false

        try {
            // The access token can still revoke its family after an ambiguous rotation.
            if (stored.tokens.accessExpiresAt > now()) {
                try {
                    api.logout(stored.tokens.accessToken, all)
                    return@withLock true
                } catch (error: AuthApiError) {
                    if (error.status != 401) throw error
                }
            }
            if (stored.tokens.refreshExpiresAt <= now()) return@withLock false
            val tokens = api.refresh(stored.tokens.refreshToken, stored.pendingRefreshKey ?: newRefreshKey())
            api.logout(tokens.accessToken, all)
            true
        } catch (cancelled: CancellationException) {
            throw cancelled
        } catch (_: Exception) {
            false
        }
    }

    private suspend fun authenticated(request: suspend (String) -> AccountProfile): AccountProfile? =
        mutex.withLock {
            var session = read() ?: return@withLock null
            if (session.tokens.refreshExpiresAt <= now()) {
                clear()
                return@withLock null
            }
            val needsRefresh = session.pendingRefreshKey != null || session.tokens.accessExpiresAt <= now()
            try {
                if (needsRefresh) session = rotate(session)
                val profile = try {
                    request(session.tokens.accessToken)
                } catch (error: AuthApiError) {
                    if (error.status != 401 || needsRefresh) throw error
                    session = rotate(session)
                    request(session.tokens.accessToken)
                }
                if (profile.id != session.ownerId) {
                    clear()
                    return@withLock null
                }
                profile
            } catch (error: AuthApiError) {
                if (error.status != 401 && error.status != 403) throw error
                clear()
                null
            }
        }

    private suspend fun rotate(session: StoredSession): StoredSession {
        val pending = if (session.pendingRefreshKey == null) {
            session.copy(pendingRefreshKey = newRefreshKey()).also { write(it) }
        } else {
            session
        }
        val tokens = api.refresh(pending.tokens.refreshToken, checkNotNull(pending.pendingRefreshKey))
        currentCoroutineContext().ensureActive()
        return StoredSession(pending.ownerId, tokens).also { write(it) }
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

    private suspend fun clear() = storage { store.clear() }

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
