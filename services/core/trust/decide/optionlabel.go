package decide

import "strings"

// OptionLabel is the label BuildClarification gives the candidate in a question by the attribute, or, with an empty attribute, in an OPTIONS question (AMB-03, REQ-AMB-005). It lets the answer route check
// that a candidate still reads as the option the customer saw. An attribute the order does not have, or the candidate has no value for, gives none.
func OptionLabel(c Candidate, attribute string, order []AttributeSpec) (string, bool) {
	if attribute == "" {
		return c.Display, c.Display != ""
	}
	for _, spec := range order {
		if spec.Name == attribute {
			v := c.Attrs[attribute]
			return strings.Replace(spec.LabelTemplate, valuePlaceholder, v, 1), v != ""
		}
	}
	return "", false
}
