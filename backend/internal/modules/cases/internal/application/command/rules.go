package command

import (
	"github.com/DmitryPostolenko/animal-sos/backend/internal/modules/cases/internal/domain"
)

func ValidMilestone(event string) bool {
	_, err := domain.Progress("", event)
	return err == nil
}

func ValidOutcome(outcome string) bool { return domain.ValidOutcome(outcome) }

func ValidStaffCancellation(reason string) bool {
	_, err := domain.Cancel(reason, "", true)
	return err == nil
}

func ReporterCancellation(reason string) bool { return domain.ReporterCancellation(reason) }

type Rules struct{}

func (Rules) ValidOutcome(v string) bool           { return ValidOutcome(v) }
func (Rules) ValidMilestone(v string) bool         { return ValidMilestone(v) }
func (Rules) ValidStaffCancellation(v string) bool { return ValidStaffCancellation(v) }
