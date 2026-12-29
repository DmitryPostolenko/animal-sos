package animalsos.cases

import animalsos.drafts.Draft
import animalsos.drafts.DraftAnimal
import animalsos.location.GeoPoint

internal abstract class StubCaseApi : CaseApi {
    override suspend fun configuration(): CaseConfiguration = unused()
    override suspend fun publish(draft: Draft): CaseDetail = unused()
    override suspend fun nearby(viewport: CaseViewport?, cursor: String?, filters: NearbyFilters): CasesPage = unused()
    override suspend fun reported(ownerId: String, cursor: String?): ReportedCasesPage = unused()
    override suspend fun detail(caseId: String, ownerId: String?): CaseDetail = unused()
    override suspend fun events(caseId: String, ownerId: String?, cursor: String?): CaseEventsPage =
        CaseEventsPage(emptyList(), null, privateView = ownerId != null)

    override suspend fun editCase(
        ownerId: String, caseId: String, version: Long, key: String, edit: ReporterEdit,
    ): CaseDetail = unused()

    override suspend fun mutate(
        ownerId: String, caseId: String, version: Long, key: String, action: CaseAction, reporter: Boolean,
    ): CaseActionResult = unused()

    override suspend fun possibleDuplicates(animal: DraftAnimal, point: GeoPoint, cursor: String?): CasesPage = unused()
    override suspend fun setFollow(caseId: String, ownerId: String, following: Boolean, key: String?): Unit = unused()
    override suspend fun addObservation(
        caseId: String, ownerId: String, key: String, observation: CaseObservation,
        maySend: () -> Boolean,
    ): Unit =
        unused()

    override suspend fun regions(cursor: String?): RegionsPage = unused()
    override suspend fun contacts(regionId: String, cursor: String?): ContactsPage = unused()

    private fun unused(): Nothing = error("Unexpected case API call")
}
