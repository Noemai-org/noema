package orchestrator

import (
	"errors"
	"fmt"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// ErrNoTarget is what the Evidence port answers for an intent that names no resolved target: it read nothing (INV-06, INV-19).
var ErrNoTarget = errors.New("orchestrator: the intent names no resolved target, so no evidence was read")

// askUnresolved puts an intent that is not resolved to Trust and takes the arrow of what Trust decides (AMB-02; PERD 28.2, "an intent-level clarify via Trust"; REQ-TRU-001, REQ-AMB-004, REQ-AMB-006).
// No evidence is read, because there is no target to read it for, and none is claimed: Trust is given an empty reference and decides before the gate that needs one. A question or a handoff
// is taken only under the identifier of the decision that recorded it, so nobody is said to have been asked when nobody was. Trust that cannot decide (UNKNOWN) blocks the investigation, as
// from any evaluation. Everything else, an ALLOW, a CONFIRM, a WAIT or any grant, is not an answer an unresolved intent can have: nothing moves and nothing is handed on (INV-03).
func (u *run) askUnresolved(intentRef string) (Result, error) {
	d, err := u.r.p.Trust.Decide(u.ctx, u.s, intentRef, EvidenceRef{})
	if err != nil {
		return u.result(""), fmt.Errorf("orchestrator: decide: %w", err)
	}
	if len(d.GrantIDs) != 0 || d.Read {
		return u.result(""), fmt.Errorf("%w: a grant or a read for an unresolved intent", ErrBadPortAnswer)
	}
	switch d.Outcome {
	case contracts.EnumsV1DecisionOutcomeCLARIFY, contracts.EnumsV1DecisionOutcomeESCALATE, contracts.EnumsV1DecisionOutcomeREJECT:
		if !plainID(d.ID) {
			return u.result(""), fmt.Errorf("%w: %s with no recorded decision", ErrBadPortAnswer, d.Outcome)
		}
	case contracts.EnumsV1DecisionOutcomeUNKNOWN: // Trust that cannot decide records no decision
	default:
		return u.result(""), fmt.Errorf("%w: decision outcome %q for an unresolved intent", ErrBadPortAnswer, d.Outcome)
	}
	// The table takes a clarification straight from INTERPRETING; every other decision is an arrow of EVALUATING.
	if d.Outcome != contracts.EnumsV1DecisionOutcomeCLARIFY && u.inv.State == "INTERPRETING" {
		if err := u.move("EVALUATING"); err != nil {
			return u.result(""), err
		}
	}
	if d.Outcome == contracts.EnumsV1DecisionOutcomeREJECT {
		if res, done, err := u.explainReject(d); done {
			return res, err
		}
	}
	u.contra = d.Contradicted
	res, err := u.finish(decisionArrow[d.Outcome])
	if err != nil || d.Outcome != contracts.EnumsV1DecisionOutcomeESCALATE {
		return res, err
	}
	if d.IntentRef == "" {
		d.IntentRef = intentRef // as evaluate: Trust's answer to this very question
	}
	return res, ownHandoff(intentRef, d)
}
