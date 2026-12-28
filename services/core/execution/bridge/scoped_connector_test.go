package bridge_test

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/binding"
	"github.com/Noemai-org/noema/services/core/execution/bridge"
	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

type wireValue = contracts.ActionConnectorV1ApplyRequestParamsValue

// scoped is a SYNTHETIC scoped connector: it records what it was given and answers as set.
type scoped struct {
	principal, command string
	params             map[string]wireValue
	timeout            time.Duration
	applied            []contracts.ActionConnectorV1ApplyRequest
	reads              []contracts.ActionConnectorV1ReadStateRequest

	answer     string
	class, raw string
	collision  bool
	version    string
	state      map[string]contracts.ActionConnectorV1ReadStateResponseStateValue
	readErr    error
}

func (s *scoped) scope(principal, command string, params map[string]wireValue, timeout time.Duration) bridge.ScopedConnector {
	s.principal, s.command, s.params, s.timeout = principal, command, params, timeout
	return s
}

func (s *scoped) ApplyReport(_ context.Context, req contracts.ActionConnectorV1ApplyRequest) (contracts.ActionConnectorV1ApplyResponse, string, string, bool) {
	s.applied = append(s.applied, req)
	return contracts.ActionConnectorV1ApplyResponse(s.answer), s.class, s.raw, s.collision
}

func (s *scoped) ReadState(_ context.Context, req contracts.ActionConnectorV1ReadStateRequest) (contracts.ActionConnectorV1ReadStateResponse, error) {
	s.reads = append(s.reads, req)
	return contracts.ActionConnectorV1ReadStateResponse{VersionToken: s.version, State: s.state}, s.readErr
}

const (
	scopedKey  = "idk_v1_x"
	appliedAns = `{"schema_version":"1.0","operation":"apply","kind":"response","result":"APPLIED","effect":{"command":"make","effect_ref":"r-1","applied_at":"2026-12-24T09:00:00Z"}}`
	refusedAns = `{"schema_version":"1.0","operation":"apply","kind":"response","result":"REFUSED","code":"NOT_ALLOWED"}`
	staleAns   = `{"schema_version":"1.0","operation":"apply","kind":"response","result":"VERSION_CONFLICT","current_version":"v2"}`
	silentAns  = `{"schema_version":"1.0","operation":"apply","kind":"response","result":"TRANSPORT_UNKNOWN","transport_class":"SILENCE"}`
)

func scopedTable(t *testing.T) *binding.Table {
	t.Helper()
	table, err := binding.New([]binding.Descriptor{
		{CapabilityID: "x.cap.make", Operation: "make", ParamMap: map[string]string{"subject": "ref", "note": "text"},
			Reads: []binding.Read{{Fact: "thing.status", Comparison: binding.EqualsGrant}, {Fact: "open_things", Comparison: binding.EqualsGrant}, {Fact: "owner", Comparison: binding.EqualsGrant}}},
		{CapabilityID: "x.cap.set", ConnectorRef: "x_system", Operation: "set", ParamMap: map[string]string{}, Reads: []binding.Read{{Fact: "open_things", Comparison: binding.InSet}}},
		{CapabilityID: "x.cap.blind", Operation: "blind", ParamMap: map[string]string{}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return table
}

func scopedRequest() controller.DispatchRequest {
	return controller.DispatchRequest{TenantID: "ten_a", GrantID: "grt_a", PrincipalID: "usr_a", IdempotencyKey: scopedKey, CapabilityID: "x.cap.make", TargetRef: "sim.thing:T1", TimeoutMS: 1500,
		Params: map[string]any{"subject": "sim.thing:T1", "note": "a <b>"}, ExpectedFrom: []controller.TargetVersion{{ResourceRef: "sim.thing:OTHER", VersionToken: "v9"}, {ResourceRef: "sim.thing:T1", VersionToken: "v1"}}}
}

// REQ-EXE-011, INV-12 (EXE-16): the write names the grant's principal, target, key and version, the descriptor's command and the connector's parameter names, and it is sent once.
func TestAScopedWriteCarriesTheGrantAndTheDescriptor(t *testing.T) {
	c := &scoped{answer: appliedAns, class: "ACK_2XX", raw: "201"}
	got := bridge.ConnectorDispatcher{Table: scopedTable(t), Scope: c.scope}.Dispatch(context.Background(), scopedRequest())
	if want := (controller.TransportResult{Class: controller.TransportAck2xx, ExternalAck: "r-1", RawCode: "201"}); got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	if len(c.applied) != 1 || c.principal != "usr_a" || c.command != "make" || c.timeout != 1500*time.Millisecond || !reflect.DeepEqual(c.params, c.applied[0].Params) {
		t.Fatalf("the scope or the number of writes is wrong: %+v", c)
	}
	r := c.applied[0]
	if r.TenantId != "ten_a" || r.SubjectRef != "sim.thing:T1" || r.Command != "make" || r.IdempotencyKey != scopedKey || r.ExpectedVersion != "v1" || r.SlotKey != scopedKey ||
		string(r.Params["ref"]) != `"sim.thing:T1"` || len(r.Params) != 2 || r.SchemaVersion != "1.0" || r.Operation != "apply" || r.Kind != "request" {
		t.Fatalf("the request is %+v", r)
	}
}

// A create is conditional on no version, and says so; a slot the grant names is kept.
func TestAScopedWriteWithNoVersionSaysSo(t *testing.T) {
	c := &scoped{answer: appliedAns}
	req := scopedRequest()
	req.ExpectedFrom = []controller.TargetVersion{{ResourceRef: "sim.thing:OTHER", VersionToken: "v9"}, {ResourceRef: "sim.thing:T1"}}
	req.SlotKey = "slot_1"
	got := bridge.ConnectorDispatcher{Table: scopedTable(t), Scope: c.scope}.Dispatch(context.Background(), req)
	if len(c.applied) != 1 || c.applied[0].ExpectedVersion != bridge.NoVersion || c.applied[0].SlotKey != "slot_1" || got.Class != controller.TransportAck2xx {
		t.Fatalf("got %+v after %+v", got, c.applied)
	}
}

// INV-07, AGENT-21: the answer decides. A report that means something else is dropped whole; one that means the same names the class, the raw code and the collision.
func TestTheReportNeverMovesTheAnswer(t *testing.T) {
	for name, c := range map[string]struct {
		answer, class, raw string
		collision          bool
		want               controller.TransportResult
		state              controller.ExecutionState
	}{
		"applied, reported as a duplicate":     {appliedAns, string(controller.TransportDuplicate409), "200:REPLAY", false, controller.TransportResult{Class: controller.TransportDuplicate409, ExternalAck: "r-1", RawCode: "200:REPLAY"}, controller.StateAcknowledged},
		"applied, reported as refused":         {appliedAns, string(controller.TransportRejected4xx), "400", true, controller.TransportResult{Class: controller.TransportAck2xx, ExternalAck: "r-1"}, controller.StateAcknowledged},
		"refused, reported as a collision":     {refusedAns, string(controller.TransportRejected4xx), "409:IDEMPOTENCY_CONFLICT", true, controller.TransportResult{Class: controller.TransportRejected4xx, RawCode: "409:IDEMPOTENCY_CONFLICT", KeyCollision: true}, controller.StateRejectedByTarget},
		"refused, reported as a duplicate":     {refusedAns, string(controller.TransportDuplicateCreate), "412", true, controller.TransportResult{Class: controller.TransportDuplicateCreate, RawCode: "412"}, controller.StateRejectedByTarget},
		"refused, reported as a defect":        {refusedAns, string(controller.TransportDefect), "MISSING_PARAMETER", false, controller.TransportResult{Class: controller.TransportDefect, RawCode: "MISSING_PARAMETER"}, controller.StateFailedTerminal},
		"refused, reported as acknowledged":    {refusedAns, string(controller.TransportAck2xx), "200", false, controller.TransportResult{Class: controller.TransportRejected4xx, RawCode: "NOT_ALLOWED"}, controller.StateRejectedByTarget},
		"stale":                                {staleAns, string(controller.TransportVersionConflict), "409:VERSION_MISMATCH", false, controller.TransportResult{Class: controller.TransportVersionConflict, RawCode: "409:VERSION_MISMATCH"}, controller.StateRejectedStaleVersion},
		"stale, reported as acknowledged":      {staleAns, string(controller.TransportAck2xx), "200", false, controller.TransportResult{Class: controller.TransportVersionConflict}, controller.StateRejectedStaleVersion},
		"unknown, reported as a timeout":       {silentAns, string(controller.TransportTimeout), "", false, controller.TransportResult{Class: controller.TransportTimeout}, controller.StateOutcomeUnknown},
		"unknown, reported as refused":         {silentAns, string(controller.TransportRejected4xx), "400", true, controller.TransportResult{Class: controller.TransportNoResponse}, controller.StateOutcomeUnknown},
		"unknown, reported as acknowledged":    {silentAns, string(controller.TransportAck2xx), "200:PENDING", false, controller.TransportResult{Class: controller.TransportAck2xx, RawCode: "200:PENDING"}, controller.StateOutcomeUnknown},
		"not an answer, reported acknowledged": {`{}`, string(controller.TransportAck2xx), "200", false, controller.TransportResult{Class: controller.TransportAck2xx, RawCode: "200"}, controller.StateOutcomeUnknown},
		"a class nobody knows":                 {appliedAns, "SOMETHING", "200", false, controller.TransportResult{Class: controller.TransportAck2xx, ExternalAck: "r-1"}, controller.StateAcknowledged},
		"a raw code that is free text":         {appliedAns, string(controller.TransportAck2xx), "ok: <b>", false, controller.TransportResult{Class: controller.TransportAck2xx, ExternalAck: "r-1"}, controller.StateAcknowledged},
		"a raw code that is too long":          {appliedAns, string(controller.TransportAck2xx), strings.Repeat("A", 65), false, controller.TransportResult{Class: controller.TransportAck2xx, ExternalAck: "r-1"}, controller.StateAcknowledged},
	} {
		s := &scoped{answer: c.answer, class: c.class, raw: c.raw, collision: c.collision}
		got := bridge.ConnectorDispatcher{Table: scopedTable(t), Scope: s.scope}.Dispatch(context.Background(), scopedRequest())
		if got != c.want || controller.Classify(got) != c.state {
			t.Errorf("%s: got %+v (%s), want %+v (%s)", name, got, controller.Classify(got), c.want, c.state)
		}
	}
}

// REQ-CAP-002, INV-03: a request that cannot be written whole never reaches the connector.
func TestAScopedWriteThatIsNotWholeIsNotSent(t *testing.T) {
	for name, c := range map[string]struct {
		change func(*controller.DispatchRequest)
		raw    string
	}{
		"no target":         {func(r *controller.DispatchRequest) { r.TargetRef = "" }, "NO_ADAPTER_FOR_CAPABILITY"},
		"no key":            {func(r *controller.DispatchRequest) { r.IdempotencyKey = "" }, "NO_ADAPTER_FOR_CAPABILITY"},
		"no tenant":         {func(r *controller.DispatchRequest) { r.TenantID = "" }, "NO_ADAPTER_FOR_CAPABILITY"},
		"no principal":      {func(r *controller.DispatchRequest) { r.PrincipalID = "" }, "NO_ADAPTER_FOR_CAPABILITY"},
		"no descriptor":     {func(r *controller.DispatchRequest) { r.CapabilityID = "x.cap.other" }, "NO_ADAPTER_FOR_CAPABILITY"},
		"unknown parameter": {func(r *controller.DispatchRequest) { r.Params["extra"] = "1" }, "UNKNOWN_PARAMETER"},
		"not UTF-8":         {func(r *controller.DispatchRequest) { r.Params["note"] = "a\xff" }, "PARAMETER_NOT_ENCODABLE"},
		"a list":            {func(r *controller.DispatchRequest) { r.Params["note"] = []string{"a"} }, "PARAMETER_NOT_ENCODABLE"},
		"two versions": {func(r *controller.DispatchRequest) { // which one the write is conditional on would be a guess
			r.ExpectedFrom = []controller.TargetVersion{{ResourceRef: r.TargetRef, VersionToken: "v1"}, {ResourceRef: r.TargetRef, VersionToken: "v2"}}
		}, "TWO_EXPECTED_VERSIONS"},
		"an object": {func(r *controller.DispatchRequest) { r.Params["note"] = map[string]any{} }, "PARAMETER_NOT_ENCODABLE"},
	} {
		s := &scoped{answer: appliedAns}
		req := scopedRequest()
		c.change(&req)
		got := bridge.ConnectorDispatcher{Table: scopedTable(t), Scope: s.scope}.Dispatch(context.Background(), req)
		if got.Class != controller.TransportDefect || got.RawCode != c.raw || len(s.applied) != 0 {
			t.Errorf("%s: got %+v after %d writes, want the defect %s and none", name, got, len(s.applied), c.raw)
		}
	}
	none := func(string, string, map[string]wireValue, time.Duration) bridge.ScopedConnector { return nil }
	for name, d := range map[string]bridge.ConnectorDispatcher{"no table": {Scope: (&scoped{}).scope}, "no connector": {Table: scopedTable(t), Scope: none}} {
		if got := d.Dispatch(context.Background(), scopedRequest()); got.Class != controller.TransportDefect {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

func scopedGrant() controller.Grant {
	return controller.Grant{TenantID: "ten_a", PrincipalID: "usr_a", TargetRef: "sim.thing:T1"}
}

func scopedStep() controller.PlanStep {
	return controller.PlanStep{CapabilityID: "x.cap.make", ConnectorRef: "x_system", Params: map[string]any{"subject": "sim.thing:T1"}}
}

func facts(kv ...string) map[string]contracts.ActionConnectorV1ReadStateResponseStateValue {
	m := map[string]contracts.ActionConnectorV1ReadStateResponseStateValue{}
	for i := 0; i < len(kv); i += 2 {
		m[kv[i]] = contracts.ActionConnectorV1ReadStateResponseStateValue(kv[i+1])
	}
	return m
}

// REQ-EXE-003 (EXE-16): every declared read is judged, the changed ones are named in the pack's words and order, and the version the write is conditional on goes to the dispatcher.
func TestAScopedRevalidationJudgesEveryDeclaredRead(t *testing.T) {
	same, diff := `"unchanged"`, `"changed"`
	unread := map[string][]string{"make": {"owner"}}
	for name, c := range map[string]struct {
		state   map[string]contracts.ActionConnectorV1ReadStateResponseStateValue
		version string
		unread  map[string][]string
		want    controller.Revalidation
		failed  bool
	}{
		"all unchanged": {state: facts("thing_status", same, "open_things", same), version: "v3", unread: unread,
			want: controller.Revalidation{Passed: true, ExpectedFrom: []controller.TargetVersion{{ResourceRef: "sim.thing:T1", Source: "x_system", VersionToken: "v3"}}}},
		"conditional on none":   {state: facts("thing_status", same, "open_things", same), version: bridge.NoVersion, unread: unread, want: controller.Revalidation{Passed: true}},
		"one changed":           {state: facts("thing_status", same, "open_things", diff), version: "v3", unread: unread, want: controller.Revalidation{ChangedFacts: []string{"open_things"}}},
		"two changed, in order": {state: facts("open_things", diff, "thing_status", diff), version: "v3", unread: unread, want: controller.Revalidation{ChangedFacts: []string{"thing.status", "open_things"}}},
		"a change nobody declared": {state: facts("thing_status", same, "open_things", same, "same_request", diff, "b_other", diff), version: "v3", unread: unread,
			want: controller.Revalidation{ChangedFacts: []string{"b_other", "same_request"}}},
		"a change of a read that is not made": {state: facts("thing_status", diff, "open_things", same, "owner", diff), version: "v3", unread: unread,
			want: controller.Revalidation{ChangedFacts: []string{"thing.status", "owner"}}},
		"another word nobody declared": {state: facts("thing_status", same, "open_things", same, "note", `"anything"`), version: bridge.NoVersion, unread: unread, want: controller.Revalidation{Passed: true}},
		"a read nobody lists":          {state: facts("thing_status", same, "open_things", same), version: "v3", failed: true},
		"a fact that is not there":     {state: facts("thing_status", same), version: "v3", unread: unread, failed: true},
		"a value that is not one":      {state: facts("thing_status", same, "open_things", `"maybe"`), version: "v3", unread: unread, failed: true},
		"a value of another type":      {state: facts("thing_status", same, "open_things", `true`), version: "v3", unread: unread, failed: true},
		"a null value":                 {state: facts("thing_status", same, "open_things", `null`), version: "v3", unread: unread, failed: true},
		"nothing left to judge":        {state: facts(), version: "v3", unread: map[string][]string{"make": {"thing.status", "open_things", "owner"}}, failed: true},
		"no version":                   {state: facts("thing_status", same, "open_things", same), unread: unread, failed: true},
		"unread for another command":   {state: facts("thing_status", same, "open_things", same), version: "v3", unread: map[string][]string{"other": {"owner"}}, failed: true},
	} {
		s := &scoped{state: c.state, version: c.version}
		got, err := bridge.ConnectorRevalidator{Table: scopedTable(t), Scope: s.scope, Unread: c.unread}.Revalidate(context.Background(), scopedGrant(), scopedStep())
		if (err != nil) != c.failed || !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %+v, %v; want %+v, error %t", name, got, err, c.want, c.failed)
		}
		if len(s.reads) != 1 || s.principal != "usr_a" || s.command != "make" || s.reads[0].SubjectRef != "sim.thing:T1" || s.reads[0].TenantId != "ten_a" {
			t.Errorf("%s: the read was %+v as %s for %s", name, s.reads, s.principal, s.command)
		}
	}
}

// Whatever keeps the read from being made is an error, so the grant is void and never passed (INV-17).
func TestAScopedRevalidationThatCannotReadIsAnError(t *testing.T) {
	ok := func() *scoped {
		return &scoped{version: "v1", state: facts("thing_status", `"unchanged"`, "open_things", `"unchanged"`)}
	}
	unread := map[string][]string{"make": {"owner"}}
	table := scopedTable(t)
	failing := ok()
	failing.readErr = errors.New("SYNTHETIC outage")
	for name, c := range map[string]struct {
		r controller.Revalidator
		g func(*controller.Grant)
		s func(*controller.PlanStep)
	}{
		"no table":     {r: bridge.ConnectorRevalidator{Scope: ok().scope, Unread: unread}},
		"no connector": {r: bridge.ConnectorRevalidator{Table: table, Unread: unread, Scope: func(string, string, map[string]wireValue, time.Duration) bridge.ScopedConnector { return nil }}},
		"read failed":  {r: bridge.ConnectorRevalidator{Table: table, Unread: unread, Scope: failing.scope}},
		"no tenant":    {g: func(g *controller.Grant) { g.TenantID = "" }}, "no principal": {g: func(g *controller.Grant) { g.PrincipalID = "" }}, "no target": {g: func(g *controller.Grant) { g.TargetRef = "" }},
		"no descriptor":      {s: func(s *controller.PlanStep) { s.CapabilityID = "x.cap.other" }},
		"no declared read":   {s: func(s *controller.PlanStep) { s.CapabilityID, s.Params = "x.cap.blind", nil }},
		"another comparison": {s: func(s *controller.PlanStep) { s.CapabilityID, s.Params = "x.cap.set", nil }},
		"unknown parameter":  {s: func(s *controller.PlanStep) { s.Params["extra"] = "1" }},
		"not UTF-8":          {s: func(s *controller.PlanStep) { s.Params["note"] = "\xff" }},
	} {
		if c.r == nil {
			c.r = bridge.ConnectorRevalidator{Table: table, Unread: unread, Scope: ok().scope}
		}
		g, step := scopedGrant(), scopedStep()
		if c.g != nil {
			c.g(&g)
		}
		if c.s != nil {
			c.s(&step)
		}
		if got, err := c.r.Revalidate(context.Background(), g, step); err == nil || got.Passed || got.ExpectedFrom != nil {
			t.Errorf("%s: got %+v, %v; want an error", name, got, err)
		}
	}
}
