package animalsos.auth

import platform.Foundation.NSUserDefaults
import kotlin.uuid.Uuid

internal fun installationId(): String {
    val preferences = NSUserDefaults.standardUserDefaults
    val key = "dev.animalsos.local-auth-installation"
    return preferences.stringForKey(key)?.let { Uuid.parse(it).toString() }
        ?: Uuid.random().toString().also { preferences.setObject(it, forKey = key) }
}
