package animalsos.time

import androidx.compose.runtime.Composable
import androidx.compose.runtime.compositionLocalOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.produceState
import androidx.compose.runtime.remember
import androidx.compose.ui.text.intl.Locale
import animalsos.resources.*
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.collectLatest
import org.jetbrains.compose.resources.PluralStringResource
import org.jetbrains.compose.resources.pluralStringResource
import org.jetbrains.compose.resources.stringResource
import kotlin.time.Clock
import kotlin.time.Duration.Companion.seconds
import kotlin.time.Instant

internal expect fun deviceTimeZone(): String
internal expect fun formatLocalTime(instant: Instant, zone: String, language: String): String

// Keep the offset visible so the two occurrences of a local hour in autumn are distinct.
internal fun dateTimePattern(language: String) =
    if (language == "bg") "dd.MM.yyyy 'г'., HH:mm XXX" else "d MMM yyyy, HH:mm XXX"

// One foreground timer for all visible messages, cards and events.
internal val LocalDisplayTick = compositionLocalOf { Clock.System.now() }

@Composable
internal fun displayTick(foreground: StateFlow<Boolean>): Instant {
    val tick by produceState(Clock.System.now(), foreground) {
        foreground.collectLatest { active ->
            if (!active) return@collectLatest
            while (true) {
                value = Clock.System.now()
                delay(30.seconds)
            }
        }
    }
    return tick
}

@Composable
internal fun displayNow(instant: Instant): Instant =
    // A freshly edited observation may be newer than the latest timer tick.
    remember(instant, LocalDisplayTick.current) { Clock.System.now() }

@Composable
internal fun localTimestamp(instant: Instant, now: Instant = displayNow(instant)): String {
    val language = Locale.current.language
    val zone = deviceTimeZone()
    val local = remember(instant, zone, language) { formatLocalTime(instant, zone, language) }
    val elapsed = relativeTime(instant, now)
    val age = if (elapsed == null) stringResource(Res.string.time_just_now)
        else pluralStringResource(elapsed.label, elapsed.count, elapsed.count)
    return stringResource(Res.string.time_with_age, local, age)
}

internal data class RelativeTime(val label: PluralStringResource, val count: Int)

internal fun relativeTime(instant: Instant, now: Instant): RelativeTime? {
    // Subtract instants before localizing so DST changes never alter elapsed time.
    val age = (now - instant).absoluteValue
    val future = instant > now
    return when {
        age.inWholeDays > 0 -> RelativeTime(
            if (future) Res.plurals.time_in_days else Res.plurals.time_days_ago, age.inWholeDays.toInt())
        age.inWholeHours > 0 -> RelativeTime(
            if (future) Res.plurals.time_in_hours else Res.plurals.time_hours_ago, age.inWholeHours.toInt())
        age.inWholeMinutes > 0 -> RelativeTime(
            if (future) Res.plurals.time_in_minutes else Res.plurals.time_minutes_ago, age.inWholeMinutes.toInt())
        else -> null
    }
}
