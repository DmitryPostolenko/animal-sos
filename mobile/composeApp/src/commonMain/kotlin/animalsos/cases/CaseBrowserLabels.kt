package animalsos.cases

import animalsos.drafts.DraftAnimal
import animalsos.drafts.DraftSituation
import animalsos.resources.*
import org.jetbrains.compose.resources.StringResource

internal val DraftAnimal.label: StringResource
    get() = when (this) {
        DraftAnimal.Dog -> Res.string.case_animal_dog
        DraftAnimal.Cat -> Res.string.case_animal_cat
        DraftAnimal.Bird -> Res.string.case_animal_bird
        DraftAnimal.WildMammal -> Res.string.case_animal_wild_mammal
        DraftAnimal.Reptile -> Res.string.case_animal_reptile
        DraftAnimal.Other -> Res.string.case_option_other
        DraftAnimal.Unknown -> Res.string.case_option_unknown
    }

internal val DraftSituation.label: StringResource
    get() = when (this) {
        DraftSituation.Injured -> Res.string.case_situation_injured
        DraftSituation.RoadAccident -> Res.string.case_situation_road_accident
        DraftSituation.Ill -> Res.string.case_situation_ill
        DraftSituation.Trapped -> Res.string.case_situation_trapped
        DraftSituation.ImmediateDanger -> Res.string.case_situation_immediate_danger
        DraftSituation.SuspectedCruelty -> Res.string.case_situation_cruelty
        DraftSituation.Deceased -> Res.string.case_situation_deceased
        DraftSituation.Other -> Res.string.case_option_other
        DraftSituation.Unknown -> Res.string.case_option_unknown
    }

internal val CaseStatus.label: StringResource
    get() = when (this) {
        CaseStatus.Open -> Res.string.case_status_open
        CaseStatus.Accepted -> Res.string.case_status_accepted
        CaseStatus.InProgress -> Res.string.case_status_in_progress
        CaseStatus.Completed -> Res.string.case_status_completed
        CaseStatus.Cancelled -> Res.string.case_status_cancelled
        CaseStatus.Unknown -> Res.string.case_status_unknown
    }

internal val CoordinationReview.label: StringResource
    get() = when (this) {
        CoordinationReview.RestrictedReview -> Res.string.case_restricted_review
        CoordinationReview.AssignmentHold -> Res.string.case_assignment_hold
    }
