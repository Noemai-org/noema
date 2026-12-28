package main

import (
	"bytes"
	"errors"
	"fmt"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/intakeadapters"
	"github.com/Noemai-org/noema/services/core/trust/reconcile/mapping"
	"log/slog"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/orchestrator"
	interpreterport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/interpreter"
	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/trust/exposure"
	trustrecorder "github.com/Noemai-org/noema/services/core/trust/recorder"
)

// SYNTHETIC fixtures only (AGENT-25). A1264: the composed Trust port logs where an unrecorded decision stopped. Proves REQ-TRU-002, AGENT-13.
func TestTheComposedTrustPortLogsAnUnrecordedDecision(t *testing.T) {
	var buf bytes.Buffer
	got := reportUnrecordedDecisions(trustport.Port{}, slog.New(slog.NewJSONHandler(&buf, nil)))
	p, ok := got.(trustport.Port)
	if !ok || p.Stopped == nil {
		t.Fatalf("no hook: %T", got)
	}
	p.Stopped("UNKNOWN", "7 FAIL not_built", []string{"INTERNAL_ERROR"}, fmt.Errorf("read: %w", errors.New("secret 1234567890")))
	for _, want := range []string{"trust decision not recorded", "UNKNOWN", "7 FAIL not_built", "INTERNAL_ERROR"} {
		if !strings.Contains(buf.String(), want) {
			t.Fatalf("log %q lacks %q", buf.String(), want)
		}
	}
	for _, want := range []string{`"error_layers":"read:"`, `"error_leaf_class":"*errors.errorString"`} {
		if !strings.Contains(buf.String(), want) {
			t.Fatalf("log %q lacks %q (A1310)", buf.String(), want)
		}
	}
	if strings.Contains(buf.String(), "secret") || strings.Contains(buf.String(), "1234567890") {
		t.Fatalf("the error's message reached the log: %q", buf.String())
	}
}

// A1310, gw1-run-2 (50282953302): BEN-STATE-0952's REJECT stopped at "11 FAILED RECORD" and the log named only `*fmt.wrapError`: the Record sentinels are wrapped with `%w: <detail>`, so no layer's own
// text can be cut out safely. The sentinel is named by a fixed word from a closed list, found with errors.Is; the message, the detail and the leaf text never reach the log.
func TestTheLogNamesTheRecordSentinelByAFixedWordAndNeverByItsMessage(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want string
	}{
		{fmt.Errorf("%w: only an early REJECT names a turn 1234567890", trustport.ErrRecordRequest), `"error_sentinel":"RECORD_REQUEST"`},
		{fmt.Errorf("x: %w", fmt.Errorf("%w: %v", trustrecorder.ErrNoEvaluatedBasis, "secret 1234567890")), `"error_sentinel":"NO_EVALUATED_BASIS"`},
		{fmt.Errorf("%w: secret 1234567890", exposure.ErrEnvelopeExceeded), `"error_sentinel":"ENVELOPE_EXCEEDED"`},
		{exposure.ErrNoEnvelope, `"error_sentinel":"NO_ENVELOPE"`},
		{trustrecorder.ErrWritesDisabled, `"error_sentinel":"WRITES_DISABLED"`},
		{fmt.Errorf("x: %w", trustport.ErrRateLimited), `"error_sentinel":"RATE_LIMITED"`}, // BEN-39 P7, A1675: the grant-issue transaction's hard limit
		{fmt.Errorf("%w: secret 1234567890", trustrecorder.ErrConfirmationSpent), `"error_sentinel":"CONFIRMATION_SPENT"`},
		{trustrecorder.ErrConfirmationNotValid, `"error_sentinel":"CONFIRMATION_NOT_VALID"`},
		{fmt.Errorf("%w: secret 1234567890", exposure.ErrMalformed), `"error_sentinel":"EXPOSURE_MALFORMED"`},
		{exposure.ErrConflict, `"error_sentinel":"EXPOSURE_CONFLICT"`},
		{exposure.ErrUnitMismatch, `"error_sentinel":"EXPOSURE_UNIT_MISMATCH"`},
		{exposure.ErrNoTenant, `"error_sentinel":"EXPOSURE_NO_TENANT"`},
		{exposure.ErrNotReadCommitted, `"error_sentinel":"EXPOSURE_NOT_READ_COMMITTED"`},
		{exposure.ErrNotAllowDecision, `"error_sentinel":"EXPOSURE_NOT_ALLOW"`},
		{exposure.ErrReleasedReplay, `"error_sentinel":"EXPOSURE_RELEASED_REPLAY"`},
		{exposure.ErrUnreadableRecord, `"error_sentinel":"EXPOSURE_UNREADABLE_RECORD"`},
		{trustrecorder.ErrPacket, `"error_sentinel":"PACKET"`},
		{fmt.Errorf("%w: %w", trustrecorder.ErrModeRefused, errors.New("secret 1234567890")), `"error_sentinel":"MODE_REFUSED"`}, // TRU-21: the mode gate's refusal, as mode_gate.go wraps it (case 35, run 52000049286)
		{fmt.Errorf("x: %w", trustport.ErrStepItemCount), `"error_sentinel":"STEP_VERSION_ITEM_COUNT"`},
		{fmt.Errorf("x: %w", errors.Join(trustport.ErrStepVersion, trustport.ErrStepToken, errors.New("secret 1234567890"))), `"error_sentinel":"STEP_VERSION_TOKEN"`},
		{fmt.Errorf("x: %w", errors.Join(trustport.ErrStepVersion, trustport.ErrStepToken, fmt.Errorf("%w: secret 1234567890", mapping.ErrIncomplete))), `"error_sentinel":"MAPPING_INCOMPLETE"`},
		{trustport.ErrBadAnswer, `"error_sentinel":"BAD_ANSWER"`},
		{fmt.Errorf("x: %w", intakeadapters.ErrFacts), `"error_sentinel":"ADAPTER_FACTS"`},
		{ErrPlanInputs, `"error_sentinel":"PLAN_INPUTS"`},
		{errPackRouteUnknown, `"error_sentinel":"PACK_ROUTE_UNKNOWN"`},
		{errPackRouteAmbiguous, `"error_sentinel":"PACK_ROUTE_AMBIGUOUS"`},
		{errPackRouteLoad, `"error_sentinel":"PACK_ROUTE_LOAD"`},
		{errPackRouteNoTrustPack, `"error_sentinel":"PACK_ROUTE_NO_TRUSTPACK"`},
		{errNoIntentNode, `"error_sentinel":"NO_INTENT_NODE"`},
		{errPackInputNotBuilt, `"error_sentinel":"PACK_INPUT_NOT_BUILT"`},
		{fmt.Errorf("append: %w", chain.Invalid("object_ref", errors.New("secret 1234567890"))), `"error_sentinel":"CHAIN_OBJECT_REF"`},
		{fmt.Errorf("read: %w", errors.New("secret 1234567890")), `"error_sentinel":"OTHER"`},
	} {
		var buf bytes.Buffer
		p := reportUnrecordedDecisions(trustport.Port{}, slog.New(slog.NewJSONHandler(&buf, nil))).(trustport.Port)
		p.Stopped("UNKNOWN", "11 FAILED RECORD", []string{"INTERNAL_ERROR"}, tc.err)
		if !strings.Contains(buf.String(), tc.want) {
			t.Fatalf("log %q lacks %q", buf.String(), tc.want)
		}
		if strings.Contains(buf.String(), "secret") || strings.Contains(buf.String(), "1234567890") || strings.Contains(buf.String(), "early REJECT") {
			t.Fatalf("a message reached the log: %q", buf.String())
		}
	}
}

func TestANilLoggerLeavesTrustAsItIs(t *testing.T) {
	if p, _ := reportUnrecordedDecisions(trustport.Port{}, nil).(trustport.Port); p.Stopped != nil {
		t.Fatal("a hook with no logger")
	}
}

// SYNTHETIC. A1401: the composed Interpreter port says which required slots of which node are not resolved, in names and a count; a nil logger or another Interpreter is left as it is. Proves AGENT-13.
func TestTheComposedInterpreterPortIsLeftAloneWithoutALoggerOrWhenItIsNotThePort(t *testing.T) {
	port := &interpreterport.Port{}
	if got := reportStalledTurns(port, nil); got != orchestrator.Interpreter(port) {
		t.Fatalf("a nil logger changed the port: %T", got)
	}
	var other orchestrator.Interpreter
	if got := reportStalledTurns(other, slog.New(slog.NewJSONHandler(&bytes.Buffer{}, nil))); got != nil {
		t.Fatalf("another Interpreter was changed: %T", got)
	}
	if got, ok := reportStalledTurns(port, slog.New(slog.NewJSONHandler(&bytes.Buffer{}, nil))).(*interpreterport.Port); !ok || got == port {
		t.Fatalf("no copy with the report set: %T", got)
	}
}
