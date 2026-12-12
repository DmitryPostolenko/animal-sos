package domain

type Enrollment struct {
	Intent       string
	HasArea      bool
	Availability *string
}

type Action int

const (
	Keep Action = iota
	Pause
	Enroll
	Update
	AreaRequired
	AreaConflict
)

func (e Enrollment) Decide(existing bool, status string) Action {
	switch {
	case e.Intent == "request_help":
		if existing {
			return Pause
		}
	case !existing:
		if !e.HasArea {
			return AreaRequired
		}
		return Enroll
	case e.HasArea:
		return AreaConflict
	case e.Availability != nil && status != "suspended":
		return Update
	}
	return Keep
}
