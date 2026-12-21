package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/proposalgateway"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

// wire_proposals_view.go is the read side of a proposal's reply (BEN-39 P6b; REQ-API-001, REQ-VER-001, REQ-VER-003, REQ-AUD-003; INV-04, INV-07, AGENT-07, AGENT-21;
// proposal-reply.v1's ProposalProgress). What a reply says is read from the verified Record of the proposal's correlation, in chain order, never from the
// investigation's row alone: the row says where the run is, not what was decided or verified. The rule, written so that ALLOW never reads as done:
//
//   - no DECISION_MADE yet: RECEIVED;
//   - the latest decision is REJECT, WAIT, ESCALATE, CLARIFY or UNKNOWN: DECIDED_NO_ACTION;
//   - CONFIRM: AWAITING_CONFIRMATION until a grant is issued or spent, then as ALLOW; NOT_EXECUTED once the confirmation expired or was declined (a DECLINE is final: the
//     first answer wins and no fresh evaluation follows it, BEN-39 P6b item 9);
//   - ALLOW: EXECUTION_STARTED (authorised and started; a receipt is not an outcome), NOT_EXECUTED for a voided grant with nothing spent and for a grant that
//     expired unspent at the reading time (a spend the agent key list refused writes nothing and is never retried, A1513 Q7), EFFECT_NOT_ESTABLISHED
//     after an unknown effect slot or a recovery request, and after a verdict, the latest verdict decides: ACHIEVED is EFFECT_CONFIRMED and every other
//     verdict (NOT_ACHIEVED, PARTIALLY_ACHIEVED, PENDING_EXTERNAL, UNKNOWN, COMPENSATED) is EFFECT_NOT_ESTABLISHED.
//
// A decision or a verdict whose payload is missing or outside the contract is an error, never read as progress: the caller answers UNDETERMINED.

var (
	viewDecisionIDRe = regexp.MustCompile(`\Adec_[0-9A-Za-z]{2,32}\z`)
	errViewPayload   = errors.New("cmd/core: a proposal's Record holds a decision or a verdict outside the contract")
)

type viewDecision struct {
	DecisionID string                           `json:"decision_id"`
	Outcome    contracts.EnumsV4DecisionOutcome `json:"decision_outcome"`
	Codes      []string                         `json:"reason_codes"`
}

type viewAnswer struct {
	Accepted *bool `json:"accepted"`
}

type viewGrant struct {
	ExpiresAt string `json:"expires_at"`
}

type viewVerdict struct {
	Verdict struct {
		Verdict contracts.EnumsV3Verdict `json:"verdict"`
	} `json:"verdict"`
}

// proposalView reads the progress of one proposal from the rows of its correlation, which the caller has verified (chain.VerifyRows) and given in chain order.
func proposalView(rows []chain.Row, now time.Time) (proposalgateway.View, error) {
	var (
		d                               *viewDecision
		granted, spent, voided, expired bool
		unknown, lapsed, declined       bool // lapsed: the latest grant had expired at the reading time
		verdict                         contracts.EnumsV3Verdict
	)
	for _, r := range rows {
		switch r.EventType {
		case "DECISION_MADE":
			var got viewDecision
			if err := viewPayload(r, &got); err != nil {
				return proposalgateway.View{}, err
			}
			if !viewDecisionIDRe.MatchString(got.DecisionID) || got.Outcome == "" || got.Codes == nil {
				return proposalgateway.View{}, errViewPayload
			}
			d = &got
			granted, spent, voided, expired, unknown, lapsed, declined, verdict = false, false, false, false, false, false, false, "" // a later decision supersedes what followed the earlier one
		case "CONFIRMATION_EXPIRED":
			expired = true
		case "CONFIRMATION_RECEIVED":
			var got viewAnswer
			if err := viewPayload(r, &got); err != nil {
				return proposalgateway.View{}, err
			}
			if got.Accepted == nil {
				return proposalgateway.View{}, errViewPayload
			}
			declined = !*got.Accepted
		case "GRANT_ISSUED":
			at, err := grantExpiry(r)
			if err != nil {
				return proposalgateway.View{}, err
			}
			granted, lapsed = true, !now.Before(at)
		case "GRANT_SPENT", "DISPATCH_ATTEMPTED", "RECEIPT":
			spent = true
		case "GRANT_VOIDED":
			voided = true
		case "EFFECT_SLOT_UNKNOWN", "RECOVERY_REQUESTED":
			unknown, verdict = true, ""
		case "VERDICT":
			var got viewVerdict
			if err := viewPayload(r, &got); err != nil {
				return proposalgateway.View{}, err
			}
			if got.Verdict.Verdict == "" {
				return proposalgateway.View{}, errViewPayload
			}
			verdict = got.Verdict.Verdict // a later verdict decides; an earlier unknown slot or recovery no longer does (allowedProgress reads the verdict first)
		}
	}
	if d == nil {
		return proposalgateway.View{Progress: contracts.ProposalReplyV1ProposalProgressRECEIVED}, nil
	}
	v := proposalgateway.View{DecisionID: d.DecisionID, Outcome: d.Outcome, Codes: d.Codes}
	switch d.Outcome {
	case contracts.EnumsV4DecisionOutcomeALLOW:
		v.Progress = allowedProgress(spent, voided || lapsed, unknown, verdict)
	case contracts.EnumsV4DecisionOutcomeCONFIRM:
		switch {
		case expired || declined:
			v.Progress = contracts.ProposalReplyV1ProposalProgressNOTEXECUTED
		case granted || spent:
			v.Progress = allowedProgress(spent, voided || lapsed, unknown, verdict)
		default:
			v.Progress = contracts.ProposalReplyV1ProposalProgressAWAITINGCONFIRMATION
		}
	default:
		v.Progress = contracts.ProposalReplyV1ProposalProgressDECIDEDNOACTION
	}
	return v, nil
}

// allowedProgress is the progress of an authorised write. ended is a grant that can no longer be spent: voided, or expired unspent.
func allowedProgress(spent, ended, unknown bool, verdict contracts.EnumsV3Verdict) contracts.ProposalReplyV1ProposalProgress {
	switch {
	case verdict == contracts.EnumsV3VerdictACHIEVED:
		return contracts.ProposalReplyV1ProposalProgressEFFECTCONFIRMED
	case verdict != "" || unknown:
		return contracts.ProposalReplyV1ProposalProgressEFFECTNOTESTABLISHED
	case ended && !spent:
		return contracts.ProposalReplyV1ProposalProgressNOTEXECUTED
	default:
		return contracts.ProposalReplyV1ProposalProgressEXECUTIONSTARTED
	}
}

// grantExpiry is the expiry a GRANT_ISSUED payload records (RFC 3339); a grant without one is outside the contract.
func grantExpiry(r chain.Row) (time.Time, error) {
	var g viewGrant
	if err := viewPayload(r, &g); err != nil {
		return time.Time{}, err
	}
	at, err := time.Parse(time.RFC3339, g.ExpiresAt)
	if err != nil {
		return time.Time{}, fmt.Errorf("%w: GRANT_ISSUED has no expiry", errViewPayload)
	}
	return at, nil
}

func viewPayload(r chain.Row, into any) error {
	if r.Payload == nil {
		return fmt.Errorf("%w: %s has no payload", errViewPayload, r.EventType)
	}
	if err := json.Unmarshal([]byte(*r.Payload), into); err != nil {
		return fmt.Errorf("%w: %s", errViewPayload, r.EventType) // the payload is not echoed
	}
	return nil
}
