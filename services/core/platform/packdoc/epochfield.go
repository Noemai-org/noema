package packdoc

import (
	"errors"
	"regexp"
	"slices"
	"strconv"
)

// ErrEpochField means the last field of the idempotency key is not held. The caller makes no key: a guessed field could be another handoff's.
var ErrEpochField = errors.New("packdoc: the idempotency key's epoch field is not held")

var investigationRe = regexp.MustCompile(`^inv_[0-9A-Za-z]{2,32}$`) // common.v1 InvestigationId

// EpochField is the value of the idempotency key's logical_resolution_epoch field for one write (PERD 27.2). It is the epoch in decimal, as it always was, for every write but one: a step of a
// handoff whose destination has no status. That step takes the investigation id (A1883): a retry makes the same key, and a new investigation another. The two forms never meet. A destination with no
// status changes nothing for the pack's other writes (A2035), so the caller names the capability; a console handoff has no step and changes no key.
func (h *Handoff) EpochField(capabilityID string, epoch *int64, investigationID string) (string, error) {
	if h != nil && !h.DestinationHasStatus && slices.ContainsFunc(h.Steps, func(s HandoffStep) bool { return s.CapabilityID == capabilityID }) {
		if !investigationRe.MatchString(investigationID) {
			return "", ErrEpochField
		}
		return investigationID, nil
	}
	if epoch == nil || *epoch < 0 {
		return "", ErrEpochField
	}
	return strconv.FormatInt(*epoch, 10), nil
}
