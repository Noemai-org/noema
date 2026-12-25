package main

// A2158, OD-P-313 (PERD 27.2; REQ-EXE-005, REQ-CAP-001; INV-02, INV-03, INV-07, INV-12, INV-19, AGENT-08): the reason in the key of a logged reference is the reason of the case it is logged on, read
// from the case record in the evidence the decision sealed. The world is that of EC-X15 (mem01_world_test.go says what is real): the whole Trust service, the Recorder, the Execution Controller and
// the case target. The shipped pack does not let a reference be logged, so these tests change a copy of it: they plan, bind and permit the step as a step of the handoff. All data is SYNTHETIC.

import (
	"encoding/json"
	"errors"
	"maps"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/execution/planner"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust/intakesources"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/platform/packload"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/record/reconstruct"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

func edited(t *testing.T, raw []byte, change func(map[string]any)) []byte {
	t.Helper()
	var doc map[string]any
	memNoErr(t, "decode", json.Unmarshal(raw, &doc))
	change(doc)
	out, err := json.Marshal(doc)
	memNoErr(t, "encode", err)
	return out
}

// referenceStep is a copy of the pack in which the logged reference is a step of the handoff: it is bound to the connector, it is planned after the case is opened, it needs no confirmation of its own and it may go
// out while the state is not known.
func referenceStep(t *testing.T) func(*packload.Pack) {
	return func(v *packload.Pack) {
		id := packCap(t, v.Pack, logsReference)
		v.Pack = edited(t, v.Pack, func(doc map[string]any) {
			capabilityIn(t, doc, id)["adapter_binding"] = map[string]any{"connector_ref": capabilityIn(t, doc, tstEvidence)["adapter_binding"].(map[string]any)["connector_ref"], "command": "log_complaint",
				"param_map": map[string]any{"case_id": "case_id"}}
			doc["handoff"].(map[string]any)["steps"] = []any{map[string]any{"capability_id": id}}
			rules := doc["policy"].(map[string]any)["rules"].([]any)
			for _, r := range rules {
				r := r.(map[string]any)
				if r["effect"] == "CONFIRM" && slices.Contains(r["applies_to"].([]any), any(id)) {
					r["condition"] = "false"
				}
			}
		})
		graph, own := map[string]any{}, map[string]any{}
		for path, raw := range v.ActionGraphs {
			var g map[string]any
			memNoErr(t, "graph", json.Unmarshal(raw, &g))
			for _, n := range g["nodes"].([]any) {
				if n := n.(map[string]any); n["capability_id"] == id {
					own = maps.Clone(n)
				}
			}
			if g["graph_id"] == firstPackID("graph.escalate") {
				g["path"], graph = path, g
			}
		}
		path := graph["path"].(string)
		delete(graph, "path")
		own["params"] = []any{map[string]any{"name": "case_id", "fact": "case_id"}}
		graph["nodes"] = append(graph["nodes"].([]any), own)
		graph["edges"] = append(graph["edges"].([]any), map[string]any{"node_id": own["node_id"], "depends_on": graph["roots"].([]any)[0], "condition": nil})
		raw, err := json.Marshal(graph)
		memNoErr(t, "graph", err)
		v.ActionGraphs = maps.Clone(v.ActionGraphs)
		v.ActionGraphs[path] = raw
		v.Limits = maps.Clone(v.Limits)
		for name, raw := range v.Limits {
			if _, _, err := trustLimitsOf(packload.Pack{Pack: v.Pack, Limits: map[string][]byte{name: raw}}); err == nil {
				v.Limits[name] = edited(t, raw, func(doc map[string]any) { doc["allowed_under_freeze"] = []any{id} })
			}
		}
	}
}

// refWorld is the world with one case opened by Noema's own first step.
type refWorld struct {
	*memWorld
	capability, caseID, disposition string
	seals                           int
}

func newRefWorld(t *testing.T) *refWorld {
	t.Helper()
	w := &refWorld{memWorld: newMemWorldOver(t, referenceStep(t)), capability: packCap(t, wpPackBytes(t), logsReference)}
	d, err := w.trust.Trust.Decide(orchestrator.WithTurnID(g2pCtx(t), memTurn), w.session, memIntent+"@1", orchestrator.EvidenceRef{SnapshotID: memSnapshot})
	memNoErr(t, "decide", err)
	w.disposition = d.ID
	r := w.decide(t, memCapability(), "")
	if r.Outcome != "ALLOW" || len(r.GrantIDs) != 1 {
		t.Fatalf("the opening step: %+v", r)
	}
	w.send(t, r.GrantIDs[0])
	held := w.target.state(t).Cases
	if len(held) != 1 {
		t.Fatalf("the target holds %d cases, want 1", len(held))
	}
	w.caseID = held[0].CaseID
	return w
}

func (w *refWorld) decide(t *testing.T, capability, caseID string) trustport.RouteResult {
	t.Helper()
	r, err := w.steps.DecideStep(g2pCtx(t), trustport.StepRequest{RouteRequest: trustport.RouteRequest{TenantID: memTenant, CorrelationID: memCorr, CaseID: caseID, CapabilityID: capability}, DispositionDecisionID: w.disposition})
	memNoErr(t, "decide the step", err)
	return r
}

func (w *refWorld) send(t *testing.T, grant string) string {
	t.Helper()
	run, err := w.acts.Executor.ExecuteGrant(g2pCtx(t), memTenant, grant)
	memNoErr(t, "dispatch", err)
	return run.State
}

// row is one row of the case list as the case system gives it, with the reason (none when nil).
func (w *refWorld) row(id string, reason any) map[string]any {
	r := map[string]any{"case_id": id, "transaction_ref": packResourceKind + ":" + memSubject, "status": "OPEN", "created_by_intent": memIntent, "owner_queue": g2pOpenQueue, "epoch": 1}
	if reason != nil {
		r["reason_code"] = reason
	}
	return r
}

func (w *refWorld) sealed(t *testing.T, rows ...any) {
	t.Helper()
	w.seals++
	w.seal(t, memSnapshot+string(rune('b'+w.seals)), memStart.Add(time.Duration(w.seals)*time.Millisecond), rows...)
}

func (w *refWorld) number(t *testing.T, q string, args ...any) int {
	t.Helper()
	var n int
	memNoErr(t, q, w.admin.QueryRow(g2pCtx(t), q, args...).Scan(&n))
	return n
}

func (w *refWorld) logged(t *testing.T) (committed int) {
	t.Helper()
	for _, c := range w.target.commands(t) {
		if c.Operation == "create_complaint" && c.Committed {
			committed++
		}
	}
	return committed
}

// keys are the keys of the logged references Execution has sent.
func (w *refWorld) keys(t *testing.T) (out []string) {
	t.Helper()
	rows, err := w.admin.Query(g2pCtx(t), `SELECT idempotency_key FROM idempotency_record WHERE tenant_id = $1 AND logical_action = $2 ORDER BY created_at`, memTenant, w.capability)
	memNoErr(t, "keys", err)
	defer rows.Close()
	for rows.Next() {
		var k string
		memNoErr(t, "key", rows.Scan(&k))
		out = append(out, k)
	}
	return out
}

func refKey(t *testing.T, capability, reason string) string {
	t.Helper()
	return crypto.IdempotencyKey(crypto.IdempotencyKeyFields{TenantID: memTenant, PrincipalID: memPrincipal, SubjectRef: memSubject, LogicalAction: capability, ReasonCode: reason, PolicyScope: firstPackID("pol"), LogicalResolutionEpoch: "1"})
}

// The case's reason is in the key, and it is not the one the message gives: the intent of this world asks a STATUS question, whose reason is another. A repeat of the step under a new grant makes no
// second write.
func TestALoggedReferenceIsKeyedByTheReasonOfItsCaseAndWrittenOnce(t *testing.T) {
	t.Parallel()
	w := newRefWorld(t)
	reason := packReasons[1]
	w.sealed(t, w.row(w.caseID, reason), w.row("CMP-2026-99999", packReasons[0])) // another case with another reason, is not read for this one
	before := w.number(t, `SELECT coalesce(max(seq), 0) FROM record_event WHERE tenant_id = $1`, memTenant)
	first := w.decide(t, w.capability, w.caseID)
	if first.Outcome != "ALLOW" || len(first.GrantIDs) != 1 {
		t.Fatalf("the step: %+v; want ALLOW with one grant", first)
	}
	if state := w.send(t, first.GrantIDs[0]); state != "ACKNOWLEDGED" || w.logged(t) != 1 {
		t.Fatalf("the write: %q, %d logged at the target; want ACKNOWLEDGED and 1", state, w.logged(t))
	}
	if got, want := w.keys(t), []string{refKey(t, w.capability, reason)}; !slices.Equal(got, want) {
		t.Fatalf("keys %v; want %v, made with the case's reason", got, want)
	}
	for _, e := range []string{"DECISION_MADE", "GRANT_ISSUED", "GRANT_SPENT", "DISPATCH_ATTEMPTED"} {
		if n := w.number(t, `SELECT count(*) FROM record_event WHERE tenant_id = $1 AND seq > $2 AND event_type = $3`, memTenant, before, e); n != 1 {
			t.Errorf("%d %s events; want 1", n, e)
		}
	}
	if n := w.number(t, `SELECT count(*) FROM decision_plan_inputs WHERE tenant_id = $1 AND decision_id = $2 AND facts ->> 'matter_reason' = $3`, memTenant, first.DecisionID, reason); n != 1 {
		t.Error("the decision does not keep the reason it read")
	}
	w.sealed(t, w.row(w.caseID, reason)) // a new read of the same case, which does not show the reference yet
	again := w.decide(t, w.capability, w.caseID)
	if again.Outcome != "ALLOW" || len(again.GrantIDs) != 1 || again.GrantIDs[0] == first.GrantIDs[0] {
		t.Fatalf("the step asked again: %+v; want an ALLOW with a grant of its own", again)
	}
	run, err := w.acts.Executor.ExecuteGrant(g2pCtx(t), memTenant, again.GrantIDs[0])
	if err != nil || run.ReceiptID != "" || run.Void == "" {
		t.Errorf("the second grant: %+v, %v; want it void, the case shows the reference now", run, err)
	}
	if n, keys := w.logged(t), w.keys(t); n != 1 || len(keys) != 1 {
		t.Errorf("%d references at the target under keys %v; want one, under one key", n, keys)
	}
	if _, err := chain.Verify(g2pCtx(t), w.admin, memTenant); err != nil {
		t.Errorf("the Record does not verify: %v", err)
	}
}

// With no one reason on the case there is no grant, no key and no write (INV-19): the case is not in the snapshot, it has no reason, it is there twice, or the list cannot be read as sealed.
func TestALoggedReferenceWithNoReasonOnItsCaseIsRefusedBeforeAnyGrant(t *testing.T) {
	t.Parallel()
	w := newRefWorld(t)
	refused := func(name string) {
		t.Helper()
		if r := w.decide(t, w.capability, w.caseID); r.Outcome == "ALLOW" || len(r.GrantIDs) != 0 {
			t.Errorf("%s: %+v; want no grant", name, r)
		}
	}
	for _, c := range []struct {
		name string
		rows []any
	}{
		{"the case has no reason", []any{w.row(w.caseID, nil)}},
		{"the reason is empty", []any{w.row(w.caseID, "")}},
		{"the reason is not text", []any{w.row(w.caseID, 7)}},
		{"another case has one", []any{w.row(w.caseID, nil), w.row("CMP-2026-99999", packReasons[1])}},
		{"the case is listed twice", []any{w.row(w.caseID, packReasons[0]), w.row(w.caseID, packReasons[1])}},
	} {
		w.sealed(t, c.rows...)
		refused(c.name)
	}
	w.seals++
	w.sealAs(t, memSnapshot+string(rune('b'+w.seals)), "STALE", memStart.Add(time.Duration(w.seals)*time.Millisecond), w.row(w.caseID, packReasons[1]))
	refused("the case list is not KNOWN")
	stale := intake.MatterReasonQuery{TenantID: memTenant, SnapshotID: memSnapshot + string(rune('b'+w.seals)), CapabilityID: w.capability, Facts: map[string]string{trustport.MatterFact: w.caseID}}
	if got, err := w.trust.Service.MatterReasons.MatterReason(g2pCtx(t), stale); !errors.Is(err, errMatterReason) || got != "" { // an earlier step may refuse it too, so the reader is asked by itself
		t.Errorf("a case list that is not KNOWN: %q, %v; want errMatterReason", got, err)
	}
	w.sealed(t, w.row(w.caseID, packReasons[1]))
	if r := w.decide(t, w.capability, "CMP-2026-77777"); r.Outcome == "ALLOW" || len(r.GrantIDs) != 0 {
		t.Errorf("a case the tenant's own list does not hold (another tenant's): %+v; want no grant", r)
	}
	if n, sent := w.number(t, `SELECT count(*) FROM decision_plan_inputs WHERE tenant_id = $1 AND capabilities ? $2`, memTenant, w.capability), w.logged(t); n != 0 || sent != 0 {
		t.Errorf("%d plans and %d references; want none", n, sent)
	}
	reasons := w.trust.Service.MatterReasons
	at := intake.MatterReasonQuery{TenantID: memTenant, SnapshotID: memSnapshot + string(rune('b'+w.seals)), CapabilityID: w.capability, Facts: map[string]string{trustport.MatterFact: w.caseID}}
	if got, err := reasons.MatterReason(g2pCtx(t), at); err != nil || got != packReasons[1] {
		t.Errorf("the reader: %q, %v; want the case's reason", got, err)
	}
	for name, change := range map[string]func(*intake.MatterReasonQuery){
		"another tenant's session": func(q *intake.MatterReasonQuery) { q.TenantID = n14Other }, "no snapshot": func(q *intake.MatterReasonQuery) { q.SnapshotID = "" }, "no case": func(q *intake.MatterReasonQuery) { q.Facts = nil }} {
		q := at
		change(&q)
		if got, err := reasons.MatterReason(g2pCtx(t), q); err == nil || got != "" {
			t.Errorf("%s: %q, %v; want an error and no reason", name, got, err)
		}
	}
	other := at
	other.CapabilityID, other.Facts = memCapability(), nil
	if got, err := reasons.MatterReason(g2pCtx(t), other); err != nil || got != "" {
		t.Errorf("a step that logs no reference: %q, %v; want no reason and no error", got, err)
	}
	if r := w.decide(t, w.capability, w.caseID); r.Outcome != "ALLOW" { // the control: with one reason the same step is granted
		t.Errorf("the control: %+v; want ALLOW", r)
	}
}

// The plan source, over any decision's stored inputs. The reason is the one Trust stored from the case: one reason is one key and another reason another, a reason the step names (a message's or a model's) changes nothing,
// and with none stored, or one the pack does not list, the step is refused.
func TestTheReasonOfALoggedReferenceIsOnlyTheOneTrustReadFromTheCase(t *testing.T) {
	t.Parallel()
	plan := func(named any, facts map[string]string) (controller.PlanStep, error) {
		w := plsWorldOf(t)
		w.src.LogsReference = w.capID
		w.inputs.in.Facts = facts
		if named != packReasons[0] { // the plan of a step that names another reason, or none, has its own hashes
			w.names(t, named)
		}
		return w.src.Plan(plsDeadline(t), w.grant)
	}
	from := func(reason string) map[string]string { return map[string]string{intake.MatterReasonFact: reason} }
	base, err := plan(packReasons[0], from(packReasons[1]))
	if err != nil || base.KeyFields.ReasonCode != packReasons[1] {
		t.Fatalf("key fields %+v, %v; want the case's reason, not the step's", base.KeyFields, err)
	}
	for name, named := range map[string]any{"the step names the case's own reason": packReasons[1], "the step names no reason": nil} {
		if got, err := plan(named, from(packReasons[1])); err != nil || got.KeyFields != base.KeyFields {
			t.Errorf("%s: %+v, %v; want the same key fields", name, got.KeyFields, err)
		}
	}
	if got, err := plan(packReasons[0], from(packReasons[0])); err != nil || got.KeyFields == base.KeyFields {
		t.Errorf("another reason on the case: %+v, %v; want other key fields", got.KeyFields, err)
	}
	for name, facts := range map[string]map[string]string{"nothing stored": nil, "an empty reason": from(""), "a reason the pack does not list": from("NOT_A_REASON")} {
		if got, err := plan(packReasons[0], facts); !errors.Is(err, errPlanRefused) || !reflect.DeepEqual(got, controller.PlanStep{}) {
			t.Errorf("%s: %+v, %v; want errPlanRefused and no step", name, got, err)
		}
	}
	w := plsWorldOf(t) // a capability that logs no reference keeps the reason its step names
	w.src.LogsReference, w.inputs.in.Facts = "syn.act.log_reference", from(packReasons[1])
	if got, err := w.src.Plan(plsDeadline(t), w.grant); err != nil || got.KeyFields.ReasonCode != packReasons[0] {
		t.Errorf("another capability: %+v, %v; want the reason of the step", got.KeyFields, err)
	}
}

// names makes the world's one step name the reason, or none, and binds the grant to the plan it then is.
func (w *plsWorld) names(t *testing.T, reason any) {
	t.Helper()
	params := maps.Clone(w.graphs.g.Steps[0].Params)
	delete(params, reasonCodeParam)
	if reason != nil {
		params[reasonCodeParam] = reason
	}
	w.graphs.g.Steps[0].Params = params
	built, err := planner.New(w.src.Registry, w.graphs.g.GraphVersion, plsNode, []planner.StepSpec{{NodeID: w.graphs.g.Steps[0].NodeID, CapabilityID: w.capID, Params: params}})
	memNoErr(t, "plan", err)
	w.grant.PlanHash, err = built.Hash()
	memNoErr(t, "plan hash", err)
	w.grant.ParamsHash, err = crypto.HashOf(params)
	memNoErr(t, "params hash", err)
}

// The process composition gives Trust the reader the wiring built: without it every logged reference would be refused.
func TestTheProcessCompositionGivesTrustTheReaderOfTheCasesReason(t *testing.T) {
	d := twDeps(&loaded{})
	d.TrustAdapters = func(Env, reconstruct.TenantDBs, clock.Clock) (TrustAdapters, error) {
		return fullAdapters(), &UnbuiltAdaptersError{Names: []string{"Candidates"}}
	}
	inner := d.WireTrust
	d.WireTrust = func(in trustWiringIn) (trustWired, error) {
		w, err := inner(in)
		w.MatterReasons = sealedMatterReasons{lists: map[string]intakesources.ListSpec{"syn.act.log_reference": {Source: "syn"}}}
		return w, err
	}
	_, parts, closer, err := twBuild(t, twProductionEnv(t), d, &twCalls{})
	memNoErr(t, "compose", err)
	defer closer()
	if got, held := parts.Service.MatterReasons.(sealedMatterReasons); !held || got.lists["syn.act.log_reference"].Source != "syn" {
		t.Errorf("Trust holds %T; want the reader the wiring gave", parts.Service.MatterReasons)
	}
}

// A2158 with the pack as shipped: a person who asks for a logged reference is answered by the handoff, whether or not a case is open. What this world asks about has an unknown outcome,
// so Trust hands over at T10; the hand-over with nothing left to do is in trust/intake/handoff_matter_test.go. The decision hands over, nobody is asked to confirm it, and it gives no grant and logs nothing.
func TestAPersonWhoAsksForALoggedReferenceIsAnsweredByTheHandoff(t *testing.T) {
	t.Parallel()
	for name, open := range map[string]bool{"no case is open": false, "a case is open": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			asked := packCap(t, wpPackBytes(t), logsReference)
			w := &refWorld{memWorld: newMemWorldOver(t, func(*packload.Pack) {}, `"requested_remedy":{"type":"Reference","value":"`+asked+`"}`), capability: asked}
			snap := memSnapshot
			if open {
				w.sealed(t, w.row("CMP-2026-00001", packReasons[1]))
				snap = memSnapshot + string(rune('b'+w.seals))
			}
			d, err := w.trust.Trust.Decide(orchestrator.WithTurnID(g2pCtx(t), memTurn), w.session, memIntent+"@1", orchestrator.EvidenceRef{SnapshotID: snap})
			memNoErr(t, "decide", err)
			var outcome string
			memNoErr(t, "the decision", w.admin.QueryRow(g2pCtx(t), `SELECT outcome FROM decision_record WHERE tenant_id = $1 AND decision_id = $2`, memTenant, d.ID).Scan(&outcome))
			if outcome != "ESCALATE" || len(d.GrantIDs) != 0 || w.logged(t) != 0 {
				t.Errorf("%+v, stored as %s, %d logged; want ESCALATE, no grant and nothing logged", d, outcome, w.logged(t))
			}
		})
	}
}

// Which list a logged reference reads its reason from is the pack's own that declares the capability (INV-16): with none, or with two that could be it, the reader refuses, and two packs that disagree do not start.
func TestTheListOfALoggedReferenceIsThatOfThePackThatDeclaresIt(t *testing.T) {
	raw := wpPackBytes(t)
	id := packCap(t, raw, logsReference)
	with := func(lists map[string]intakesources.ListSpec) trustInputsIn {
		in := trustInputsIn{ListEntities: lists}
		in.Verified.Pack = raw
		return in
	}
	open := func(source, scope string) intakesources.ListSpec {
		return intakesources.ListSpec{Source: source, ScopePrefix: scope, Status: &intakesources.StatusWords{}}
	}
	for name, c := range map[string]struct {
		lists map[string]intakesources.ListSpec
		want  string
	}{
		"one list with a status": {map[string]intakesources.ListSpec{"a": open("src_a", "a:"), "b": {Source: "src_a", ScopePrefix: "b:"}}, "a:"},
		"none":                   {map[string]intakesources.ListSpec{"b": {Source: "src_a", ScopePrefix: "b:"}}, ""},
		"two":                    {map[string]intakesources.ListSpec{"a": open("src_a", "a:"), "c": open("src_a", "c:")}, ""},
	} {
		r := sealedMatterReasons{lists: map[string]intakesources.ListSpec{}}
		if err := r.add(with(c.lists)); err != nil || r.lists[id].ScopePrefix != c.want {
			t.Errorf("%s: %+v, %v; want scope %q", name, r.lists[id], err, c.want)
		}
		if c.want == "" {
			if got, err := r.MatterReason(t.Context(), intake.MatterReasonQuery{CapabilityID: id}); !errors.Is(err, errMatterReason) || got != "" {
				t.Errorf("%s: %q, %v; want errMatterReason", name, got, err)
			}
		}
	}
	one, other := with(map[string]intakesources.ListSpec{"a": open("src_a", "a:")}), with(map[string]intakesources.ListSpec{"a": open("src_b", "a:")})
	if _, err := buildMatterReasons(one, map[string]trustInputsIn{"p": other}); err == nil {
		t.Error("two packs that read it from two lists: no error")
	}
	if got, err := buildMatterReasons(one, map[string]trustInputsIn{"p": one}); err != nil || got != nil {
		t.Errorf("no logins and no payload reader: %v, %v; want none and no error", got, err)
	}
	if got, err := buildMatterReasons(trustInputsIn{}, nil); err != nil || got != nil {
		t.Errorf("no pack: %v, %v; want none and no error", got, err)
	}
}
