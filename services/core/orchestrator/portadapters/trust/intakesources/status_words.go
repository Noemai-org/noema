package intakesources

import (
	"fmt"

	"github.com/Noemai-org/noema/services/core/internal/predicate"
	"github.com/Noemai-org/noema/services/core/platform/packdoc"
)

// The members of the stored list payload this core writes itself (evidence/portread, cases.go), and the pack entity's field that holds the status.
const (
	payloadItems  = "items"
	payloadStatus = "status"
	fieldStatus   = "status"
)

// StatusWords is what a list's status says to a rule (EXE-18; A2036): the target's words that mean finished, and the pack's own values that are not finished. A mapping has no value for a word it does
// not know and leaves the field out, and a rule that asks for an open row would then find none.
type StatusWords struct {
	Finished packdoc.FinishedStatuses
	Open     []string
}

// apply gives each row whose status is not finished one of the pack's open values. A row the mapping already gave an open value keeps it; any other becomes "one of the open ones", never a guess at
// which. A finished row stays as the mapping read it. A row with no readable status is an error: nobody can say whether it is open (INV-19).
func (w StatusWords) apply(rows []predicate.Row, payload map[string]any) ([]predicate.Row, error) {
	items, ok := payload[payloadItems].([]any)
	if !ok || len(items) != len(rows) {
		return nil, fmt.Errorf("%w: the statuses do not match the rows", ErrList)
	}
	for i, it := range items {
		item, _ := it.(map[string]any)
		status, _ := item[payloadStatus].(string)
		switch {
		case status == "":
			return nil, fmt.Errorf("%w: a row has no status", ErrList)
		case w.Finished.Has(status) || w.isOpen(rows[i][fieldStatus]):
			continue
		}
		rows[i][fieldStatus] = predicate.OneOf(w.Open...)
	}
	return rows, nil
}

func (w StatusWords) isOpen(v predicate.Value) bool {
	for _, open := range w.Open {
		if v == predicate.Enum(open) {
			return true
		}
	}
	return false
}
