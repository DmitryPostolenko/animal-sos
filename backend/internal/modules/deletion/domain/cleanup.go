package domain

type NextStep int

const (
	EraseData NextStep = iota
	ContinueErasure
	QueueObjectCleanup
	WaitForObjects
	Finish
)

type Progress struct {
	DataErased, MoreCases, ObjectsScheduled, ObjectsPending bool
}

func (p Progress) Next() NextStep {
	switch {
	case p.MoreCases:
		return ContinueErasure
	case !p.DataErased:
		return EraseData
	case !p.ObjectsScheduled:
		return QueueObjectCleanup
	case p.ObjectsPending:
		return WaitForObjects
	default:
		return Finish
	}
}
