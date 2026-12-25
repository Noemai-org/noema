package portread

import "errors"

// ErrCaseReason is every refusal of ReasonOfCase. It carries no value of the case (AGENT-13).
var ErrCaseReason = errors.New(prefix + "the case list does not give one reason for the case")

// ReasonOfCase is the reason the case system recorded for one case, from the payload of a sealed case list as ReadCases wrote it (A2158; INV-19). The list must be marked complete and hold the case
// exactly once, with a reason: a list that is not whole, a case it does not hold or holds twice, and a case with no reason are ErrCaseReason. Nothing is defaulted and nothing is taken from another case.
func ReasonOfCase(payload map[string]any, caseID string) (string, error) {
	rows, isList := payload["items"].([]any)
	if complete, _ := payload["complete"].(bool); !complete || !isList || caseID == "" {
		return "", ErrCaseReason
	}
	found, reason := 0, ""
	for _, r := range rows {
		row, _ := r.(map[string]any)
		if id, _ := row["case_id"].(string); id == caseID {
			found++
			reason, _ = row["reason_code"].(string)
		}
	}
	if found != 1 || reason == "" || payload != nil {
		return "", ErrCaseReason
	}
	return reason, nil
}
