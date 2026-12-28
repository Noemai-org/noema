package main

import (
	"errors"
	"fmt"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"log/slog"
	"strings"

	"github.com/Noemai-org/noema/services/core/orchestrator"
	interpreterport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/interpreter"
	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/trust/exposure"
	trustrecorder "github.com/Noemai-org/noema/services/core/trust/recorder"
)

// reportUnrecordedDecisions makes the Trust port say, once per decision the intake did not record (UNKNOWN, a REJECT before T13), where the evaluation stopped: the outcome, the last gate
// step and the intake error class that failed it, and the reason codes. All are a fixed vocabulary, never a value or error text (AGENT-13). It changes no decision (A1264, A1257b).
// A nil logger, or a Trust that is not the port, is left as it is.
func reportUnrecordedDecisions(t orchestrator.Trust, l *slog.Logger) orchestrator.Trust {
	p, ok := t.(trustport.Port)
	if !ok || l == nil {
		return t
	}
	p.Stopped = func(outcome, stoppedAt string, reasons []string, cause error) {
		logUnrecorded(l, outcome, stoppedAt, reasons, cause)
	}
	return p
}

// logUnrecorded is the one line, with the error described by errorLayers (the static text of each wrapping layer and the error's type, never its message; A1310).
func logUnrecorded(l *slog.Logger, outcome, stoppedAt string, reasons []string, cause error) {
	layers, leaf := errorLayers(cause)
	l.Warn("trust decision not recorded", "outcome", outcome, "stopped_at", stoppedAt, "reasons", strings.Join(reasons, ","), "error_layers", layers, "error_leaf_class", leaf, "error_sentinel", recordSentinel(cause))
}

// recordSentinels is the closed list of the errors the Record path gives (the adapter's and the Writer's), each by a fixed word. The words are the only text of the error that is logged (A1310): they name
// which refusal it was, as `%w: <detail>` wraps hide it from errorLayers and the detail is never safe to print.
var recordSentinels = []struct {
	name string
	err  error
}{
	{"RECORD_REQUEST", trustport.ErrRecordRequest}, {"RECORD_CONFLICT", trustport.ErrRecordConflict}, {"BASIS_DIGEST", trustport.ErrBasisDigest}, {"PLAN_HASH", trustport.ErrPlanHash},
	{"NO_DEADLINE", trustport.ErrNoDeadline}, {"COMMIT", trustport.ErrCommit}, {"CONFIG", trustport.ErrConfig}, {"RATE_LIMITED", trustport.ErrRateLimited},
	{"WRITER_REQUEST", trustrecorder.ErrRequest}, {"RESERVATION", trustrecorder.ErrReservation}, {"GRANTS_NEED_ALLOW", trustrecorder.ErrGrantsNeedAllow},
	{"NO_EVALUATED_BASIS", trustrecorder.ErrNoEvaluatedBasis}, {"UNSUPPORTED", trustrecorder.ErrUnsupported}, {"DECISION_CONFLICT", trustrecorder.ErrDecisionConflict},
	{"DISPOSITION_REQUIRED", trustrecorder.ErrDispositionRequired}, {"DISPOSITION_WITHOUT_STEPS", trustrecorder.ErrDispositionWithoutSteps}, {"DISPOSITION_NOT_VALID", trustrecorder.ErrDispositionNotValid},
	{"STEP_OUTSIDE_ESCALATION", trustrecorder.ErrStepOutsideEscalation}, {"DECLINED_REQUEST_NOT_VALID", trustrecorder.ErrDeclinedRequestNotValid},
	{"RESERVATION_NOT_WIRED", trustrecorder.ErrReservationNotWired}, {"WRITES_DISABLED", trustrecorder.ErrWritesDisabled}, {"CONFIRMATION_NOT_VALID", trustrecorder.ErrConfirmationNotValid},
	{"CONFIRMATION_PLAN_MISMATCH", trustrecorder.ErrConfirmationPlanMismatch}, {"CONFIRMATION_SPENT", trustrecorder.ErrConfirmationSpent}, {"CONFIRMATION_REQUEST_OPEN", trustrecorder.ErrConfirmationRequestOpen},
	{"ENVELOPE_EXCEEDED", exposure.ErrEnvelopeExceeded}, {"NO_ENVELOPE", exposure.ErrNoEnvelope}, {"NO_RESERVATION", exposure.ErrNoReservation}, {"EXPOSURE_CONFIG", exposure.ErrConfig},
	{"EXPOSURE_REQUEST", exposure.ErrRequest}, {"EXPOSURE_RECORD", exposure.ErrRecord},
	{"EXPOSURE_MALFORMED", exposure.ErrMalformed}, {"EXPOSURE_CONFLICT", exposure.ErrConflict}, {"EXPOSURE_UNIT_MISMATCH", exposure.ErrUnitMismatch}, {"EXPOSURE_NO_TENANT", exposure.ErrNoTenant},
	{"EXPOSURE_NOT_READ_COMMITTED", exposure.ErrNotReadCommitted}, {"EXPOSURE_NOT_ALLOW", exposure.ErrNotAllowDecision}, {"EXPOSURE_RELEASED_REPLAY", exposure.ErrReleasedReplay},
	{"EXPOSURE_UNREADABLE_RECORD", exposure.ErrUnreadableRecord}, {"PACKET", trustrecorder.ErrPacket}, {"MODE_REFUSED", trustrecorder.ErrModeRefused},
	{"PACK_ROUTE_UNKNOWN", errPackRouteUnknown}, {"PACK_ROUTE_AMBIGUOUS", errPackRouteAmbiguous}, {"PACK_ROUTE_LOAD", errPackRouteLoad}, {"PACK_ROUTE_NO_TRUSTPACK", errPackRouteNoTrustPack},
	{"NO_INTENT_NODE", errNoIntentNode}, {"PACK_INTENTS_NOT_BUILT", errPackIntentsNotBuilt}, {"PACK_PLANNER_NOT_BUILT", errPackPlannerNotBuilt}, {"PACK_CONFIRMATIONS_NOT_BUILT", errPackConfirmationsNotBuilt},
	{"PACK_RECORDER_NOT_BUILT", errPackRecorderNotBuilt}, {"PACK_RUNNABLE_NOT_BUILT", errPackRunnableNotBuilt},
	{"PACK_OWNERSHIP_NOT_BUILT", errPackOwnershipNotBuilt}, {"PACK_EVIDENCE_NOT_BUILT", errPackEvidenceNotBuilt}, {"PACK_RECONCILER_NOT_BUILT", errPackReconcilerNotBuilt}, {"PACK_POLICIES_NOT_BUILT", errPackPoliciesNotBuilt},
	{"PACK_CLOCKS_NOT_BUILT", errPackClocksNotBuilt}, {"PACK_INPUT_NOT_BUILT", errPackInputNotBuilt},
}

func recordSentinel(err error) string {
	if f := chain.InvalidField(err); f != "" { // the Appender's refusal, by the fixed name of the field that refused it
		return "CHAIN_" + strings.ToUpper(f)
	}
	for _, list := range [][]struct {
		name string
		err  error
	}{recordSentinels, factSentinels} {
		for _, s := range list {
			if errors.Is(err, s.err) {
				return s.name
			}
		}
	}
	return "OTHER"
}

// routeStopped is the same report for a step decision of the escalation that was not recorded (A1310); a nil logger reports nothing.
func routeStopped(l *slog.Logger) func(outcome, stoppedAt string, reasons []string, cause error) {
	if l == nil {
		return nil
	}
	return func(outcome, stoppedAt string, reasons []string, cause error) {
		logUnrecorded(l, outcome, stoppedAt, reasons, cause)
	}
}

// reportStalledTurns makes the Interpreter port say, once per turn that needs the user, which required slots of which node are not resolved and how many ambiguity flags there are: slot and node names
// from the pack and a count, never a value (A1401, AGENT-13). It changes no answer. A nil logger, or an Interpreter that is not the port, is left as it is.
func reportStalledTurns(i orchestrator.Interpreter, l *slog.Logger) orchestrator.Interpreter {
	p, ok := i.(*interpreterport.Port)
	if !ok || l == nil {
		return i
	}
	return p.WithStalled(func(node string, unresolved []string, flags int) {
		l.Info("turn needs the user", "intent_node", node, "unresolved_slots", strings.Join(unresolved, ","), "ambiguity_flags", flags)
	})
}

// reportCandidateReads says, once per candidate read, what it asked and got (A1401): the resource kind, each filter as name:shape (its kind, a text's word count, a window's width in minutes; A1443), the number of candidates and the class of an error, never a value of
// the request or of a candidate. A nil logger gives no report.
func reportCandidateReads(l *slog.Logger) func(kind string, filters []string, candidates int, err error) {
	if l == nil {
		return nil
	}
	return func(kind string, filters []string, candidates int, err error) {
		class := "none"
		if err != nil {
			class = fmt.Sprintf("%T", err)
		}
		l.Info("candidate read", "resource_kind", kind, "filters", strings.Join(filters, ","), "candidates", candidates, "error_class", class)
	}
}
