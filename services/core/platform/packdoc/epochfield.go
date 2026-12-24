package packdoc

import (
	"errors"
	"regexp"
	"strconv"
)

// ErrEpochField means the last field of the idempotency key is not held. The caller makes no key: a guessed field could be another handoff's.
var ErrEpochField = errors.New("packdoc: the idempotency key's epoch field is not held")

var investigationRe = regexp.MustCompile(`^inv_[0-9A-Za-z]{2,32}$`) // common.v1 InvestigationId

// EpochField is the value of the idempotency key's logical_resolution_epoch field for this handoff (PERD 27.2). Where the destination has a status, and for a pack with no handoff (nil), it is the
// epoch in decimal, as it always was. Where the destination has none, it is the investigation id (A1883): a retry makes the same key, and a new investigation another. The two forms never meet.
func (h *Handoff) EpochField(epoch *int64, investigationID string) (string, error) {
	if h != nil && !h.DestinationHasStatus {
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
