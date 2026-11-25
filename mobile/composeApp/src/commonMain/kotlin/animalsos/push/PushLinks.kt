package animalsos.push

import animalsos.cases.caseUuid
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow

internal class PushLinks {
    private val links = MutableStateFlow<String?>(null)
    val pending = links.asStateFlow()
    private val received = linkedSetOf<String>()

    fun tapped(rawId: String) {
        pushNotificationId(rawId)?.let { links.value = it }
    }

    fun consume(id: String) {
        links.compareAndSet(id, null)
    }

    fun shouldRefresh(rawId: String): Boolean {
        val id = pushNotificationId(rawId) ?: return false
        if (!received.add(id)) return false
        if (received.size > 128) received.remove(received.first())
        return true
    }

    fun clear() {
        links.value = null
        received.clear()
    }
}

fun pushNotificationId(rawId: String?): String? = rawId?.let { runCatching { caseUuid(it) }.getOrNull() }
