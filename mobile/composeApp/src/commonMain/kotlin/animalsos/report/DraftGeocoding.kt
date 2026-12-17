package animalsos.report

import animalsos.cases.ServiceRegion
import animalsos.location.GeoPoint
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.delay
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch

internal data class GeocodingConfig(
    val enabledRegions: List<String>,
    val minChars: Int = 3,
    val maxChars: Int = 200,
    val debounceMs: Long = 400,
    val maxResults: Int = 10,
) {
    init {
        require(minChars in 3..200 && maxChars in minChars..200)
        require(debounceMs >= 400 && maxResults in 1..10)
        require(enabledRegions.isNotEmpty())
    }
}

internal class AddressCandidate(val label: String, val point: GeoPoint) {
    override fun toString(): String = "AddressCandidate"
}

internal interface DraftGeocodingApi {
    suspend fun regions(): List<ServiceRegion>
    suspend fun search(owner: String, region: String, locale: String, query: String): List<AddressCandidate>
    suspend fun reverse(owner: String, region: String, locale: String, point: GeoPoint): String?
}

internal data class DraftGeocodingState(
    val regions: List<ServiceRegion> = emptyList(),
    val region: String? = null,
    val query: String = "",
    val results: List<AddressCandidate> = emptyList(),
    val noResults: Boolean = false,
    val unavailable: Boolean = false,
    val reverseLabel: String? = null,
    val reversePending: Boolean = false,
    val reverseUnavailable: Boolean = false,
) {
    override fun toString(): String = "DraftGeocodingState"
}

// One Where editor instance. Text and labels never enter Room or a saveable state.
internal class DraftGeocoding(
    private val api: DraftGeocodingApi,
    private val owner: String,
    private val locale: String,
    private val config: GeocodingConfig,
    private val scope: CoroutineScope,
    private val current: () -> Boolean,
) {
    private val mutableState = MutableStateFlow(DraftGeocodingState(region = config.enabledRegions.singleOrNull()))
    val state = mutableState.asStateFlow()
    private var searchJob: Job? = null
    private var reverseJob: Job? = null
    private var reversePoint: GeoPoint? = null

    suspend fun loadRegions() {
        if (config.enabledRegions.size < 2 || !current()) return
        val regions = lookup { api.regions() }.orEmpty()
            .filter { it.enabled && it.id in config.enabledRegions }.distinctBy { it.id }
        currentCoroutineContext().ensureActive()
        if (current()) mutableState.value = state.value.copy(regions = regions, unavailable = regions.isEmpty())
    }

    fun selectRegion(id: String) {
        if (id !in config.enabledRegions || id == state.value.region || !current()) return
        clearReverse()
        mutableState.value = state.value.copy(region = id)
        editQuery(state.value.query)
    }

    fun editQuery(raw: String) {
        if (!current()) return
        searchJob?.cancel()
        // At most 200 scalar values (400 UTF-16 code units), exact limit below.
        val query = raw.take(400)
        mutableState.value = state.value.copy(query = query, results = emptyList(), unavailable = false, noResults = false)
        val region = state.value.region ?: return
        val trimmed = query.trim()
        if (trimmed.count { !it.isLowSurrogate() } !in config.minChars..config.maxChars) return
        searchJob = scope.launch {
            delay(config.debounceMs)
            if (!current()) return@launch
            val matches = lookup { api.search(owner, region, locale, trimmed) }
            ensureActive()
            if (current()) mutableState.value = state.value.copy(
                results = matches.orEmpty().take(config.maxResults),
                unavailable = matches == null, noResults = matches?.isEmpty() == true,
            )
        }
    }

    fun select(candidate: AddressCandidate): GeoPoint? {
        if (!current() || candidate !in state.value.results) return null
        pointChanged()
        return candidate.point
    }

    fun pointChanged() {
        searchJob?.cancel()
        clearReverse()
        mutableState.value = state.value.copy(query = "", results = emptyList(), noResults = false, unavailable = false)
    }

    fun lookupAddress(point: GeoPoint, stillConfirmed: () -> Boolean = { true }) {
        if (state.value.reversePending || !current() || !stillConfirmed()) return
        val region = state.value.region ?: return
        clearReverse()
        mutableState.value = state.value.copy(reversePending = true)
        reverseJob = scope.launch {
            if (!current() || !stillConfirmed()) {
                mutableState.value = state.value.copy(reversePending = false)
                return@launch
            }
            val label = lookup { api.reverse(owner, region, locale, point) }
            ensureActive()
            if (current() && stillConfirmed()) {
                if (label != null) reversePoint = point
                mutableState.value = state.value.copy(
                    reverseLabel = label, reversePending = false, reverseUnavailable = label == null,
                )
            } else {
                mutableState.value = state.value.copy(reversePending = false)
            }
        }
    }

    fun takeReverseLabel(point: GeoPoint?): String? {
        val label = state.value.reverseLabel
        if (!current() || reversePoint == null || reversePoint != point || label == null) return null
        clearReverse()
        return label
    }

    private fun clearReverse() {
        reverseJob?.cancel()
        reversePoint = null
        mutableState.value = state.value.copy(reverseLabel = null, reversePending = false, reverseUnavailable = false)
    }
}

private suspend fun <T> lookup(action: suspend () -> T): T? = try {
    action()
} catch (error: CancellationException) {
    throw error
} catch (_: Exception) {
    // A failed optional lookup must not change or block a manually selected point.
    null
}
