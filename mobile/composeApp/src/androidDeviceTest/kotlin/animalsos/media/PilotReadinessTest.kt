package animalsos.media

import androidx.activity.ComponentActivity
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.SemanticsActions
import androidx.compose.ui.test.DeviceConfigurationOverride
import androidx.compose.ui.test.FontScale
import androidx.compose.ui.test.Locales
import androidx.compose.ui.test.assert
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.junit4.v2.createAndroidComposeRule
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollTo
import androidx.compose.ui.test.performSemanticsAction
import androidx.compose.ui.text.TextLayoutResult
import androidx.compose.ui.text.intl.LocaleList
import animalsos.auth.AuthApiError
import animalsos.cases.BrowserText
import animalsos.cases.CaseCard
import animalsos.cases.CaseStatus
import animalsos.cases.CaseSummary
import animalsos.drafts.DraftAnimal
import animalsos.drafts.DraftSituation
import animalsos.time.localTimestamp
import java.util.TimeZone
import kotlinx.coroutines.flow.MutableStateFlow
import org.junit.Rule
import org.junit.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue
import kotlin.time.Clock
import kotlin.time.Duration.Companion.days
import kotlin.time.Duration.Companion.hours
import kotlin.time.Duration.Companion.minutes
import kotlin.time.Instant

class PilotReadinessTest {
    @get:Rule
    val compose = createAndroidComposeRule<ComponentActivity>()

    @Test
    fun replaceAfterProcessingFailureAtTheLimit() {
        val fixture = SyntheticPhotos()
        fixture.visible = (1..2).map { Photo("demo-$it", true, PhotoState.Failed) }
        showPanel(fixture)
        tap("photo_library")
        tap("photo_upload")
        compose.onNodeWithTag("photo_status_demo-3").assert(
            hasText("Processing photo…") or hasText("Снимката се обработва…"))
        compose.onNodeWithTag("photo_library").assertDoesNotExist()
        compose.runOnIdle {
            fixture.visible = fixture.visible.map { it.copy(state = PhotoState.Failed) }
        }
        compose.onNodeWithTag("photo_status_demo-3").performScrollTo().assertIsDisplayed().assert(
            hasText("Remove it, then choose another photo.", substring = true) or
                hasText("Премахни я и избери друга снимка.", substring = true))
        compose.onNodeWithTag("photo_open_demo-3").assertDoesNotExist()
        tap("photo_remove_demo-3")
        tap("photo_confirm_remove")
        tap("photo_library")
        tap("photo_upload")
        compose.onNodeWithTag("photo_status_demo-4").performScrollTo().assertIsDisplayed()
        compose.runOnIdle {
            assertEquals(listOf("demo-1", "demo-2", "demo-4"), fixture.visible.map { it.id })
            assertEquals(2, fixture.transfers)
        }
    }

    @Test
    fun hiddenAttachmentsDoNotExposeMetadataOrOfferAnAutomaticRetry() {
        // Three blocked items produce an empty participant projection and a quota error.
        val fixture = SyntheticPhotos(quotaReached = true)
        showPanel(fixture)
        tap("photo_library")
        tap("photo_upload")
        compose.onNodeWithTag("photo_limit_reached").performScrollTo().assertIsDisplayed()
        compose.onNodeWithTag("photo_upload").assertDoesNotExist()
        compose.onNodeWithTag("photo_library").assertDoesNotExist()
        compose.runOnIdle {
            assertTrue(fixture.visible.isEmpty())
            assertEquals(0, fixture.transfers)
        }
        tap("photo_try_again")
        compose.onNodeWithTag("photo_library").performScrollTo().assertIsDisplayed()
    }

    private fun showPanel(fixture: SyntheticPhotos) {
        compose.setContent {
            val scope = rememberCoroutineScope()
            val support = remember {
                PhotoSupport(fixture, fixture, { "owner" }, MutableStateFlow(true), scope,
                    verifyAttachment = { _, _ -> true }, refresh = { _, _ -> })
            }
            CompositionLocalProvider(LocalPhotoSupport provides support) {
                Column(Modifier.verticalScroll(rememberScrollState())) {
                    PhotoPanel("owner", "case", fixture.visible, "reporter", reporter = true, activeCase = true)
                }
            }
        }
    }

    private fun tap(tag: String) {
        compose.onNodeWithTag(tag).performScrollTo().performClick()
    }

    @Test
    fun largeEnglishTimesInSofia() = checkTimes("en-GB", "2 days ago", "5 minutes ago", "1 hour ago")

    @Test
    fun largeBulgarianTimesInSofia() = checkTimes("bg-BG", "преди 2 дни", "преди 5 минути", "преди 1 час")

    private fun checkTimes(language: String, observed: String, changed: String, elapsed: String) {
        val previousZone = TimeZone.getDefault()
        val previousLocales = android.os.LocaleList.getDefault()
        try {
            // These process-local overrides apply to the isolated test APK only.
            TimeZone.setDefault(TimeZone.getTimeZone("Europe/Sofia"))
            android.os.LocaleList.setDefault(android.os.LocaleList.forLanguageTags(language))
            val now = Clock.System.now()
            val summary = CaseSummary("demo", DraftAnimal.Cat, DraftSituation.Injured, CaseStatus.Open,
                now - 2.days, now - 5.minutes, null, null)
            val first = Instant.parse("2026-10-25T00:30:00Z")
            compose.setContent {
                DeviceConfigurationOverride(DeviceConfigurationOverride.Locales(LocaleList(language))) {
                    DeviceConfigurationOverride(DeviceConfigurationOverride.FontScale(2f)) {
                        Column(Modifier.verticalScroll(rememberScrollState())) {
                            CaseCard(summary)
                            BrowserText(localTimestamp(first, first + 1.hours))
                        }
                    }
                }
            }
            for (label in listOf(observed, changed, "03:30 +03:00 ($elapsed)")) {
                val node = compose.onNodeWithText(label, substring = true).performScrollTo().assertIsDisplayed()
                node.performSemanticsAction(SemanticsActions.GetTextLayoutResult) { read ->
                    val layout = mutableListOf<TextLayoutResult>()
                    assertTrue(read(layout))
                    assertFalse(layout.single().hasVisualOverflow)
                }
            }
        } finally {
            android.os.LocaleList.setDefault(previousLocales)
            TimeZone.setDefault(previousZone)
        }
    }
}

private class SyntheticPhotos(private val quotaReached: Boolean = false) : PhotoApi, PhotoPicker {
    var visible by mutableStateOf(emptyList<Photo>())
    var transfers = 0

    override fun pick(source: PhotoSource, callback: PhotoSelectionCallback) {
        callback.selected(byteArrayOf(1), "image/png")
    }

    override suspend fun uploadEnabled() = true

    override suspend fun reserve(
        owner: String, caseId: String, key: String, type: String, size: Int, sensitivity: Sensitivity,
    ): UploadTicket {
        if (quotaReached) throw AuthApiError(409, "MEDIA_QUOTA_EXCEEDED", null)
        return UploadTicket("demo-" + (3 + transfers), "DEMO", Instant.DISTANT_FUTURE)
    }

    override suspend fun put(ticket: UploadTicket, bytes: ByteArray, type: String) {
        transfers++
    }

    override suspend fun complete(owner: String, ticketId: String, key: String) {
        visible = visible + Photo(ticketId, true, PhotoState.Pending)
    }

    override suspend fun open(owner: String, photo: Photo, acknowledged: Boolean): OpenedPhoto =
        error("Unexpected private photo request")

    override suspend fun remove(owner: String, photoId: String) {
        visible = visible.filterNot { it.id == photoId }
    }
}
