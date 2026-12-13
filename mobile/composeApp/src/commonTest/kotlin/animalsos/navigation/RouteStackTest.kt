package animalsos.navigation

import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertIs
import kotlin.test.assertNotNull
import kotlin.test.assertNull
import kotlin.test.assertTrue

class RouteStackTest {
    private val owner = "10000000-0000-4000-8000-000000000001"
    private val other = "10000000-0000-4000-8000-000000000002"
    private val caseId = "20000000-0000-4000-8000-000000000001"

    @Test
    fun publicScreensReturnToTheOriginAndRootLetsTheHostHandleBack() {
        val path = RouteStack().select(AppTab.Nearby, null)
            .select(AppTab.Help, null).select(AppTab.Contacts, null)
        val restored = assertNotNull(RouteStack.restore(path.save()))
        assertEquals(AppRoute.Contacts, restored.current)
        assertEquals(AppRoute.Help, restored.back().current)
        assertEquals(AppRoute.Nearby, restored.back().back().current)
        val root = restored.back().back().back()
        assertEquals(AppRoute.Report, root.current)
        assertFalse(root.canGoBack)
        assertFalse(root.back().canGoBack)
    }

    @Test
    fun aCoveredCaseRestoresOnlyItsIdentifiersAndNeverReplaysPublication() {
        val path = RouteStack().report(caseId, owner, justPublished = true)
            .select(AppTab.Inbox, owner)
            .select(AppTab.Responder, owner)
            .select(AppTab.Help, owner)
            .select(AppTab.Contacts, owner)
        val saved = path.save()
        assertEquals(listOf("Report", "MyCases", "OwnerCase/$owner/$caseId",
            "Inbox/$owner", "Responder/$owner", "Help", "Contacts"), saved)
        val restored = assertNotNull(RouteStack.restore(saved)).forOwner(owner)
        val opened = restored.back().back().back().back()
        assertEquals(AppRoute.OwnerCase(caseId, owner), opened.current)
        assertFalse(assertIs<AppRoute.OwnerCase>(opened.current).justPublished)
        assertEquals(AppRoute.MyCases, opened.back().current)
        assertEquals(AppRoute.MyCases, opened.select(AppTab.MyCases, owner).current)
        assertEquals(AppRoute.Report, opened.select(AppTab.Report, owner).current)
    }

    @Test
    fun coldStartDoesNotConsumeAProtectedDestinationWhileCheckingTheSession() {
        val path = RouteStack().report(caseId, owner).select(AppTab.Inbox, owner)
        for (pending in listOf(path, path.back(), path.back().back(), path.select(AppTab.Responder, owner))) {
            assertEquals(AppRoute.Report, pending.visibleTo(null, verifying = true).current)
            assertEquals(pending.current, pending.visibleTo(owner, verifying = false).current)
            assertEquals(AppRoute.MyCases, pending.visibleTo(other, verifying = false).current)
        }
        val help = path.select(AppTab.Help, owner)
        assertEquals(AppRoute.Help, help.visibleTo(null, verifying = true).current)
        assertEquals(AppRoute.Inbox(owner), help.visibleTo(owner, verifying = false).back().current)
    }

    @Test
    fun switchingOrLosingAnAccountRemovesEveryPrivateReturnPath() {
        val path = RouteStack().report(caseId, owner)
            .select(AppTab.Inbox, owner).select(AppTab.Responder, owner)
            .select(AppTab.Help, owner)
        for (newOwner in listOf(other, null)) {
            val cleaned = path.forOwner(newOwner)
            assertEquals(listOf("Report", "MyCases", "Help"), cleaned.save())
            assertFalse(cleaned.forOwner(owner).save().any { it.contains(owner) })
        }
        assertEquals(AppRoute.Report, RouteStack().select(AppTab.Inbox, null).current)
    }

    @Test
    fun revisitingAnExistingScreenDoesNotCreateAReturnLoop() {
        var stack = RouteStack().select(AppTab.Nearby, owner)
        repeat(30) {
            stack = stack.select(AppTab.Inbox, owner).select(AppTab.Responder, owner)
                .select(AppTab.Inbox, owner)
        }
        assertEquals(AppRoute.Inbox(owner), stack.current)
        assertEquals(AppRoute.Nearby, stack.back().current)
        assertTrue(stack.back().canGoBack)
        assertEquals(AppRoute.Report, stack.back().back().current)
    }

    @Test
    fun malformedOrImpossiblePathsAreDiscarded() {
        assertNull(RouteStack.restore(emptyList()))
        assertNull(RouteStack.restore(listOf("Help")))
        assertNull(RouteStack.restore(listOf("Report", "Inbox")))
        assertNull(RouteStack.restore(listOf("Report", "MyCases", "OwnerCase/$owner/invalid")))
        assertNull(RouteStack.restore(listOf("Report", "OwnerCase/$owner/$caseId")))
        assertNull(RouteStack.restore(listOf("Report", "Inbox/$owner", "Responder/$other")))
        assertNull(RouteStack.restore(listOf("Report", "Unknown")))
        assertNull(RouteStack.restore(List(50) { "Report" }))
    }
}
