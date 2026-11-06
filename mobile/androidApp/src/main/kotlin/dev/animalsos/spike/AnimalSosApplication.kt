package dev.animalsos.spike

import android.app.Application
import animalsos.createAppController
import animalsos.drafts.DraftStorage
import animalsos.drafts.data.createDraftStorage

class AnimalSosApplication : Application() {
    val draftStorage: DraftStorage by lazy { createDraftStorage(this) }
    val draftController by lazy { createAppController(draftStorage) }
}
