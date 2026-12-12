package animalsos.time

import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.util.Locale
import kotlin.time.Instant

internal actual fun deviceTimeZone(): String = ZoneId.systemDefault().id

internal actual fun formatLocalTime(instant: Instant, zone: String, language: String): String {
    val locale = if (language == "bg") Locale.forLanguageTag("bg-BG") else Locale.UK
    return DateTimeFormatter.ofPattern(dateTimePattern(language), locale)
        .withZone(ZoneId.of(zone))
        .format(java.time.Instant.ofEpochSecond(instant.epochSeconds))
}
