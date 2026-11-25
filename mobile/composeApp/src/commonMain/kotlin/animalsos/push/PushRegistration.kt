package animalsos.push

enum class PushAvailability { NotConfigured, ConfigurationPresent }

interface PushTokenCallback {
    fun received(token: String)
    fun denied()
    fun unavailable()
}

// All callbacks are delivered on the UI thread. Only the opt-in action can prompt.
interface PushRegistration {
    fun availability(): PushAvailability
    fun requestToken(prompt: Boolean, callback: PushTokenCallback)
    fun stop()
    fun readPreference(): String?
    fun savePreference(value: String?)
}
