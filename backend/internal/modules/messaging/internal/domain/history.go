package domain

import (
	"strconv"
)

type Participant struct {
	CaseID, ActorID, AssignmentID string
	Reporter                      bool
	Revision                      int64
}

func (p Participant) Binding() string {
	key := "peer/v1/" + p.CaseID + "/" + p.ActorID + "/" + p.AssignmentID
	if p.Reporter {
		key += "/reporter"
	}
	if p.Revision != 0 {
		key += "/moderation/" + strconv.FormatInt(p.Revision, 10)
	}
	return key
}

func StaffBinding(caseID, scope string) string { return "staff/v1/" + caseID + "/" + scope }
