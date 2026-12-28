package main

// EXE-16 (A1893, A2048; REQ-EXE-003, REQ-EXE-011, REQ-CAP-002, REQ-TRU-010; INV-03, INV-07, INV-14, INV-19, AGENT-02): the steps that carry a matter to a person are the ones the served pack binds,
// by its archetype and its connector binding. What a pack does not bind is refused and nothing is sent. The packs are the shipped ones and SYNTHETIC variants of them.

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/casesource"
	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpack"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/packdoc"
	"github.com/Noemai-org/noema/services/core/trust/packset"
)

// variant is the shipped pack after the change.
func variant(t *testing.T, change func(doc map[string]any)) []byte {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal(tiVerified(t).Pack, &doc); err != nil {
		t.Fatal(err)
	}
	change(doc)
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func capabilityIn(t *testing.T, doc map[string]any, id string) map[string]any {
	t.Helper()
	for _, c := range doc["capabilities"].([]any) {
		if c := c.(map[string]any); c["capability_id"] == id {
			return c
		}
	}
	t.Fatalf("the pack has no %s", id)
	return nil
}

// unboundFrom removes the capability's connector binding.
func unboundFrom(t *testing.T, id string) []byte {
	return variant(t, func(doc map[string]any) { delete(capabilityIn(t, doc, id), "adapter_binding") })
}

func caseSourceEnv(source string) Env {
	return Env{Getenv: func(k string) string { return map[string]string{EnvEvidenceSourceCase: source}[k] }}
}

// routeWith is the shipped pack with its route capability changed.
func routeWith(t *testing.T, change func(c map[string]any)) []byte {
	return variant(t, func(doc map[string]any) { change(capabilityIn(t, doc, tstRoute)) })
}

// withArchetypes replaces the pack's archetype bindings.
func withArchetypes(t *testing.T, change func([]any) []any) []byte {
	return variant(t, func(doc map[string]any) { doc["archetype_bindings"] = change(doc["archetype_bindings"].([]any)) })
}

func withoutArchetype(t *testing.T, kind packdoc.Archetype) []byte {
	return withArchetypes(t, func(b []any) []any {
		return slices.DeleteFunc(b, func(e any) bool { return e.(map[string]any)["archetype"] == string(kind) })
	})
}

// swapped gives the capability of each of the two archetypes to the other: the ids are the same, the pack's word about them is not.
func swapped(t *testing.T, a, b packdoc.Archetype) []byte {
	return withArchetypes(t, func(all []any) []any {
		for _, e := range all {
			switch e := e.(map[string]any); e["archetype"] {
			case string(a):
				e["archetype"] = string(b)
			case string(b):
				e["archetype"] = string(a)
			}
		}
		return all
	})
}

// countingTarget is a SYNTHETIC target that counts every request and answers 500 to it.
func countingTarget(t *testing.T) (Env, *atomic.Int32) {
	t.Helper()
	n := &atomic.Int32{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { n.Add(1); w.WriteHeader(http.StatusInternalServerError) }))
	t.Cleanup(srv.Close)
	return caseEnv(t, map[string]string{casesource.EnvURL: srv.URL, casesource.EnvExecutionTokenFile: caseToken(t), EnvEvidenceSourceCase: packCaseSource(t)}), n
}

// composedSeams is the two seams as the process builds them: the case seams, with the binding check of the served packs in front of the dispatcher.
func composedSeams(t *testing.T, env Env, raw []byte) (controller.Dispatcher, controller.Revalidator) {
	t.Helper()
	src := packOf(t, raw)
	s, gaps, err := completeCaseSeams(env, src, nil, clock.System{}, writePathSeams{})
	if err != nil || len(gaps) != 0 {
		t.Fatalf("seams: %v %v", gaps, err)
	}
	p, err := src(env)
	if err != nil {
		t.Fatal(err)
	}
	out, err := writePathDispatcherOf(s.Dispatcher, []*trustpack.Pack{p})
	if err != nil {
		t.Fatal(err)
	}
	return out, s.Revalidator
}

func stepOf(capability string) (controller.DispatchRequest, controller.PlanStep, controller.Grant) {
	params := map[string]any{tstCreate: map[string]any{"transaction_ref": "syn.transaction:TX1", "reason_code": "R", "created_by_intent": "int_1@1", "epoch": int64(1)},
		tstRoute: map[string]any{"case_id": "case_1", "owner_queue": "q"}, tstEvidence: map[string]any{"case_id": "case_1", "payload": "p"}, tstComplaint: map[string]any{"case_id": "case_1"}}[capability].(map[string]any)
	g := controller.Grant{TenantID: "ten_aa", GrantID: "grt_1", PrincipalID: "usr_1", TargetRef: "syn.transaction:TX1"}
	return controller.DispatchRequest{TenantID: "ten_aa", GrantID: "grt_1", PrincipalID: "usr_1", TargetRef: "syn.transaction:TX1", IdempotencyKey: "idk_v1_a", Attempt: 1, CapabilityID: capability, TimeoutMS: 1000,
		Params: params, ExpectedFrom: []controller.TargetVersion{{ResourceRef: "syn.transaction:TX1", Source: "syn", VersionToken: "v1"}}}, controller.PlanStep{CapabilityID: capability, Params: params}, g
}

// The complaint capability has no adapter_binding and gets none: a regulatory write that cannot be undone and that Outcome cannot read back (DEBT-UND-15-1). The composed core refuses it twice before any
// request: the plan step says that no adapter exists (E5) and the binding check refuses the dispatch (E9). This held before the per-capability switch was retired and holds after.
func TestTheComplaintIsRefusedByTheComposedCoreAndNothingIsSent(t *testing.T) {
	t.Parallel()
	var ds []contracts.CapabilityDescriptorV3
	if err := json.Unmarshal(packField(t, wpPackBytes(t), "capabilities"), &ds); err != nil {
		t.Fatal(err)
	}
	facts, err := stepFactsFromDescriptors(ds)
	if err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]bool{tstComplaint: false, tstCreate: true} {
		if f, err := facts.StepFacts(context.Background(), id); err != nil || f.AdapterExists != want {
			t.Errorf("%s: adapter exists %v, %v; want %v", id, f.AdapterExists, err, want)
		}
	}
	env, sent := countingTarget(t)
	out, _ := composedSeams(t, env, wpPackBytes(t))
	req, _, _ := stepOf(tstComplaint)
	if got := out.Dispatch(endCtx(t), req); got.Class != controller.TransportDefect || got.RawCode != "NO_ADAPTER_FOR_CAPABILITY" || sent.Load() != 0 {
		t.Errorf("the complaint: %+v, %d requests; want a defect NO_ADAPTER_FOR_CAPABILITY and none", got, sent.Load())
	}
}

func packField(t *testing.T, raw []byte, field string) json.RawMessage {
	t.Helper()
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	return doc[field]
}

// Without the binding check in front, the case seams themselves have no path for it either, and E7 passes nothing: no code holds a mapping of its own.
func TestACapabilityThePackDoesNotBindHasNoPathInTheCaseSeams(t *testing.T) {
	t.Parallel()
	for _, capability := range []string{tstCreate, tstRoute, tstEvidence, tstComplaint} {
		raw := wpPackBytes(t)
		if capability != tstComplaint {
			raw = unboundFrom(t, capability)
		}
		env, sent := countingTarget(t)
		s, _, err := completeCaseSeams(env, packOf(t, raw), nil, clock.System{}, writePathSeams{})
		if err != nil {
			t.Fatal(err)
		}
		req, step, g := stepOf(capability)
		if got := s.Dispatcher.Dispatch(endCtx(t), req); got.Class != controller.TransportDefect || got.RawCode != "NO_ADAPTER_FOR_CAPABILITY" {
			t.Errorf("%s: %+v; want a defect NO_ADAPTER_FOR_CAPABILITY", capability, got)
		}
		if got, err := s.Revalidator.Revalidate(endCtx(t), g, step); err == nil || got.Passed {
			t.Errorf("%s: revalidated %+v, %v; want an error", capability, got, err)
		}
		if sent.Load() != 0 {
			t.Errorf("%s: %d requests were sent", capability, sent.Load())
		}
	}
}

// The case settings without the name of the evidence source are a named gap and no seams: a binding belongs to a system.
func TestTheCaseSeamsNeedTheNameOfTheCaseSource(t *testing.T) {
	t.Parallel()
	env := caseEnv(t, map[string]string{casesource.EnvURL: "http://case.invalid:8080", casesource.EnvExecutionTokenFile: caseToken(t)})
	s, gaps, err := completeCaseSeams(env, wpPack(t), nil, clock.System{}, writePathSeams{})
	if err != nil || !slices.Equal(gaps, []string{"execution: " + EnvEvidenceSourceCase + " missing"}) || s.Dispatcher != nil || s.Revalidator != nil {
		t.Errorf("%+v %v %v", s, gaps, err)
	}
}

// INV-19: one case system has one connector, and two served packs that say different things of one capability stop the build.
func TestServedPacksThatDisagreeAboutTheCaseSystemStopTheBuild(t *testing.T) {
	t.Parallel()
	env, _ := countingTarget(t)
	other := variant(t, func(doc map[string]any) {
		capabilityIn(t, doc, tstRoute)["adapter_binding"].(map[string]any)["connector_ref"] = "syn_other_system"
	})
	if _, _, err := completeCaseSeams(env, packOf(t, other), nil, clock.System{}, writePathSeams{}); !errors.Is(err, errCaseConnectors) {
		t.Errorf("two connectors of one system: %v", err)
	}
	command := variant(t, func(doc map[string]any) {
		capabilityIn(t, doc, tstRoute)["adapter_binding"].(map[string]any)["command"] = "append_evidence"
	})
	if _, _, err := completeCaseSeams(env, packOf(t, command), map[string]packset.Set{"ten_aa": realSet(t)}, clock.System{}, writePathSeams{}); err == nil {
		t.Error("two packs bind one capability to two commands and the core was built")
	}
}

// The bindings of the case system are its own writes: not a governed one, not another system's, not a prohibited one, and not one that says nowhere where it is read back.
func TestTheCaseBindingsHoldOnlyTheCaseSystemsOwnWrites(t *testing.T) {
	t.Parallel()
	read := func(raw []byte) (ds []contracts.CapabilityDescriptorV3) {
		if err := json.Unmarshal(packField(t, raw, "capabilities"), &ds); err != nil {
			t.Fatal(err)
		}
		return ds
	}
	for name, tc := range map[string]struct {
		change func(d *contracts.CapabilityDescriptorV3)
		bound  bool
	}{
		"as shipped":     {func(*contracts.CapabilityDescriptorV3) {}, true},
		"prohibited":     {func(d *contracts.CapabilityDescriptorV3) { d.Prohibited = true }, false},
		"another source": {func(d *contracts.CapabilityDescriptorV3) { d.Verification.Source = "syn.src.other" }, false},
		"no read-back":   {func(d *contracts.CapabilityDescriptorV3) { d.Verification = nil }, false},
		"governed": {func(d *contracts.CapabilityDescriptorV3) {
			d.GovernedWrite = &contracts.CapabilityDescriptorV3GovernedWrite{}
		}, false},
	} {
		ds := read(wpPackBytes(t))
		for i := range ds {
			if string(ds[i].CapabilityId) == tstRoute {
				tc.change(&ds[i])
			}
		}
		table, err := caseBindings(ds, packCaseSource(t))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		_, err = table.Resolve(tstRoute, map[string]any{"case_id": "case_1", "owner_queue": "q"})
		if (err == nil) != tc.bound {
			t.Errorf("%s: resolved with %v, want bound %v", name, err, tc.bound)
		}
		for _, governed := range []string{firstPackID("cap.reverse_failed_debit"), tstComplaint} {
			if _, err := table.Resolve(governed, map[string]any{}); err == nil {
				t.Errorf("%s: %s is in the case system's table", name, governed)
			}
		}
	}
}

// ---- the archetypes ----

func TestTheStepsAreTheCapabilitiesThePackBindsAndComeTogetherOrNotAtAll(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		pack []byte
		want stepCapabilities
	}{
		"the shipped pack":               {wpPackBytes(t), tstSteps},
		"route and evidence swapped":     {swapped(t, packdoc.RouteWorkItem, packdoc.AppendEvidence), stepCapabilities{Create: tstCreate, Route: tstEvidence, Evidence: tstRoute}},
		"no create":                      {withoutArchetype(t, packdoc.CreateWorkItem), stepCapabilities{}},
		"no route":                       {withoutArchetype(t, packdoc.RouteWorkItem), stepCapabilities{}},
		"no evidence":                    {withoutArchetype(t, packdoc.AppendEvidence), stepCapabilities{}},
		"create has no connector":        {unboundFrom(t, tstCreate), stepCapabilities{}},
		"route has no connector":         {unboundFrom(t, tstRoute), stepCapabilities{}},
		"evidence has no connector":      {unboundFrom(t, tstEvidence), stepCapabilities{}},
		"a handoff in place of a create": {declaring(t, wpPackBytes(t), "Done"), stepCapabilities{}},
		// A binding is not enough: the case connector carries only the writes of its own system that are not governed or prohibited, and the create would run before the first refusal.
		"route is read back elsewhere": {routeWith(t, func(c map[string]any) { c["verification"].(map[string]any)["source"] = "syn.src.other" }), stepCapabilities{}},
		"route is prohibited":          {routeWith(t, func(c map[string]any) { c["prohibited"] = true }), stepCapabilities{}},
	} {
		if got, err := stepCapabilitiesOf(caseSourceEnv(packCaseSource(t)), tc.pack); err != nil || got != tc.want {
			t.Errorf("%s: %+v, %v; want %+v", name, got, err, tc.want)
		}
	}
	twice := withArchetypes(t, func(b []any) []any { return append(b, b[0]) })
	if got, err := stepCapabilitiesOf(caseSourceEnv(packCaseSource(t)), twice); err == nil || got != (stepCapabilities{}) {
		t.Errorf("a binding given twice: %+v, %v", got, err)
	}
	if _, err := stepCapabilitiesOf(caseSourceEnv(packCaseSource(t)), []byte("{")); err == nil {
		t.Error("an unreadable pack gave capabilities")
	}
	for _, source := range []string{"", "syn.src.other"} { // the deployment names no case system, or one that is not the pack's: there is no connector for any step
		if got, err := stepCapabilitiesOf(caseSourceEnv(source), wpPackBytes(t)); err != nil || got != (stepCapabilities{}) {
			t.Errorf("case source %q: %+v, %v; want none", source, got, err)
		}
	}
}

func TestAPackThatDoesNotBindTheStepsStartsNothingAndSaysSo(t *testing.T) {
	t.Parallel()
	late := &lateEscalation{}
	logger, buf := plugLog()
	tr := &stepStub{res: allow()}
	plugEscalationStarter(late, plannedSteps{trust: tr}, noWorkflowClient{}, &WorkerConfig{TaskQueue: "q", ActivityTimeout: time.Second}, nil, logger)
	if late.impl != nil || !strings.Contains(buf.String(), `"part":"steps_not_bound"`) {
		t.Errorf("plugged %v, said %q", late.impl, buf.String())
	}
	if err := late.Start(escCtx(t), startSession, startReq()); !errors.Is(err, ErrEscalationNotReady) || len(tr.reqs) != 0 {
		t.Errorf("err %v, Trust asked %d times; want a refusal and none", err, len(tr.reqs))
	}
	st := &starterStub{}
	if err := (escalationStart{trust: tr, starter: st, timeout: time.Minute}).Start(escCtx(t), startSession, startReq()); err == nil || len(tr.reqs) != 0 || len(st.got) != 0 {
		t.Errorf("a start with no capability: %v, Trust asked %d times, started %d", err, len(tr.reqs), len(st.got))
	}
}

func TestTheIssuersAskForTheCapabilitiesOfThePackAndForNoneWithoutOne(t *testing.T) {
	dir := t.TempDir()
	putPublicKey(t, dir)
	p := goodStepParts(t, dir)
	tr := &stepStub{res: allow()}
	p.Trust, p.Capabilities = tr, stepCapabilities{Create: "syn.cap.a", Route: "syn.cap.b", Evidence: "syn.cap.c"}
	acts, err := stepActivities(p)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := acts.IssueRouteGrant(escCtx(t), routeReq()); err != nil {
		t.Fatal(err)
	}
	if _, err := acts.IssueEvidenceGrant(escCtx(t), routeReq()); err != nil {
		t.Fatal(err)
	}
	if len(tr.reqs) != 2 || tr.reqs[0].CapabilityID != "syn.cap.b" || tr.reqs[1].CapabilityID != "syn.cap.c" {
		t.Fatalf("Trust was asked %+v", tr.reqs)
	}
	p.Capabilities = stepCapabilities{}
	if acts, err = stepActivities(p); err != nil {
		t.Fatal(err)
	}
	if _, err := acts.IssueRouteGrant(escCtx(t), routeReq()); !errors.Is(err, ErrRouteGrantRefused) {
		t.Errorf("a route with no capability: %v", err)
	}
	if _, err := acts.IssueEvidenceGrant(escCtx(t), routeReq()); err == nil {
		t.Error("evidence with no capability was granted")
	}
	if len(tr.reqs) != 2 {
		t.Errorf("Trust was asked %d times, want 2", len(tr.reqs))
	}
}

func TestTheDeliverersAreTheWorkItemCreatesOfEveryServedPack(t *testing.T) { // A1893, A2048
	raw := wpPackBytes(t)
	for name, tc := range map[string]struct {
		packs [][]byte
		want  []string
	}{
		"the shipped pack":                {[][]byte{raw}, []string{tstCreate}},
		"twice the same":                  {[][]byte{raw, raw}, []string{tstCreate}},
		"another capability by its word":  {[][]byte{swapped(t, packdoc.CreateWorkItem, packdoc.RouteWorkItem)}, []string{tstRoute}},
		"a pack that binds no create":     {[][]byte{withoutArchetype(t, packdoc.CreateWorkItem)}, nil},
		"a handoff is not proved by this": {[][]byte{declaring(t, raw, "Done")}, nil},
		"no pack":                         {nil, nil},
	} {
		if got, err := deliverersOf(tc.packs); err != nil || !slices.Equal(got, tc.want) {
			t.Errorf("%s: %v, %v; want %v", name, got, err, tc.want)
		}
	}
	for name, other := range map[string][]byte{"another archetype": swapped(t, packdoc.CreateWorkItem, packdoc.RouteWorkItem), "no archetype": withoutArchetype(t, packdoc.CreateWorkItem)} {
		for _, packs := range [][][]byte{{raw, other}, {other, raw}} { // INV-19, in either order
			if got, err := deliverersOf(packs); !errors.Is(err, errArchetypeConflict) || got != nil {
				t.Errorf("%s: %v, %v; want errArchetypeConflict", name, got, err)
			}
		}
	}
	env := caseEnv(t, nil)
	if got, err := deliverersOfServed(env, nil, map[string]packset.Set{"ten_aa": realSet(t)})(); err != nil || !slices.Equal(got, []string{tstCreate}) {
		t.Errorf("the served set: %v, %v", got, err)
	}
}

func TestTheFollowUpOfAVerificationIsTheCapabilityThePackBindsToTheRoute(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		pack  []byte
		route string
	}{"the shipped pack": {wpPackBytes(t), tstRoute}, "another capability by its word": {swapped(t, packdoc.RouteWorkItem, packdoc.AppendEvidence), tstEvidence}, "none": {withoutArchetype(t, packdoc.RouteWorkItem), ""}} {
		o, err := newPackOutcomes(tc.pack)
		if err != nil {
			t.Fatal(err)
		}
		for _, id := range []string{tstCreate, tstRoute, tstEvidence, tstComplaint} {
			if got, err := o.For(context.Background(), "ten_aa", id); err != nil || got.Capability.FollowUp != (id == tc.route) {
				t.Errorf("%s: %s is a follow-up %v, %v", name, id, got.Capability.FollowUp, err)
			}
		}
	}
	if _, err := newPackOutcomes(withArchetypes(t, func(b []any) []any { return append(b, b[0]) })); err == nil {
		t.Error("a pack that binds an archetype twice was accepted")
	}
}

// INV-11, INV-12, A1313: a row of another tenant, principal or subject makes the read an error at E7, through the composed seam. Nothing passes and nothing is written.
func TestTheComposedRevalidationRefusesAnotherOwnersCase(t *testing.T) {
	t.Parallel()
	url, writes := statusTarget(t, "ROUTED")
	env := caseEnv(t, map[string]string{casesource.EnvURL: url, casesource.EnvExecutionTokenFile: caseToken(t), EnvEvidenceSourceCase: packCaseSource(t)})
	s, _, err := completeCaseSeams(env, packOf(t, declaring(t, wpPackBytes(t), "ROUTED")), nil, clock.System{}, writePathSeams{})
	if err != nil {
		t.Fatal(err)
	}
	for name, tc := range map[string]struct {
		change func(*controller.Grant, map[string]any)
		passes bool
	}{
		"its own":           {func(*controller.Grant, map[string]any) {}, true},
		"another tenant":    {func(g *controller.Grant, _ map[string]any) { g.TenantID = "ten_bb" }, false},
		"another principal": {func(g *controller.Grant, _ map[string]any) { g.PrincipalID = "usr_2" }, false},
		"another subject": {func(g *controller.Grant, p map[string]any) {
			g.TargetRef, p["transaction_ref"] = "syn.transaction:TX2", "syn.transaction:TX2"
		}, false},
		"a subject that is not the grant's": {func(g *controller.Grant, _ map[string]any) { g.TargetRef = "syn.transaction:TX2" }, false},
	} {
		_, step, g := stepOf(tstCreate)
		tc.change(&g, step.Params)
		got, err := s.Revalidator.Revalidate(endCtx(t), g, step)
		if got.Passed != tc.passes || (err == nil) != tc.passes {
			t.Errorf("%s: %+v, %v; want passed %v", name, got, err, tc.passes)
		}
	}
	if writes.Load() != 0 {
		t.Errorf("%d writes", writes.Load())
	}
}
