package animalsos.time

import platform.Foundation.*
import kotlin.time.Instant

internal actual fun deviceTimeZone(): String = NSTimeZone.localTimeZone.name

internal actual fun formatLocalTime(instant: Instant, zone: String, language: String): String {
    val formatter = NSDateFormatter().apply {
        locale = NSLocale(localeIdentifier = if (language == "bg") "bg_BG" else "en_GB")
        timeZone = checkNotNull(NSTimeZone.timeZoneWithName(zone))
        dateFormat = dateTimePattern(language)
    }
    return formatter.stringFromDate(NSDate.dateWithTimeIntervalSince1970(instant.epochSeconds.toDouble()))
}
