package animalsos.cases

import animalsos.auth.SecureSessionStore
import animalsos.wire.primitive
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
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.boolean
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.jsonArray
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.put

internal class StoredMessageDraft(
    val target: CaseChatTarget,
    val assignmentId: String,
    val savedAt: Instant,
    val text: String,
    val command: CaseMessageCommand? = null,
) {
    fun matches(expected: CaseMessageCommand): Boolean =
        assignmentId == expected.assignmentId && command != null && command.clientMessageId == expected.clientMessageId &&
            command.requestKey == expected.requestKey && text == expected.text

    override fun toString(): String = "StoredMessageDraft"
}

internal enum class PendingSave { Ready, Retry, Rejected }

internal class MessageDraftStore(
    private val storage: SecureSessionStore,
    private val scope: CoroutineScope,
    private val now: () -> Instant = { Clock.System.now() },
    private val io: CoroutineDispatcher = Dispatchers.IO,
) {
    private val lock = Mutex()

    // Keep one editable draft. Editing a different case cannot evict a frozen send.
    fun save(target: CaseChatTarget, assignmentId: String, text: String) = queue {
        if (messageText(text) == null) {
            clearMatching { it.target == target && it.assignmentId == assignmentId && it.command == null }
        } else {
            val pending = read().filter { it.command != null }
            if (pending.none { it.target == target }) {
                write(pending + StoredMessageDraft(target, assignmentId, now(), text))
            }
        }
    }

    suspend fun restore(target: CaseChatTarget, assignmentId: String): StoredMessageDraft? = access(null) {
        val records = read()
        val draft = records.singleOrNull { it.target == target } ?: return@access null
        if (draft.assignmentId == assignmentId) draft else {
            write(records - draft)
            null
        }
    }

    // A retry must find the original protected command. Never renew its timestamp,
    // recreate a revoked command or displace an unresolved send to make room.
    suspend fun protect(target: CaseChatTarget, command: CaseMessageCommand, existingOnly: Boolean): PendingSave =
        access(PendingSave.Retry) {
            val records = read()
            val saved = records.singleOrNull { it.target == target }
            if (saved?.matches(command) == true) return@access PendingSave.Ready
            if (existingOnly || saved?.command != null || records.count { it.command != null } >= MaxPending) {
                return@access PendingSave.Rejected
            }
            val frozen = StoredMessageDraft(target, command.assignmentId, now(), command.text, command)
            write(records.filterNot { it.target == target } + frozen)
            PendingSave.Ready
        }

    fun resolve(target: CaseChatTarget, command: CaseMessageCommand) = queue {
        clearMatching { it.target == target && it.matches(command) }
    }

    fun discard(target: CaseChatTarget) = queue { clearMatching { it.target == target } }

    fun discardAll() = queue { write(emptyList()) }

    fun retainOwner(ownerId: String?) = queue {
        if (ownerId == null) write(emptyList())
        else clearMatching { it.target.ownerId != ownerId }
    }

    private fun clearMatching(matches: (StoredMessageDraft) -> Boolean) {
        val records = read()
        val remaining = records.filterNot(matches)
        if (remaining.size != records.size) write(remaining)
    }

    private fun write(records: List<StoredMessageDraft>) {
        if (records.isEmpty()) {
            try {
                storage.clear()
            } catch (cancelled: CancellationException) {
                throw cancelled
            } catch (_: Exception) {
                // A failed deletion must not turn a confirmed send into a retry.
                storage.write("[]")
            }
            return
        }
        storage.write(JsonArray(records.map { record ->
            buildJsonObject {
                put("owner", record.target.ownerId)
                put("case", record.target.caseId)
                put("reporter", record.target.reporter)
                put("assignment", record.assignmentId)
                put("saved_at", record.savedAt.toString())
                put("text", record.text)
                record.command?.let {
                    put("client_message_id", it.clientMessageId)
                    put("request_key", it.requestKey)
                }
            }
        }).toString())
    }

    private fun read(): List<StoredMessageDraft> {
        val value = storage.read() ?: return emptyList()
        val instant = now()
        val records = runCatching {
            val json = Json.parseToJsonElement(value)
            // The original protected store held a single editable object.
            val items = if (json is JsonObject) listOf(json) else json.jsonArray
            require(items.size <= MaxPending + 1)
            items.map { decode(it.jsonObject) }.also { drafts ->
                require(drafts.distinctBy { it.target }.size == drafts.size)
                require(drafts.count { it.command == null } <= 1 && drafts.count { it.command != null } <= MaxPending)
            }
        }.getOrNull()
        val current = records.orEmpty().filter { it.savedAt <= instant && instant - it.savedAt < 30.minutes }
        if (records?.size != current.size) write(current)
        return current
    }

    private fun decode(json: JsonObject): StoredMessageDraft {
        val assignmentId = json.string("assignment")
        val text = json.string("text").also { require(messageText(it) != null) }
        val command = if ("client_message_id" in json || "request_key" in json) {
            CaseMessageCommand(assignmentId, caseUuid(json.string("client_message_id")), caseUuid(json.string("request_key")), text)
        } else null
        return StoredMessageDraft(
            target = CaseChatTarget(json.string("owner"), json.string("case"), json.primitive("reporter").boolean),
            assignmentId = assignmentId,
            savedAt = Instant.parse(json.string("saved_at")),
            text = text,
            command = command,
        )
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

    private companion object {
        const val MaxPending = 4
    }
}
