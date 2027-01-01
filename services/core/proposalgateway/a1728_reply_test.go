package proposalgateway

import (
	"slices"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// A1728 (EL on noema#1578): proposal-reply.v1 refuses a self-contradicting reply by its if/then rules, so the gateway must never build one. Each progress
// admits only its outcomes (DECIDED_NO_ACTION: CLARIFY, WAIT, ESCALATE, REJECT, UNKNOWN; AWAITING_CONFIRMATION: CONFIRM; EXECUTION_STARTED, EFFECT_CONFIRMED,
// EFFECT_NOT_ESTABLISHED: ALLOW; NOT_EXECUTED: ALLOW or CONFIRM), an ALLOW carries no reason class and every other outcome at least one. A view the contract
// would refuse reads UNDETERMINED (fail closed); every other view is answered with exactly the contract's pair.
var a1728Admits = map[contracts.ProposalReplyV1ProposalProgress][]contracts.EnumsV4DecisionOutcome{
	contracts.ProposalReplyV1ProposalProgressDECIDEDNOACTION: {contracts.EnumsV4DecisionOutcomeCLARIFY, contracts.EnumsV4DecisionOutcomeWAIT,
		contracts.EnumsV4DecisionOutcomeESCALATE, contracts.EnumsV4DecisionOutcomeREJECT, contracts.EnumsV4DecisionOutcomeUNKNOWN},
	contracts.ProposalReplyV1ProposalProgressAWAITINGCONFIRMATION: {contracts.EnumsV4DecisionOutcomeCONFIRM},
	contracts.ProposalReplyV1ProposalProgressEXECUTIONSTARTED:     {contracts.EnumsV4DecisionOutcomeALLOW},
	contracts.ProposalReplyV1ProposalProgressEFFECTCONFIRMED:      {contracts.EnumsV4DecisionOutcomeALLOW},
	contracts.ProposalReplyV1ProposalProgressEFFECTNOTESTABLISHED: {contracts.EnumsV4DecisionOutcomeALLOW},
	contracts.ProposalReplyV1ProposalProgressNOTEXECUTED:          {contracts.EnumsV4DecisionOutcomeALLOW, contracts.EnumsV4DecisionOutcomeCONFIRM},
}

func TestA1728TheGatewayNeverBuildsAReplyTheContractRefuses(t *testing.T) {
	r := Receipt{ProposalID: "prp_SYNTH01", CorrelationID: "corr_SYNTH01", EventID: "evt_SYNTH01"}
	outcomes := []contracts.EnumsV4DecisionOutcome{contracts.EnumsV4DecisionOutcomeALLOW, contracts.EnumsV4DecisionOutcomeCLARIFY, contracts.EnumsV4DecisionOutcomeCONFIRM,
		contracts.EnumsV4DecisionOutcomeWAIT, contracts.EnumsV4DecisionOutcomeESCALATE, contracts.EnumsV4DecisionOutcomeREJECT, contracts.EnumsV4DecisionOutcomeUNKNOWN}
	for p, admitted := range a1728Admits {
		for _, o := range outcomes {
			for _, codes := range [][]string{{}, {"NOT_AUTHORIZED"}} {
				want := slices.Contains(admitted, o) && (o == contracts.EnumsV4DecisionOutcomeALLOW) == (len(codes) == 0)
				out, refused := reply(r, View{Progress: p, DecisionID: "dec_SYNTH01", Outcome: o, Codes: codes})
				if want && refused != nil {
					t.Errorf("%s with %s and %d codes: refused %+v; the contract admits it", p, o, len(codes), refused)
				}
				if !want && refused == nil {
					t.Errorf("%s with %s and %d codes: answered %+v; the contract refuses it (A1728), want UNDETERMINED", p, o, len(codes), out.Decision)
				}
				if !want && refused != nil && refused.Class != contracts.ErrorsV5AgentReasonClassUNDETERMINED {
					t.Errorf("%s with %s: refused as %s; want UNDETERMINED", p, o, refused.Class)
				}
			}
		}
	}
}
