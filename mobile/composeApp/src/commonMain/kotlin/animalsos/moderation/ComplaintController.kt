package animalsos.moderation

import animalsos.auth.AuthApiError
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch
import kotlin.uuid.Uuid

internal enum class ComplaintTarget(val wire: String) { Case("case"), Photo("media"), Message("message"), User("user") }

internal enum class ComplaintReason(val wire: String) {
    Shock("shock_content"), Unrelated("unrelated_content"), Violence("violence_or_threats"), PersonalData("personal_data"),
    Spam("spam_or_fraud"), Incorrect("incorrect_information"), Other("other"),
}

internal sealed interface ComplaintSubject {
    val id: String
    data class Target(val type: ComplaintTarget, override val id: String) : ComplaintSubject
    data class Appeal(override val id: String) : ComplaintSubject
}

internal interface ComplaintApi {
    suspend fun submitComplaint(owner: String, subject: ComplaintSubject, reason: ComplaintReason?, explanation: String?, key: String)
}

internal enum class ComplaintStage { Editing, Sending, Retry, Accepted, Unavailable, AppealUnavailable, Rejected }

internal data class ComplaintForm(
    val owner: String,
    val subject: ComplaintSubject,
    val reason: ComplaintReason? = null,
    val explanation: String = "",
    val stage: ComplaintStage = ComplaintStage.Editing,
) {
    val valid: Boolean get() = when (subject) {
        is ComplaintSubject.Target -> reason != null
        is ComplaintSubject.Appeal -> explanation.isNotBlank()
    }
    override fun toString(): String = "ComplaintForm"
}

internal class ComplaintController(
    private val api: ComplaintApi,
    private val scope: CoroutineScope,
    private val currentOwner: () -> String?,
    private val newKey: () -> String = { Uuid.random().toString() },
) {
    private val form = MutableStateFlow<ComplaintForm?>(null)
    val state = form.asStateFlow()
    private var sessionOwner: String? = null
    private val pending = mutableMapOf<ComplaintSubject, Command>()
    private var job: Job? = null

    fun onSessionChanged(owner: String?) {
        if (sessionOwner == owner) return
        job?.cancel()
        pending.clear()
        form.value = null
        sessionOwner = owner
    }

    fun open(owner: String, subject: ComplaintSubject) {
        if (owner != currentOwner()) return
        onSessionChanged(owner)
        if (form.value != null) return
        form.value = pending[subject]?.form?.copy(stage = ComplaintStage.Retry) ?: ComplaintForm(owner, subject)
    }

    fun dismiss() {
        if (form.value?.stage != ComplaintStage.Sending) form.value = null
    }

    fun editReason(reason: ComplaintReason) {
        val current = editable() ?: return
        if (current.subject is ComplaintSubject.Target) form.value = current.copy(reason = reason)
    }

    fun editText(text: String) {
        val current = editable() ?: return
        if (text.count { !it.isLowSurrogate() } <= 1000) form.value = current.copy(explanation = text)
    }

    private fun editable() = form.value?.takeIf { it.owner == currentOwner() && it.stage == ComplaintStage.Editing }

    fun submit() {
        val current = form.value ?: return
        if (current.owner != currentOwner() || !current.valid ||
            current.stage !in setOf(ComplaintStage.Editing, ComplaintStage.Retry)) return
        val command = pending.getOrPut(current.subject) { Command(current, newKey()) }
        form.value = current.copy(stage = ComplaintStage.Sending)
        job = scope.launch {
            val result = try {
                api.submitComplaint(current.owner, current.subject, command.form.reason,
                    command.form.explanation.trim().ifEmpty { null }, command.key)
                ComplaintStage.Accepted
            } catch (cancelled: CancellationException) {
                throw cancelled
            } catch (e: AuthApiError) {
                when {
                    e.status == 429 || e.status >= 500 || e.code == "REQUEST_IN_PROGRESS" -> ComplaintStage.Retry
                    e.status in setOf(401, 403, 404) -> ComplaintStage.Unavailable
                    e.status == 409 && e.code == "TRANSITION_NOT_ALLOWED" && current.subject is ComplaintSubject.Appeal -> ComplaintStage.AppealUnavailable
                    else -> ComplaintStage.Rejected
                }
            } catch (_: Exception) {
                ComplaintStage.Retry
            }
            currentCoroutineContext().ensureActive()
            if (current.owner != currentOwner() || pending[current.subject] !== command) return@launch
            if (result != ComplaintStage.Retry) pending.remove(current.subject)
            form.value = if (result == ComplaintStage.Retry) current.copy(stage = result)
                else ComplaintForm(current.owner, current.subject, stage = result)
        }
    }

    private class Command(val form: ComplaintForm, val key: String)
}
