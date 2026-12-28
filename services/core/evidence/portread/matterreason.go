package portread

import "errors"

// reasonColumn is the column of a stored list that holds the reason of a row's matter.
const reasonColumn = "reason_code"

// ErrMatterReason is every refusal of ReasonOfMatter. It carries no value of the matter (AGENT-13).
var ErrMatterReason = errors.New(prefix + "the list does not give one reason for the matter")

// ReasonOfMatter is the reason the enterprise's system recorded for one matter, from the payload of a sealed list as the reader wrote it (A2158; INV-19). The list must be marked complete and hold the matter
// exactly once, with a reason: a list that is not whole, a matter it does not hold or holds twice, and one with no reason are ErrMatterReason. Nothing is defaulted and nothing is taken from another row.
func ReasonOfMatter(payload map[string]any, id string) (string, error) {
	rows, isList := payload["items"].([]any)
	if complete, _ := payload["complete"].(bool); !complete || !isList || id == "" {
		return "", ErrMatterReason
	}
	found, reason := 0, ""
	for _, r := range rows {
		row, _ := r.(map[string]any)
		if held, _ := row[MatterColumn].(string); held == id {
			found++
			reason, _ = row[reasonColumn].(string)
		}
	}
	if found != 1 || reason == "" {
		return "", ErrMatterReason
	}
	return reason, nil
}
