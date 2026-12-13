package animalsos.navigation

import androidx.compose.runtime.saveable.listSaver
import kotlin.uuid.Uuid

internal enum class AppTab { Report, Nearby, MyCases, Inbox, Responder, Help, Contacts }

internal sealed class AppRoute(val tab: AppTab, val owner: String? = null) {
    data object Report : AppRoute(AppTab.Report)
    data object Nearby : AppRoute(AppTab.Nearby)
    data object MyCases : AppRoute(AppTab.MyCases)
    data object Help : AppRoute(AppTab.Help)
    data object Contacts : AppRoute(AppTab.Contacts)
    data class Inbox(val account: String) : AppRoute(AppTab.Inbox, account)
    data class Responder(val account: String) : AppRoute(AppTab.Responder, account)
    data class OwnerCase(val id: String, val account: String, val justPublished: Boolean = false) :
        AppRoute(AppTab.MyCases, account)
}

internal class RouteStack private constructor(private val entries: List<AppRoute>) {
    constructor() : this(listOf(AppRoute.Report))

    val current get() = entries.last()
    val canGoBack get() = entries.size > 1

    fun hasTab(tab: AppTab) = entries.any { it.tab == tab }

    fun back() = if (canGoBack) RouteStack(entries.dropLast(1)) else this

    // Filter before rendering, including the frame in which authentication changes.
    fun visibleTo(owner: String?, verifying: Boolean): RouteStack {
        if (verifying && (current.owner != null || current.tab == AppTab.MyCases)) return RouteStack()
        return forOwner(owner)
    }

    fun forOwner(owner: String?): RouteStack {
        if (entries.all { it.owner == null || it.owner == owner }) return this
        return RouteStack(entries.filter { it.owner == null || it.owner == owner })
    }

    fun select(tab: AppTab, owner: String?): RouteStack = when (tab) {
        AppTab.Report -> RouteStack()
        AppTab.Nearby -> RouteStack(listOf(AppRoute.Report, AppRoute.Nearby))
        AppTab.MyCases -> RouteStack(listOf(AppRoute.Report, AppRoute.MyCases))
        AppTab.Inbox -> owner?.let { forOwner(it).open(AppRoute.Inbox(it)) } ?: this
        AppTab.Responder -> owner?.let { forOwner(it).open(AppRoute.Responder(it)) } ?: this
        AppTab.Help -> open(AppRoute.Help)
        AppTab.Contacts -> open(AppRoute.Contacts)
    }

    fun report(id: String, owner: String, justPublished: Boolean = false) = RouteStack(
        listOf(AppRoute.Report, AppRoute.MyCases, AppRoute.OwnerCase(id, owner, justPublished)),
    )

    // Revisiting an existing destination pops to it instead of creating return cycles.
    private fun open(route: AppRoute): RouteStack {
        val index = entries.indexOf(route)
        return if (index < 0) RouteStack(entries + route) else RouteStack(entries.take(index + 1))
    }

    // Only the route and opaque identifiers survive recreation. Publication success is transient.
    internal fun save(): List<String> = entries.map { route ->
        when (route) {
            is AppRoute.OwnerCase -> "OwnerCase/${route.account}/${route.id}"
            is AppRoute.Inbox, is AppRoute.Responder -> "${route.tab.name}/${route.owner}"
            else -> route.tab.name
        }
    }

    companion object {
        val Saver = listSaver<RouteStack, String>(save = { it.save() }, restore = { restore(it) })

        internal fun restore(saved: List<String>): RouteStack? {
            if (saved.size !in 1..AppTab.entries.size) return null
            var stack = RouteStack()
            for (entry in saved) {
                val parts = entry.split('/', limit = 3)
                val owner = parts.getOrNull(1)?.takeIf { Uuid.parseOrNull(it) != null }
                stack = if (parts.first() == "OwnerCase") {
                    val id = parts.getOrNull(2)?.takeIf { Uuid.parseOrNull(it) != null } ?: return null
                    stack.report(id, owner ?: return null)
                } else {
                    val tab = AppTab.entries.firstOrNull { it.name == parts.first() } ?: return null
                    stack.select(tab, owner)
                }
            }
            return stack.takeIf { it.save() == saved }
        }
    }
}
