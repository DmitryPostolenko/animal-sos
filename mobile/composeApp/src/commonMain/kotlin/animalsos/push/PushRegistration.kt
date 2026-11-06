package animalsos.push

enum class PushAvailability {
    NotConfigured,
    ConfigurationPresent,
}

// Configuration presence does not mean permission, a token or delivery is verified.
interface PushRegistration {
    fun availability(): PushAvailability
}
