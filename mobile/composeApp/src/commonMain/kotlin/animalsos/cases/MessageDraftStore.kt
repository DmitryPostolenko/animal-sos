package animalsos.cases

import animalsos.auth.SecureSessionStore
import animalsos.wire.string
import kotlin.time.Clock
import kotlin.time.Duration.Companion.minutes
import kotlin.time.Instant
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineDispatcher
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.CoroutineStart
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.IO
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.boolean
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import kotlinx.serialization.json.put

internal class MessageDraftStore(
    private val storage: SecureSessionStore,
    private val scope: CoroutineScope,
    private val now: () -> Instant = { Clock.System.now() },
    private val io: CoroutineDispatcher = Dispatchers.IO,
) {
    private val lock = Mutex()

    fun save(target: CaseChatTarget, assignmentId: String, text: String) {
        queue {
            if (messageText(text) == null) {
                clearMatching { it.target == target && it.assignmentId == assignmentId }
            } else {
                storage.write(buildJsonObject {
                    put("owner", target.ownerId)
                    put("case", target.caseId)
                    put("reporter", target.reporter)
                    put("assignment", assignmentId)
                    put("saved_at", now().toString())
                    put("text", text)
                }.toString())
            }
        }
    }

    suspend fun restore(target: CaseChatTarget, assignmentId: String): String? = access(null) {
        val draft = read()?.takeIf { it.target == target } ?: return@access null
        if (draft.assignmentId == assignmentId) {
            draft.text
        } else {
            storage.clear()
            null
        }
    }

    suspend fun removeBeforeSend(target: CaseChatTarget, assignmentId: String): Boolean = access(false) {
        clearMatching { it.target == target && it.assignmentId == assignmentId }
        true
    }

    fun discard(target: CaseChatTarget) = queue { clearMatching { it.target == target } }

    fun discardAll() = queue { storage.clear() }

    fun retainOwner(ownerId: String?) = queue {
        if (ownerId == null) storage.clear()
        else clearMatching { it.target.ownerId != ownerId }
    }

    private fun clearMatching(matches: (StoredDraft) -> Boolean) {
        if (read()?.let(matches) == true) storage.clear()
    }

    private fun read(): StoredDraft? {
        val value = storage.read() ?: return null
        val draft = runCatching {
            val json = Json.parseToJsonElement(value).jsonObject
            StoredDraft(
                target = CaseChatTarget(json.string("owner"), json.string("case"), json.getValue("reporter").jsonPrimitive.boolean),
                assignmentId = json.string("assignment"),
                savedAt = Instant.parse(json.string("saved_at")),
                text = json.string("text").also { require(messageText(it) != null) },
            )
        }.getOrNull()
        val instant = now()
        if (draft == null || draft.savedAt > instant || instant - draft.savedAt >= 30.minutes) {
            storage.clear()
            return null
        }
        return draft
    }

    private fun queue(action: () -> Unit) {
        // Enter the lock before yielding so an edit cannot overtake a later discard.
        scope.launch(start = CoroutineStart.UNDISPATCHED) { access(Unit, action) }
    }

    private suspend fun <T> access(fallback: T, action: () -> T): T = lock.withLock {
        withContext(io) {
            try {
                action()
            } catch (cancelled: CancellationException) {
                throw cancelled
            } catch (_: Exception) {
                fallback
            }
        }
    }

    private class StoredDraft(
        val target: CaseChatTarget,
        val assignmentId: String,
        val savedAt: Instant,
        val text: String,
    )
}
