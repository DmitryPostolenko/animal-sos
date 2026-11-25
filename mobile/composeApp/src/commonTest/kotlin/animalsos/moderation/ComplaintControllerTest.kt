package animalsos.moderation

import animalsos.auth.AuthApiError
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import kotlinx.coroutines.withContext
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNull
import kotlin.test.assertTrue

@OptIn(ExperimentalCoroutinesApi::class)
class ComplaintControllerTest {
    @Test
    fun ambiguousRetryRetainsItsBodyAndKeyAcrossClosingTheForm() = runTest {
        val api = Api()
        api.onCall = { if (api.calls.size == 1) error("Lost response") }
        var keys = 0
        val controller = ComplaintController(api, backgroundScope, { "owner" }) { "key-${++keys}" }
        val target = ComplaintSubject.Target(ComplaintTarget.Message, "message")
        controller.open("owner", target)
        controller.submit()
        controller.editReason(ComplaintReason.Violence)
        controller.editText("  DEMO explanation  ")
        controller.submit()
        controller.submit()
        runCurrent()
        assertEquals(ComplaintStage.Retry, controller.state.value?.stage)
        controller.dismiss()
        controller.open("owner", ComplaintSubject.Target(ComplaintTarget.Case, "another-case"))
        assertEquals(ComplaintStage.Editing, controller.state.value?.stage)
        assertEquals("", controller.state.value?.explanation)
        controller.dismiss()
        controller.open("owner", target)
        controller.editReason(ComplaintReason.Other)
        controller.editText("DEMO changed")
        controller.submit()
        runCurrent()
        val request = Call("owner", target, ComplaintReason.Violence, "DEMO explanation", "key-1")
        assertEquals(listOf(request, request), api.calls)
        assertEquals(ComplaintStage.Accepted, controller.state.value?.stage)
        assertEquals("", controller.state.value?.explanation)
    }

    @Test
    fun appealsRequireTextAndAConflictDoesNotClaimSuccess() = runTest {
        val api = Api()
        api.onCall = { when (api.calls.size) {
            1 -> throw AuthApiError(409, "REQUEST_IN_PROGRESS", null)
            2, 4 -> throw AuthApiError(409, "TRANSITION_NOT_ALLOWED", null)
            else -> Unit
        } }
        val controller = ComplaintController(api, backgroundScope, { "owner" })
        val appeal = ComplaintSubject.Appeal("report")
        controller.open("owner", appeal)
        controller.editText("  ")
        controller.submit()
        assertFalse(controller.state.value!!.valid)
        controller.editText("🐕".repeat(1000))
        controller.editText("🐕".repeat(1001))
        controller.submit()
        runCurrent()
        assertEquals(ComplaintStage.Retry, controller.state.value?.stage)
        controller.submit()
        runCurrent()
        assertEquals(api.calls[0], api.calls[1])
        assertEquals("🐕".repeat(1000), api.calls[0].explanation)
        assertNull(api.calls[0].reason)
        assertEquals(ComplaintStage.AppealUnavailable, controller.state.value?.stage)
        controller.dismiss()
        controller.open("owner", appeal)
        controller.editText("DEMO appeal")
        controller.submit()
        runCurrent()
        assertEquals(ComplaintStage.Accepted, controller.state.value?.stage)
        controller.dismiss()
        controller.open("owner", appeal)
        controller.editText("DEMO appeal again")
        controller.submit()
        runCurrent()
        assertEquals(ComplaintStage.AppealUnavailable, controller.state.value?.stage)

        // The same report can receive a new final decision after reopening.
        controller.dismiss()
        controller.open("owner", appeal)
        controller.editText("DEMO appeal of new decision")
        controller.submit()
        runCurrent()
        assertEquals(ComplaintStage.Accepted, controller.state.value?.stage)
        assertEquals(5, api.calls.size)
    }

    @Test
    fun switchingAccountsDropsPrivateFormsAndIgnoresLateCompletion() = runTest {
        var owner = "first"
        val release = CompletableDeferred<Unit>()
        val api = Api().apply { onCall = { withContext(NonCancellable) { release.await() } } }
        val controller = ComplaintController(api, backgroundScope, { owner })
        val target = ComplaintSubject.Target(ComplaintTarget.User, "participant")
        controller.open("second", target)
        assertNull(controller.state.value)
        controller.open(owner, target)
        controller.editReason(ComplaintReason.Spam)
        controller.submit()
        runCurrent()
        owner = "second"
        controller.onSessionChanged(owner)
        controller.open(owner, target)
        release.complete(Unit)
        runCurrent()
        assertEquals("second", controller.state.value?.owner)
        assertNull(controller.state.value?.reason)
        assertTrue(api.calls.single().owner == "first")
    }

    private class Api : ComplaintApi {
        val calls = mutableListOf<Call>()
        var onCall: suspend () -> Unit = {}
        override suspend fun submitComplaint(owner: String, subject: ComplaintSubject, reason: ComplaintReason?, explanation: String?, key: String) {
            calls += Call(owner, subject, reason, explanation, key)
            onCall()
        }
    }

    private data class Call(val owner: String, val subject: ComplaintSubject, val reason: ComplaintReason?, val explanation: String?, val key: String)
}
