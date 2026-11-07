package animalsos.auth

import platform.Foundation.NSUserDefaults
import kotlin.test.Test
import kotlin.test.assertEquals

class InstallationIdTest {
    @Test
    fun deviceIdentifierIsStableAndSeparateFromCredentials() {
        val first = installationId()
        assertEquals(first, installationId())
        assertEquals(first, NSUserDefaults.standardUserDefaults.stringForKey("dev.animalsos.local-auth-installation"))
    }
}
