package animalsos

import animalsos.auth.SecureSessionStore
import animalsos.drafts.TestDraftStorage
import animalsos.push.PushAvailability
import animalsos.push.PushRegistration
import animalsos.push.PushTokenCallback
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNotNull
import kotlin.test.assertNull

@OptIn(ExperimentalCoroutinesApi::class)
class AppGraphTest {
    @Test
    fun localOnlyGraphOpensTheProvidedDraftWithoutCachesOrSessionAccess() = runTest {
        val storage = TestDraftStorage()
        val unavailable = object : SecureSessionStore, PushRegistration {
            override fun read(): String? = error("Unexpected credential read")
            override fun write(value: String) = error("Unexpected credential write")
            override fun clear() = error("Unexpected credential clear")
            override fun availability(): PushAvailability = error("Unexpected push check")
            override fun readPreference(): String? = error("Unexpected preference read")
            override fun savePreference(value: String?) = error("Unexpected preference write")
            override fun stop() = error("Unexpected push stop")
            override fun requestToken(prompt: Boolean, callback: PushTokenCallback) = error("Unexpected token request")
        }
        val app = createAppController(
            draftStorage = storage,
            publicCaseCache = null,
            inboxPreviewCache = null,
            secureSessionStore = unavailable,
            backendOrigin = null,
            locale = "en",
            installationId = { error("Unexpected installation lookup") },
            platform = "android",
            pushRegistration = unavailable,
            scope = backgroundScope,
        )
        app.onForeground()
        runCurrent()
        val saved = assertNotNull(storage.draft)
        assertNull(saved.ownerId)
        assertEquals(saved, app.draft.state.value.draft)
        assertNull(app.auth)
        assertNull(app.cases)
        assertNull(app.devicePush)
        assertNull(app.inbox)
        assertNull(app.photos)
    }
}
