package handoffconn_test

// EXE-18 (REQ-EXE-006, REQ-EXE-007; INV-07, INV-37; AGENT-07, AGENT-08): what the dispatcher and the source make of each answer of a connector, and what they send. SYNTHETIC.

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/connector"
	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/execution/handoffconn"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/connectorsdk"
)

// scripted is a connector that gives one answer and keeps what it was asked.
type scripted struct {
	bindErr, readErr error
	version          string
	apply            contracts.ActionConnectorV1ApplyResponse
	find             contracts.ActionConnectorV1FindEffectResponse
	applied          []contracts.ActionConnectorV1ApplyRequest
	finds            []contracts.ActionConnectorV1FindEffectRequest
	reads            int
	deadline         time.Duration
}

func (s *scripted) Bind(context.Context) error { return s.bindErr }
func (s *scripted) Describe(context.Context) (contracts.ActionConnectorV1DescribeResponse, error) {
	return contracts.ActionConnectorV1DescribeResponse{}, nil
}
func (s *scripted) ReadState(context.Context, contracts.ActionConnectorV1ReadStateRequest) (contracts.ActionConnectorV1ReadStateResponse, error) {
	s.reads++
	return contracts.ActionConnectorV1ReadStateResponse{VersionToken: s.version}, s.readErr
}
func (s *scripted) FindEffect(_ context.Context, r contracts.ActionConnectorV1FindEffectRequest) contracts.ActionConnectorV1FindEffectResponse {
	s.finds = append(s.finds, r)
	return s.find
}
func (s *scripted) Apply(ctx context.Context, r contracts.ActionConnectorV1ApplyRequest) contracts.ActionConnectorV1ApplyResponse {
	s.applied = append(s.applied, r)
	if _, ok := ctx.Deadline(); ok {
		s.deadline = 1
	}
	return s.apply
}

func with(t *testing.T, s *scripted) *handoffconn.Registry {
	t.Helper()
	builders := map[string]handoffconn.Builder{"notebook": func(json.RawMessage, contracts.CommonV1TenantId, clock.Clock) (connectorsdk.Connector, error) {
		return s, nil
	}}
	r, err := handoffconn.New([]byte(head+good+"]}"), builders, clock.NewManual(start))
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func request() controller.DispatchRequest {
	return controller.DispatchRequest{TenantID: "ten_synthetic01", IdempotencyKey: "idk_v1_a", SlotKey: "slot-1", TimeoutMS: 1000, Params: map[string]any{"handoff_ref": "hof_A1", "decision_ref": "dec_A1",
		"reason": "CODE", "unresolved": "x.y", "evidence_refs": "", "target_ref": "x.record:****1234"}}
}

func dispatch(t *testing.T, s *scripted, req controller.DispatchRequest) controller.TransportResult {
	t.Helper()
	return handoffconn.Dispatcher{Registry: with(t, s), ConnectorRef: func(controller.DispatchRequest) string { return "main-desk" }}.Dispatch(t.Context(), req)
}

var effect = contracts.ActionConnectorV1Effect{EffectRef: "eff-1", Command: "deliver_handoff", AppliedAt: "2026-12-24T09:00:00Z"}

func TestEachAnswerOfAConnectorIsTheTransportClassItIs(t *testing.T) {
	type transport = contracts.ActionConnectorV1ApplyResponseOption5TransportClass
	for name, c := range map[string]struct {
		answer contracts.ActionConnectorV1ApplyResponse
		want   controller.TransportResult
	}{
		"applied":          {connectorsdk.Applied(effect), controller.TransportResult{Class: controller.TransportAck2xx, ExternalAck: "eff-1"}},
		"duplicate":        {connectorsdk.Duplicate(effect), controller.TransportResult{Class: controller.TransportDuplicate409, ExternalAck: "eff-1"}},
		"version conflict": {connectorsdk.VersionConflict("v2"), controller.TransportResult{Class: controller.TransportVersionConflict}},
		"refused":          {connectorsdk.Refused("SOME_CODE"), controller.TransportResult{Class: controller.TransportRejected4xx, RawCode: "SOME_CODE"}},
		"a timeout":        {connectorsdk.Unknown(transport("TIMEOUT")), controller.TransportResult{Class: controller.TransportTimeout}},
		"a reset":          {connectorsdk.Unknown(transport("CONNECTION_RESET")), controller.TransportResult{Class: controller.TransportConnectionReset}},
		"a server error":   {connectorsdk.Unknown(transport("SERVER_ERROR")), controller.TransportResult{Class: controller.TransportServer5xx}},
		"unparseable":      {connectorsdk.Unknown(transport("UNPARSEABLE")), controller.TransportResult{Class: controller.TransportNoResponse}},
		"nothing":          {nil, controller.TransportResult{Class: controller.TransportNoResponse}},
		"an unknown word":  {contracts.ActionConnectorV1ApplyResponse(`{"result":"DONE"}`), controller.TransportResult{Class: controller.TransportNoResponse}},
	} {
		s := &scripted{version: "v1", apply: c.answer}
		if got := dispatch(t, s, request()); got != c.want || len(s.applied) != 1 {
			t.Errorf("%s: %+v after %d applies, want %+v", name, got, len(s.applied), c.want)
		}
	}
}

func TestWhatIsSentIsTheClosedRequestUnderTheKeyAsGiven(t *testing.T) {
	s := &scripted{version: "v1", apply: connectorsdk.Applied(effect)}
	dispatch(t, s, request())
	r := s.applied[0]
	if r.TenantId != "ten_synthetic01" || r.SubjectRef != "noema.handoff:hof_A1" || r.Command != "deliver_handoff" || r.IdempotencyKey != "idk_v1_a" || r.ExpectedVersion != "v1" || r.SlotKey != "slot-1" ||
		r.SchemaVersion != "1.0" || r.Operation != "apply" || r.Kind != "request" || len(r.Params) != 6 || string(r.Params["reason"]) != `"CODE"` || string(r.Params["evidence_refs"]) != `""` || s.deadline == 0 {
		t.Errorf("%+v, deadline %v", r, s.deadline)
	}
	req := request()
	req.SlotKey = "" // a handoff takes no slot: the key is the handoff itself
	s = &scripted{version: "v1", apply: connectorsdk.Applied(effect)}
	if got := dispatch(t, s, req); controller.Classify(got) != controller.StateAcknowledged || len(s.applied) != 1 || s.applied[0].SlotKey != "handoff:hof_A1" {
		t.Errorf("a request with no slot key: %+v, applies %+v", got, s.applied)
	}
	req = request()
	req.ExpectedFrom = []controller.TargetVersion{{ResourceRef: "x.record:1", VersionToken: "other"}, {ResourceRef: "noema.handoff:hof_A1", VersionToken: "granted"}}
	s = &scripted{version: "v1", apply: connectorsdk.Applied(effect)}
	if dispatch(t, s, req); s.reads != 0 || s.applied[0].ExpectedVersion != "granted" {
		t.Errorf("the grant's version was not used: %+v after %d reads", s.applied[0], s.reads)
	}
}

func TestARequestThatCannotBeSentSendsNothing(t *testing.T) {
	for name, c := range map[string]struct {
		s      scripted
		change func(*controller.DispatchRequest)
		want   controller.ExecutionState
	}{
		"a connector that does not bind": {scripted{version: "v1", bindErr: errors.New("no")}, func(*controller.DispatchRequest) {}, controller.StateRejectedByTarget},
		"a state that cannot be read":    {scripted{version: "v1", readErr: errors.New("no")}, func(*controller.DispatchRequest) {}, controller.StateRejectedByTarget},
		"a state with no version":        {scripted{}, func(*controller.DispatchRequest) {}, controller.StateRejectedByTarget},
		"no key":                         {scripted{version: "v1"}, func(r *controller.DispatchRequest) { r.IdempotencyKey = "" }, controller.StateFailedTerminal},
		"no timeout":                     {scripted{version: "v1"}, func(r *controller.DispatchRequest) { r.TimeoutMS = 0 }, controller.StateFailedTerminal},
		"the target of another handoff":  {scripted{version: "v1"}, func(r *controller.DispatchRequest) { r.TargetRef = "noema.handoff:hof_B2" }, controller.StateFailedTerminal},
		"an empty version of the handoff": {scripted{version: "v1"}, func(r *controller.DispatchRequest) {
			r.ExpectedFrom = []controller.TargetVersion{{ResourceRef: "noema.handoff:hof_A1"}}
		}, controller.StateRejectedByTarget},
	} {
		req := request()
		c.change(&req)
		if got := dispatch(t, &c.s, req); controller.Classify(got) != c.want || len(c.s.applied) != 0 {
			t.Errorf("%s: %+v, %d applies", name, got, len(c.s.applied))
		}
	}
	if got := (handoffconn.Dispatcher{}).Dispatch(t.Context(), request()); controller.Classify(got) != controller.StateFailedTerminal {
		t.Errorf("a dispatcher with nothing in it: %+v", got)
	}
	s := &scripted{version: "v1", apply: connectorsdk.Applied(effect)}
	req := request()
	req.TargetRef = "x.record:the-one-the-decision-was-about"
	if got := dispatch(t, s, req); controller.Classify(got) != controller.StateAcknowledged {
		t.Errorf("a target that is not a handoff: %+v", got)
	}
}

func TestTheSourceNeverTurnsNotKnownIntoAbsent(t *testing.T) {
	ask := func(s *scripted, of func(context.Context, contracts.CommonV1TenantId, string) (string, error), entity, ref string) (string, []map[string]any, error) {
		class, id, rows, err := handoffconn.Source{Registry: with(t, s), Entity: "handoff", ConnectorOf: of, Quals: qualsOf(provable), Clock: clock.NewManual(start)}.EffectRows(t.Context(), "ten_synthetic01", entity, ref, "idk_v1_a")
		if id != "effect_ref" {
			t.Errorf("the id field is %q", id)
		}
		return class, rows, err
	}
	asked := ""
	mine := func(_ context.Context, tenant contracts.CommonV1TenantId, h string) (string, error) {
		asked = string(tenant) + " " + h
		return "main-desk", nil
	}
	const ref = "noema.handoff:hof_A1"
	otherCommand := effect
	otherCommand.Command = "another"
	for name, c := range map[string]struct {
		answer contracts.ActionConnectorV1FindEffectResponse
		class  string
		rows   int
	}{"found": {connectorsdk.Found(effect), "FOUND", 1}, "not yet known": {connectorsdk.NotYetKnown(), "NOT_YET_KNOWN", 0}, "proven absent": {connectorsdk.AbsentAuthoritative(start), "ABSENT_AUTHORITATIVE", 0},
		"nothing": {nil, "NOT_YET_KNOWN", 0}, "another command": {connectorsdk.Found(otherCommand), "NOT_YET_KNOWN", 0}} {
		s := &scripted{find: c.answer}
		class, rows, err := ask(s, mine, "handoff", ref)
		if err != nil || class != c.class || len(rows) != c.rows || len(s.finds) != 1 || s.finds[0].SubjectRef != ref || s.finds[0].IdempotencyKey != "idk_v1_a" || asked != "ten_synthetic01 hof_A1" {
			t.Errorf("%s: %s %v %v, asked %+v", name, class, rows, err, s.finds)
		}
		if c.rows == 1 && (len(rows[0]) != 4 || rows[0]["effect_ref"] != "eff-1" || rows[0]["handoff_ref"] != "hof_A1" || rows[0]["command"] != "deliver_handoff" || rows[0]["applied_at"] != "2026-12-24T09:00:00Z") {
			t.Errorf("the row is %v", rows[0])
		}
	}
	for name, of := range map[string]func(context.Context, contracts.CommonV1TenantId, string) (string, error){
		"a lookup that fails": func(context.Context, contracts.CommonV1TenantId, string) (string, error) {
			return "main-desk", errors.New("no")
		},
		"a connector not here": func(context.Context, contracts.CommonV1TenantId, string) (string, error) { return "nobody", nil }} {
		s := &scripted{find: connectorsdk.AbsentAuthoritative(start)}
		if class, _, err := ask(s, of, "handoff", ref); err != nil || class != "NOT_YET_KNOWN" || len(s.finds) != 0 {
			t.Errorf("%s: %s %v", name, class, err)
		}
	}
	for name, in := range map[string][2]string{"another entity": {"record", ref}, "another subject": {"handoff", "x.record:1"}, "no shape": {"handoff", "noema.handoff:x"}, "no subject": {"handoff", "hof_A1"}} {
		if class, _, err := ask(&scripted{}, mine, in[0], in[1]); !errors.Is(err, handoffconn.ErrNotHandoff) || class != "NOT_YET_KNOWN" {
			t.Errorf("%s: %s %v", name, class, err)
		}
	}
	if _, _, err := ask(&scripted{}, nil, "handoff", ref); err == nil {
		t.Error("a source that cannot look a connector up answered")
	}
}

// quals is the reader of the signed qualification record the source asks (A1900): it names the record of one connector and command, or an error.
type quals struct {
	q    *connector.Qualification
	err  error
	asks []string
}

func (f *quals) Qualification(_ context.Context, tenantID, connectorRef, command string) (*connector.Qualification, error) {
	f.asks = append(f.asks, tenantID+" "+connectorRef+" "+command)
	return f.q, f.err
}

func qualsOf(q *connector.Qualification) *quals { return &quals{q: q} }

// provable is a record that lists no missing absence guarantee and has not expired at `start`.
var provable = &connector.Qualification{Tier: connector.TierC, ExpiresAt: start.Add(time.Hour), SafetyChecksPassed: true, VerifiedIndependently: true, AbsenceProvable: true}

// A1900, AGENTS section 14 (SR2 on noema#1713; INV-07, INV-37; AGENT-07): a connector's own word is never proof of absence. The source answers ABSENT_AUTHORITATIVE only when the connector says absent AND
// the signed record of that connector and command allows it now; with no record, a record that lists NO_AUTHORITATIVE_ABSENCE, an expired one, a record that cannot be read or no reader, it is NOT_YET_KNOWN.
func TestAConnectorsOwnWordIsNeverProofOfAbsence(t *testing.T) {
	const ref = "noema.handoff:hof_A1"
	mine := func(context.Context, contracts.CommonV1TenantId, string) (string, error) { return "main-desk", nil }
	expired := *provable
	expired.ExpiresAt = start
	notProvable := *provable
	notProvable.AbsenceProvable = false
	for name, c := range map[string]struct {
		q     *quals
		clock clock.Clock
		want  string
	}{
		"a record that allows absence":            {qualsOf(provable), clock.NewManual(start), "ABSENT_AUTHORITATIVE"},
		"a record that lists no proof of absence": {qualsOf(&notProvable), clock.NewManual(start), "NOT_YET_KNOWN"},
		"an expired record":                       {qualsOf(&expired), clock.NewManual(start), "NOT_YET_KNOWN"},
		"no record":                               {qualsOf(nil), clock.NewManual(start), "NOT_YET_KNOWN"},
		"a record that cannot be read":            {&quals{q: provable, err: errors.New("no")}, clock.NewManual(start), "NOT_YET_KNOWN"},
		"no reader":                               {nil, clock.NewManual(start), "NOT_YET_KNOWN"},
		"no clock":                                {qualsOf(provable), nil, "NOT_YET_KNOWN"},
	} {
		s := &scripted{find: connectorsdk.AbsentAuthoritative(start)}
		src := handoffconn.Source{Registry: with(t, s), Entity: "handoff", ConnectorOf: mine, Clock: c.clock}
		if c.q != nil {
			src.Quals = c.q
		}
		class, _, _, err := src.EffectRows(t.Context(), "ten_synthetic01", "handoff", ref, "idk_v1_a")
		if err != nil || class != c.want {
			t.Errorf("%s: %s %v, want %s", name, class, err, c.want)
		}
		if c.q != nil && len(c.q.asks) > 0 && c.q.asks[0] != "ten_synthetic01 main-desk deliver_handoff" {
			t.Errorf("%s: the record asked for was %q", name, c.q.asks[0])
		}
	}
	// A connector that says it found the effect is believed without the record: the effect was seen, and a found effect proves nothing about absence.
	s := &scripted{find: connectorsdk.Found(effect)}
	class, _, _, err := handoffconn.Source{Registry: with(t, s), Entity: "handoff", ConnectorOf: mine}.EffectRows(t.Context(), "ten_synthetic01", "handoff", ref, "idk_v1_a")
	if err != nil || class != "FOUND" {
		t.Errorf("a found effect with no reader: %s %v", class, err)
	}
}
