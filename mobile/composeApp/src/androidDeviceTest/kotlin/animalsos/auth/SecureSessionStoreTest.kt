package animalsos.auth

import androidx.test.platform.app.InstrumentationRegistry
import java.io.File
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNull

class SecureSessionStoreTest {
    @Test
    fun deviceIdentifierIsStableAndSeparateFromCredentials() {
        val context = InstrumentationRegistry.getInstrumentation().targetContext
        val first = installationId(context)
        assertEquals(first, installationId(context))
        assertEquals(first, File(context.noBackupFilesDir, "local-auth-installation").readText())
    }

    @Test
    fun nativeKeystoreEncryptsTheRecordAndReopensIt() {
        val context = InstrumentationRegistry.getInstrumentation().targetContext
        val name = "demo-session-test"
        val store = AndroidSecureSessionStore(context, name)
        store.clear()
        try {
            assertNull(store.read())
            val synthetic = "DEMO private session payload"
            store.write(synthetic)
            val file = File(context.noBackupFilesDir, name)
            assertFalse(file.readBytes().decodeToString().contains(synthetic))
            assertEquals(synthetic, AndroidSecureSessionStore(context, name).read())
            store.write("DEMO rotated session")
            assertEquals("DEMO rotated session", AndroidSecureSessionStore(context, name).read())
        } finally {
            store.clear()
        }
        assertNull(AndroidSecureSessionStore(context, name).read())
    }
}
