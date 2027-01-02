package proposalgateway

import (
	"regexp"
	"slices"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

var proposalIDRe = regexp.MustCompile(`\Aprp_[0-9A-Za-z]{2,32}\z`) // common.v3 ProposalId

// reply is the proposal-reply.v1 of a receipt and a view. RECEIVED carries no decision; every other progress carries one, with coarse classes only. A view
// that breaks those rules, or claims an effect without a decision, is UNDETERMINED: the gateway never shows more than the Record holds.
func reply(r Receipt, v View) (contracts.ProposalReplyV1, *Refusal) {
	out := contracts.ProposalReplyV1{ProposalId: contracts.CommonV3ProposalId(r.ProposalID), CorrelationId: contracts.CommonV3CorrelationId(r.CorrelationID),
		RecordRef: contracts.CommonV3RecordEventId(r.EventID), Deduplicated: r.Deduplicated, Progress: v.Progress}
	switch v.Progress {
	case contracts.ProposalReplyV1ProposalProgressRECEIVED:
		if v.DecisionID != "" {
			return contracts.ProposalReplyV1{}, undetermined("INTERNAL_ERROR")
		}
		return out, nil
	case contracts.ProposalReplyV1ProposalProgressDECIDEDNOACTION, contracts.ProposalReplyV1ProposalProgressAWAITINGCONFIRMATION,
		contracts.ProposalReplyV1ProposalProgressEXECUTIONSTARTED, contracts.ProposalReplyV1ProposalProgressNOTEXECUTED,
		contracts.ProposalReplyV1ProposalProgressEFFECTCONFIRMED, contracts.ProposalReplyV1ProposalProgressEFFECTNOTESTABLISHED:
	default:
		return contracts.ProposalReplyV1{}, undetermined("INTERNAL_ERROR")
	}
	if v.DecisionID == "" || !consistent(v) {
		return contracts.ProposalReplyV1{}, undetermined("INTERNAL_ERROR")
	}
	out.Decision = &contracts.ProposalReplyV1DecisionView{DecisionId: contracts.CommonV3DecisionId(v.DecisionID), Outcome: v.Outcome, ReasonClasses: classes(v.Codes, writePath(v.Progress))}
	return out, nil
}

// consistent holds the view to proposal-reply.v1's if/then rules (A1728): each progress admits only its outcomes (DECIDED_NO_ACTION: CLARIFY, WAIT,
// ESCALATE, REJECT or UNKNOWN; AWAITING_CONFIRMATION: CONFIRM; EXECUTION_STARTED, EFFECT_CONFIRMED and EFFECT_NOT_ESTABLISHED: ALLOW; NOT_EXECUTED: ALLOW,
// or CONFIRM declined or expired), an ALLOW carries no reason code and every other outcome at least one (decision-record.v3). A view that breaks them is
// UNDETERMINED: the gateway never answers a reply the contract refuses.
func consistent(v View) bool {
	if (v.Outcome == contracts.EnumsV4DecisionOutcomeALLOW) != (len(v.Codes) == 0) {
		return false
	}
	return slices.Contains(admittedOutcomes[v.Progress], v.Outcome)
}

// admittedOutcomes is proposal-reply.v1's pairing of a progress with the decision outcomes it admits (A1728). RECEIVED carries no decision.
var admittedOutcomes = map[contracts.ProposalReplyV1ProposalProgress][]contracts.EnumsV4DecisionOutcome{
	contracts.ProposalReplyV1ProposalProgressDECIDEDNOACTION: {contracts.EnumsV4DecisionOutcomeCLARIFY, contracts.EnumsV4DecisionOutcomeWAIT,
		contracts.EnumsV4DecisionOutcomeESCALATE, contracts.EnumsV4DecisionOutcomeREJECT, contracts.EnumsV4DecisionOutcomeUNKNOWN},
	contracts.ProposalReplyV1ProposalProgressAWAITINGCONFIRMATION: {contracts.EnumsV4DecisionOutcomeCONFIRM},
	contracts.ProposalReplyV1ProposalProgressEXECUTIONSTARTED:     {contracts.EnumsV4DecisionOutcomeALLOW},
	contracts.ProposalReplyV1ProposalProgressEFFECTCONFIRMED:      {contracts.EnumsV4DecisionOutcomeALLOW},
	contracts.ProposalReplyV1ProposalProgressEFFECTNOTESTABLISHED: {contracts.EnumsV4DecisionOutcomeALLOW},
	contracts.ProposalReplyV1ProposalProgressNOTEXECUTED:          {contracts.EnumsV4DecisionOutcomeALLOW, contracts.EnumsV4DecisionOutcomeCONFIRM},
}

// writePath is true for a progress only an ALLOW of a write reaches (consistent): the write was authorised, so it may have been dispatched.
func writePath(p contracts.ProposalReplyV1ProposalProgress) bool {
	switch p {
	case contracts.ProposalReplyV1ProposalProgressEXECUTIONSTARTED, contracts.ProposalReplyV1ProposalProgressNOTEXECUTED,
		contracts.ProposalReplyV1ProposalProgressEFFECTCONFIRMED, contracts.ProposalReplyV1ProposalProgressEFFECTNOTESTABLISHED:
		return true
	}
	return false
}

// classes maps internal codes to the coarse classes, once each, in the contract's enum order. An unknown code is UNDETERMINED. On the write path a target
// timeout is OUTCOME_UNCONFIRMED, never TRY_LATER (INV-07, AGENT-07: a timeout is OUTCOME_UNKNOWN; the write may have happened).
func classes(codes []string, write bool) []contracts.ErrorsV5AgentReasonClass {
	out := []contracts.ErrorsV5AgentReasonClass{}
	for _, c := range codes {
		k, ok := classOf[c]
		if !ok {
			k = contracts.ErrorsV5AgentReasonClassUNDETERMINED
		}
		if write && c == "TARGET_TIMEOUT" {
			k = contracts.ErrorsV5AgentReasonClassOUTCOMEUNCONFIRMED
		}
		if !slices.Contains(out, k) {
			out = append(out, k)
		}
	}
	slices.Sort(out)
	return out
}

// Envelope is the agent's error body (errors.v5 AgentErrorEnvelope): the class and a fixed message per class, never the internal code.
func Envelope(r *Refusal, correlationID string) contracts.ErrorsV5AgentErrorEnvelope {
	msg := messages[r.Class]
	if r.Message != "" {
		msg = r.Message
	}
	return contracts.ErrorsV5AgentErrorEnvelope{Error: contracts.ErrorsV5AgentErrorBody{ReasonClass: r.Class, Message: msg,
		CorrelationId: contracts.CommonV3CorrelationId(correlationID)}}
}

var messages = map[contracts.ErrorsV5AgentReasonClass]string{
	contracts.ErrorsV5AgentReasonClassCREDENTIALSREFUSED: "The credentials were refused.",
	contracts.ErrorsV5AgentReasonClassREQUESTREFUSED:     "The request was refused.",
	contracts.ErrorsV5AgentReasonClassNOTAVAILABLE:       "Not available.",
	contracts.ErrorsV5AgentReasonClassNOTPERMITTED:       "Not permitted.",
	contracts.ErrorsV5AgentReasonClassSTATEDOESNOTALLOW:  "The current state does not allow this.",
	contracts.ErrorsV5AgentReasonClassUNDETERMINED:       "Not determined.",
	contracts.ErrorsV5AgentReasonClassNOTEXECUTED:        "Not executed.",
	contracts.ErrorsV5AgentReasonClassOUTCOMEUNCONFIRMED: "The outcome is not established. This is not success.",
	contracts.ErrorsV5AgentReasonClassTRYLATER:           "Try again later.",
}
