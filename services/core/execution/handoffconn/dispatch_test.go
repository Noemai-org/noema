package handoffconn_test

// EXE-18 (REQ-EXE-006, REQ-EXE-007; INV-07, INV-37; AGENT-07, AGENT-08): what the dispatcher and the source make of each answer of a connector, and what they send. SYNTHETIC.

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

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
		class, id, rows, err := handoffconn.Source{Registry: with(t, s), Entity: "handoff", ConnectorOf: of}.EffectRows(t.Context(), "ten_synthetic01", entity, ref, "idk_v1_a")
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

// The version of a handoff is read from the tenant's own connector, after it is bound, and nothing is sent. Whatever cannot be read is one refusal that repeats nothing of the destination's.
func TestTheVersionOfAHandoffIsReadAndNothingIsSent(t *testing.T) {
	for name, c := range map[string]struct {
		s                       scripted
		tenant, connector, hand string
		want                    string
	}{
		"what it holds now":              {scripted{version: "v7"}, "ten_synthetic01", "main-desk", "hof_A1", "v7"},
		"another tenant":                 {scripted{version: "v7"}, "ten_synthetic02", "main-desk", "hof_A1", ""},
		"another connector":              {scripted{version: "v7"}, "ten_synthetic01", "other-desk", "hof_A1", ""},
		"not a handoff":                  {scripted{version: "v7"}, "ten_synthetic01", "main-desk", "hof_", ""},
		"a connector that does not bind": {scripted{version: "v7", bindErr: errors.New("SYNTHETIC-detail")}, "ten_synthetic01", "main-desk", "hof_A1", ""},
		"a state that cannot be read":    {scripted{version: "v7", readErr: errors.New("SYNTHETIC-detail")}, "ten_synthetic01", "main-desk", "hof_A1", ""},
		"a state with no version":        {scripted{}, "ten_synthetic01", "main-desk", "hof_A1", ""},
	} {
		subject, token, err := handoffconn.Dispatcher{Registry: with(t, &c.s)}.Version(t.Context(), c.tenant, c.connector, c.hand)
		ok := c.want != "" && err == nil && subject == "noema.handoff:hof_A1" && token == c.want
		refused := c.want == "" && err == handoffconn.ErrNoVersion && subject == "" && token == "" //nolint:errorlint // the very error, with nothing wrapped in it
		if !ok && !refused || len(c.s.applied) != 0 {
			t.Errorf("%s: %q, %q, %v, %d applies; want %q", name, subject, token, err, len(c.s.applied), c.want)
		}
	}
}
