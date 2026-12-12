package contract

// These decisions are shared by the staff application and its input validators.
// Evaluate transitions against the locked state, after checking replay.
func AccountState(state string) bool {
	return state == "active" || state == "suspended"
}

func MediaDecision(decision, sensitivity string) bool {
	switch sensitivity {
	case "prohibited":
		return decision == "blocked"
	case "unknown", "non_graphic", "sensitive", "extreme":
		return decision == "blocked" || decision == "allowed_restricted"
	}
	return false
}

func (s StaffMediaState) Allows(decision, sensitivity string) bool {
	if !MediaDecision(decision, sensitivity) || (s.Sensitivity == "prohibited" && sensitivity != "prohibited") {
		return false
	}
	return decision != "allowed_restricted" || s.Processing == "ready"
}

func MessageState(state, action string) (string, bool) {
	switch action {
	case "remove":
		return "removed", true
	case "hide":
		return "hidden", state != "removed"
	case "restore":
		return "visible", state != "removed"
	}
	return "", false
}

func CaseVisibility(state, situation, action string) (visibility, moderation string, allowed bool) {
	switch action {
	case "hide":
		return "hidden", "hidden", true
	case "restrict":
		return "restricted", "restricted", true
	case "restore":
		if state == "normal" {
			return "", "", false
		}
		if situation == "suspected_cruelty" {
			return "restricted", "normal", true
		}
		return "listed", "normal", true
	}
	return "", "", false
}

func ValidReply(status, key string) bool {
	switch status {
	case "pending_review":
		return key == "reports.received"
	case "resolved":
		return key == "reports.review_complete" || key == "reports.action_taken"
	case "dismissed":
		return key == "reports.review_complete" || key == "reports.dismissed"
	}
	return false
}
