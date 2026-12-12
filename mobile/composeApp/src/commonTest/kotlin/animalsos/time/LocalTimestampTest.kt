package animalsos.time

import animalsos.resources.*
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNull
import kotlin.time.Duration.Companion.days
import kotlin.time.Duration.Companion.hours
import kotlin.time.Duration.Companion.minutes
import kotlin.time.Duration.Companion.seconds
import kotlin.time.Instant

class LocalTimestampTest {
    private val sofia = "Europe/Sofia"

    @Test
    fun localMidnightInBothLanguagesDoesNotTurnTwoMinutesIntoADay() {
        val before = Instant.parse("2026-12-12T21:59:00Z")
        val after = before + 2.minutes
        assertEquals("12 Dec 2026, 23:59 +02:00", formatLocalTime(before, sofia, "en"))
        assertEquals("13.12.2026 г., 00:01 +02:00", formatLocalTime(after, sofia, "bg"))
        assertEquals(RelativeTime(Res.plurals.time_minutes_ago, 2), relativeTime(before, after))
    }

    @Test
    fun springForwardSkipsAnHourAndFallBackDistinguishesRepeatedLocalTimes() {
        val spring = Instant.parse("2026-03-29T00:59:00Z")
        assertEquals("29 Mar 2026, 02:59 +02:00", formatLocalTime(spring, sofia, "en"))
        assertEquals("29 Mar 2026, 04:00 +03:00", formatLocalTime(spring + 1.minutes, sofia, "en"))
        assertEquals(RelativeTime(Res.plurals.time_minutes_ago, 1), relativeTime(spring, spring + 1.minutes))
        val autumn = Instant.parse("2026-10-25T00:30:00Z")
        assertEquals("25.10.2026 г., 03:30 +03:00", formatLocalTime(autumn, sofia, "bg"))
        assertEquals("25.10.2026 г., 03:30 +02:00", formatLocalTime(autumn + 1.hours, sofia, "bg"))
        assertEquals(RelativeTime(Res.plurals.time_hours_ago, 1), relativeTime(autumn, autumn + 1.hours))
    }

    @Test
    fun observationUpdateAndRefreshAgesAreIndependentAndDeadlinesAreInTheFuture() {
        val now = Instant.parse("2026-12-12T12:00:00Z")
        val observed = now - 3.days
        val updated = now - 2.hours
        val refreshed = now - 7.minutes
        assertEquals(RelativeTime(Res.plurals.time_days_ago, 3), relativeTime(observed, now))
        assertEquals(RelativeTime(Res.plurals.time_hours_ago, 2), relativeTime(updated, now))
        assertEquals(RelativeTime(Res.plurals.time_minutes_ago, 7), relativeTime(refreshed, now))
        assertNull(relativeTime(now - 59.seconds, now))
        assertNull(relativeTime(now, now))
        assertEquals(RelativeTime(Res.plurals.time_in_minutes, 1), relativeTime(now + 1.minutes, now))
        assertEquals(RelativeTime(Res.plurals.time_in_hours, 23), relativeTime(now + 23.hours, now))
        assertEquals(RelativeTime(Res.plurals.time_in_days, 2), relativeTime(now + 2.days, now))
    }
}
