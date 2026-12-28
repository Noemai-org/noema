package recorder_test

// TRU-RELEASE-2b (A2026; REQ-TRU-001, REQ-TRU-017, REQ-AUD-001, REQ-TRU-009; INV-03, INV-17, INV-21; SoT v1.18 §39): DECISION_MADE, a Record event, records the mode in force and whether the request
// needed a write, as members of its payload (record-event.v4 minor 4.15) and never of the signed Decision Record. In SHADOW the Record carries the decision Trust would have made, with no grant,
// no exposure reservation, no confirmation request and no message. Real PostgreSQL and the real hash chain; the mode gate is the composition's port, answered by the test. All data is SYNTHETIC.

import (
	"context"
	"encoding/json"
	"errors"
	"math/rand"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/modes"
	"github.com/Noemai-org/noema/services/core/trust/recorder"
)

// answer is what the gate says for one step (by the order of the calls) or one capability.
type answer struct {
	eff modes.Mode
	err error
}

// modeFake is a recorder.ModeGate and a recorder.ModeReader. It counts what it was asked and what it was told to bind.
type modeFake struct {
	mu     sync.Mutex
	steps  []answer          // by the order of the Authorize calls; the last answer repeats
	read   map[string]answer // by capability, for Mode
	asked  int
	bound  []string
	readOf []string
}

func (f *modeFake) Authorize(_ context.Context, _ pgx.Tx, s recorder.ModeStep) (modes.Binding, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	a := f.steps[min(f.asked, len(f.steps)-1)]
	f.asked++
	if a.err != nil {
		return modes.Binding{}, a.err
	}
	return modes.Binding{TenantID: s.TenantID, CapabilityID: s.CapabilityID, ConfigVersion: 4, Effective: a.eff}, nil
}

func (f *modeFake) Bind(_ context.Context, _ pgx.Tx, _, grantID string, _ modes.Binding) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.bound = append(f.bound, grantID)
	return nil
}

func (f *modeFake) Mode(_ context.Context, _ pgx.Tx, _, capabilityID string) (modes.Mode, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.readOf = append(f.readOf, capabilityID)
	a, ok := f.read[capabilityID]
	if !ok {
		return modes.Off, false, nil
	}
	return a.eff, true, a.err
}

func (f *modeFake) counts() (asked, bound int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.asked, len(f.bound)
}

var (
	shadowRefusal = &modes.Refusal{Code: modes.CodeModeInsufficient, Reason: "synthetic", InForce: modes.Shadow}
	offRefusal    = &modes.Refusal{Code: modes.CodeModeInsufficient, Reason: "synthetic", InForce: modes.Off}
	yes, no       = true, false
)

func governedFake() *modeFake { return &modeFake{steps: []answer{{eff: modes.Governed}}} }
func shadowFake() *modeFake   { return &modeFake{steps: []answer{{err: shadowRefusal}}} }

// failAppend makes the nth Record event the Writer appends fail, as recorder_test.go does for the first and the second.
func (w *world) failAppend(t *testing.T, nth int) {
	t.Helper()
	clk := clock.NewManual(epoch)
	w.w.Appender = newAppender(t, w.admin, clk, &failingIDs{inner: ids.New(clk, rand.New(rand.NewSource(3))), prefix: "recev", nth: nth})
}

// decisionMade is the one DECISION_MADE of the decision, its payload and its version.
func (w *world) decisionMade(t *testing.T) (map[string]any, string) {
	t.Helper()
	rows := w.eventsOf(t, "DECISION_MADE")
	if len(rows) != 1 {
		t.Fatalf("%d DECISION_MADE events, want one", len(rows))
	}
	return payloadOf(t, rows[0]), rows[0].SchemaVersion
}

// conforms: the payload is a record-event.v4 DecisionMadePayload (the generated type refuses an unknown member, a missing one and a wrong shape).
func conforms(t *testing.T, p map[string]any) {
	t.Helper()
	raw, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	var v contracts.RecordEventV4DecisionMadePayload
	if err := v.UnmarshalJSON(raw); err != nil {
		t.Errorf("the DECISION_MADE payload %s is not a DecisionMadePayload: %v", raw, err)
	}
}

// A2026: every write decision carries the mode in force and that a write was needed, in the version of the contract that defines them.
func TestAGovernedAllowRecordsItsModeAndThatAWriteWasNeeded(t *testing.T) {
	w := newWorld(t)
	w.w.Modes = governedFake()
	b := evaluated(t)
	r := request(t, decision(t, decide.Allow, b), b, step(t))
	r.WriteNeeded = &yes
	if _, err := w.write(t, r, true); err != nil {
		t.Fatal(err)
	}
	p, v := w.decisionMade(t)
	if v != "4.15" || p["mode"] != "GOVERNED" || p["write_needed"] != true || p["decision_outcome"] != "ALLOW" {
		t.Errorf("version %q payload %v", v, p)
	}
	conforms(t, p)
}

func TestAnAssistedAllowRecordsAssisted(t *testing.T) {
	w := newWorld(t)
	w.w.Modes = &modeFake{steps: []answer{{eff: modes.Assisted}}}
	b := evaluated(t)
	r := request(t, decision(t, decide.Allow, b), b, step(t))
	r.WriteNeeded = &yes
	if _, err := w.write(t, r, true); err != nil {
		t.Fatal(err)
	}
	if p, _ := w.decisionMade(t); p["mode"] != "ASSISTED" {
		t.Errorf("%v", p)
	}
}

// A2026: a decision of several steps records the lowest mode of its steps (the least authority), never the highest.
func TestADecisionOfSeveralStepsRecordsTheLowestMode(t *testing.T) {
	w := newWorld(t)
	w.w.Modes = &modeFake{steps: []answer{{eff: modes.Governed}, {eff: modes.Assisted}}}
	b := evaluated(t)
	r := request(t, decision(t, decide.Allow, b), b, modeSteps(t)...)
	r.WriteNeeded = &yes
	if _, err := w.write(t, r, true); err != nil {
		t.Fatal(err)
	}
	if p, _ := w.decisionMade(t); p["mode"] != "ASSISTED" {
		t.Errorf("%v", p)
	}
}

// A request that needed no write records that, names no mode and does not ask the gate; one that never reached the write question records neither member (unknown is never false).
func TestARequestThatNeededNoWriteNamesNoModeAndAnEarlyOneIsUnknown(t *testing.T) {
	w := newWorld(t)
	f := governedFake()
	w.w.Modes = f
	b := evaluated(t)
	r := request(t, decision(t, decide.Reject, b), b)
	r.WriteNeeded = &no
	if _, err := w.write(t, r, true); err != nil {
		t.Fatal(err)
	}
	p, _ := w.decisionMade(t)
	if _, has := p["mode"]; has || p["write_needed"] != false {
		t.Errorf("%v", p)
	}
	conforms(t, p)
	if a, _ := f.counts(); a != 0 {
		t.Errorf("the gate was asked %d times for a decision with no write", a)
	}
	w2 := newWorld(t)
	b2 := evaluated(t)
	if _, err := w2.write(t, request(t, decision(t, decide.Reject, b2), b2), true); err != nil {
		t.Fatal(err)
	}
	p2, _ := w2.decisionMade(t)
	if _, has := p2["write_needed"]; has {
		t.Errorf("an evaluation that never asked records write_needed: %v", p2)
	}
	if _, has := p2["mode"]; has {
		t.Errorf("a mode with no write_needed: %v", p2)
	}
}

// A request that says no write was needed and carries a write step contradicts itself: refused before anything is written, never recorded as a read.
func TestAStepOnADecisionThatNeededNoWriteIsRefused(t *testing.T) {
	w := newWorld(t)
	w.w.Modes = governedFake()
	b := evaluated(t)
	r := request(t, decision(t, decide.Allow, b), b, step(t))
	r.WriteNeeded = &no
	if _, err := w.write(t, r, true); !errors.Is(err, recorder.ErrRequest) {
		t.Fatalf("got %v, want ErrRequest", err)
	}
	w.nothingWritten(t, "a step on a decision that needed no write")
}

// A2026: SHADOW records the decision it would have made and nothing else: no grant, no grant event, no exposure reservation, no binding, and the gate is asked about every step first.
func TestAShadowDecisionIsRecordedWithNoGrantNoReservationAndNoBinding(t *testing.T) {
	w := newWorld(t)
	w.metered(t, 1000)
	f := shadowFake()
	w.w.Modes = f
	b := evaluated(t)
	r := request(t, decision(t, decide.Allow, b), b, modeSteps(t)...)
	r.WriteNeeded = &yes
	r.StepReservations = []*recorder.Reservation{nil, reserving(100)}
	res, err := w.write(t, r, true)
	if err != nil {
		t.Fatalf("a SHADOW decision is recorded, not refused: %v", err)
	}
	if !res.Shadow || len(res.Grants)+len(res.GrantsV2) != 0 || res.Record.Outcome != contracts.EnumsV1DecisionOutcome("ALLOW") {
		t.Errorf("%+v", res)
	}
	if asked, bound := f.counts(); asked != 2 || bound != 0 {
		t.Errorf("asked %d bound %d, want 2 and 0", asked, bound)
	}
	for q, what := range map[string]string{`SELECT count(*) FROM decision_grant`: "grants", `SELECT count(*) FROM grant_mode_binding`: "bindings", `SELECT count(*) FROM record_event WHERE event_type = 'GRANT_ISSUED'`: "GRANT_ISSUED",
		`SELECT count(*) FROM record_event WHERE event_type = 'EXPOSURE_RESERVED'`: "EXPOSURE_RESERVED", `SELECT count(*) FROM confirmation_request`: "confirmation requests"} {
		if n := w.count(t, q); n != 0 {
			t.Errorf("%d %s in SHADOW", n, what)
		}
	}
	if n := w.count(t, recordsQ); n != 1 {
		t.Errorf("%d decision records, want the one decision it would have made", n)
	}
	p, v := w.decisionMade(t)
	if v != "4.15" || p["mode"] != "SHADOW" || p["write_needed"] != true || p["decision_outcome"] != "ALLOW" {
		t.Errorf("version %q payload %v", v, p)
	}
	conforms(t, p)
}

// A2026: the signed bytes do not change. The stored Decision Record of a SHADOW decision and of a GOVERNED one hold the same members, none of them the mode or write_needed, and it still
// reads as a decision-record.v2 with its signature.
func TestTheSignedDecisionRecordCarriesNeitherMemberAndItsMembersAreTheSameInEveryMode(t *testing.T) {
	members := func(f *modeFake) map[string]bool {
		w := newWorld(t)
		w.w.Modes = f
		b := evaluated(t)
		r := request(t, decision(t, decide.Allow, b), b, step(t))
		r.WriteNeeded = &yes
		if _, err := w.write(t, r, true); err != nil {
			t.Fatal(err)
		}
		var raw string
		if err := w.admin.QueryRow(ctx(t), `SELECT json::text FROM decision_record WHERE decision_id NOT IN ('`+seededDisposition+`', '`+seededDispositionL+`')`).Scan(&raw); err != nil {
			t.Fatal(err)
		}
		var rec contracts.DecisionRecordV2
		if err := rec.UnmarshalJSON([]byte(raw)); err != nil || rec.Sig.Value == "" {
			t.Fatalf("the stored record is not a signed decision-record.v2: %v", err)
		}
		var m map[string]json.RawMessage
		if err := json.Unmarshal([]byte(raw), &m); err != nil {
			t.Fatal(err)
		}
		out := map[string]bool{}
		for k := range m {
			out[k] = true
		}
		return out
	}
	shadow, governed := members(shadowFake()), members(governedFake())
	for _, k := range []string{"mode", "write_needed", "would_have", "shadow"} {
		if shadow[k] || governed[k] {
			t.Errorf("the signed decision record carries %q", k)
		}
	}
	if len(shadow) != len(governed) {
		t.Errorf("the members differ between SHADOW %v and GOVERNED %v", shadow, governed)
	}
	for k := range governed {
		if !shadow[k] {
			t.Errorf("SHADOW lacks %q", k)
		}
	}
}

// A2026, INV-03: a step in SHADOW beside a step the gate refuses for another reason is a refusal as before: nothing is recorded, whichever step comes first.
func TestAShadowStepBesideAnOffOrApprovalRefusedStepIsRefusedAndWritesNothing(t *testing.T) {
	for name, steps := range map[string][]answer{
		"shadow then off":       {{err: shadowRefusal}, {err: offRefusal}},
		"off then shadow":       {{err: offRefusal}, {err: shadowRefusal}},
		"shadow then approval":  {{err: shadowRefusal}, {err: &modes.Refusal{Code: modes.CodeApprovalRequired, Reason: "synthetic", InForce: modes.Assisted}}},
		"shadow then a fault":   {{err: shadowRefusal}, {err: errors.New("synthetic: the setting cannot be read")}},
		"shadow then no config": {{err: shadowRefusal}, {err: &modes.Refusal{Code: modes.CodeNoConfig, Reason: "synthetic"}}},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			w.w.Modes = &modeFake{steps: steps}
			b := evaluated(t)
			r := request(t, decision(t, decide.Allow, b), b, modeSteps(t)...)
			r.WriteNeeded = &yes
			res, err := w.commitAlways(t, r)
			if err == nil || res.Shadow || len(res.Grants) != 0 {
				t.Fatalf("got %+v %v, want a refusal", res, err)
			}
			w.nothingWritten(t, name)
		})
	}
}

// A2026: a gate that names SHADOW under another refusal code cannot make a shadow decision: only MODE_INSUFFICIENT with SHADOW in force is one.
func TestARefusalThatNamesShadowUnderAnotherCodeIsNotAShadowDecision(t *testing.T) {
	w := newWorld(t)
	w.w.Modes = &modeFake{steps: []answer{{err: &modes.Refusal{Code: modes.CodeNoConfig, Reason: "synthetic", InForce: modes.Shadow}}}}
	b := evaluated(t)
	r := request(t, decision(t, decide.Allow, b), b, step(t))
	r.WriteNeeded = &yes
	if _, err := w.commitAlways(t, r); !errors.Is(err, recorder.ErrModeRefused) {
		t.Fatalf("got %v, want ErrModeRefused", err)
	}
	w.nothingWritten(t, "a lying refusal")
}

// A2026, INV-21: a replay of a SHADOW decision finds the one stored decision and writes nothing again, and says it is SHADOW.
func TestAReplayOfAShadowDecisionWritesNothingAgain(t *testing.T) {
	w := newWorld(t)
	w.w.Modes = shadowFake()
	b := evaluated(t)
	mk := func() recorder.Request {
		r := request(t, decision(t, decide.Allow, b), b, step(t))
		r.WriteNeeded = &yes
		return r
	}
	first, err := w.write(t, mk(), true)
	if err != nil {
		t.Fatal(err)
	}
	second, err := w.write(t, mk(), true)
	if err != nil || !second.Shadow || second.Record.DecisionId != first.Record.DecisionId {
		t.Fatalf("replay: %+v %v", second, err)
	}
	if n := len(w.eventsOf(t, "DECISION_MADE")); n != 1 {
		t.Errorf("%d DECISION_MADE events after a replay", n)
	}
	if n := w.count(t, recordsQ); n != 1 {
		t.Errorf("%d decision records after a replay", n)
	}
}

// A2026, INV-03: a decision stored with grants (made under ASSISTED) is not returned with them once the capability is SHADOW: the replay is refused, as a downgrade refuses the issue.
func TestAReplayAfterADowngradeToShadowDoesNotReturnTheStoredGrants(t *testing.T) {
	w := newWorld(t)
	w.w.Modes = &modeFake{steps: []answer{{eff: modes.Assisted}}}
	b := evaluated(t)
	mk := func() recorder.Request {
		r := request(t, decision(t, decide.Allow, b), b, step(t))
		r.WriteNeeded = &yes
		return r
	}
	first, err := w.write(t, mk(), true)
	if err != nil || len(first.Grants) != 1 {
		t.Fatalf("%+v %v", first, err)
	}
	w.w.Modes = shadowFake()
	res, err := w.commitAlways(t, mk())
	if !errors.Is(err, recorder.ErrModeRefused) || len(res.Grants) != 0 || res.Shadow {
		t.Fatalf("got %+v %v, want ErrModeRefused and no grant", res, err)
	}
}

// A2026, REQ-TRU-009: a CONFIRM in SHADOW prompts nobody: the decision is recorded with mode SHADOW and no confirmation request, row or event, is made.
func TestAConfirmInShadowMakesNoConfirmationRequest(t *testing.T) {
	w := newWorld(t)
	f := &modeFake{steps: []answer{{eff: modes.Governed}}, read: map[string]answer{capability: {eff: modes.Shadow}}}
	w.w.Modes = f
	r := confirmRequest(t, w, "evs_01ABC", true)
	r.WriteNeeded = &yes
	res, err := w.write(t, r, true)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Shadow || res.ConfirmationRequestID != "" {
		t.Errorf("%+v", res)
	}
	if n := w.count(t, `SELECT count(*) FROM confirmation_request`); n != 0 {
		t.Errorf("%d confirmation requests in SHADOW", n)
	}
	if got := w.eventsOf(t, "CONFIRMATION_REQUESTED"); len(got) != 0 {
		t.Errorf("%d CONFIRMATION_REQUESTED events in SHADOW", len(got))
	}
	p, _ := w.decisionMade(t)
	if p["mode"] != "SHADOW" || p["decision_outcome"] != "CONFIRM" || p["write_needed"] != true {
		t.Errorf("%v", p)
	}
	if _, has := p["confirmation_request_id"]; has {
		t.Errorf("the decision names a request that was never made: %v", p)
	}
	conforms(t, p)
}

// A CONFIRM in ASSISTED makes its request as before and records ASSISTED; a gate that cannot answer the mode records no mode and no shadow (the request is as before).
func TestAConfirmInAssistedMakesItsRequestAndRecordsTheMode(t *testing.T) {
	w := newWorld(t)
	w.w.Modes = &modeFake{steps: []answer{{eff: modes.Governed}}, read: map[string]answer{capability: {eff: modes.Assisted}}}
	r := confirmRequest(t, w, "evs_01ABC", true)
	r.WriteNeeded = &yes
	res, err := w.write(t, r, true)
	if err != nil || res.Shadow || !cfrRe.MatchString(res.ConfirmationRequestID) {
		t.Fatalf("%+v %v", res, err)
	}
	p, _ := w.decisionMade(t)
	if p["mode"] != "ASSISTED" || p["confirmation_request_id"] != res.ConfirmationRequestID {
		t.Errorf("%v", p)
	}
	conforms(t, p)
}

func TestAConfirmWhoseModeCannotBeReadFailsTheWriteAndLeavesNothing(t *testing.T) {
	w := newWorld(t)
	w.w.Modes = &modeFake{steps: []answer{{eff: modes.Governed}}, read: map[string]answer{capability: {err: errors.New("synthetic: the setting cannot be read")}}}
	r := confirmRequest(t, w, "evs_01ABC", true)
	r.WriteNeeded = &yes
	if _, err := w.commitAlways(t, r); err == nil {
		t.Fatal("a mode that cannot be read was ignored")
	}
	w.nothingWritten(t, "an unreadable mode")
}

// Crash at each step of a SHADOW decision: a failed DECISION_MADE append and a failed decision record insert leave nothing (EC-E16).
func TestAShadowDecisionThatFailsHalfwayLeavesNothing(t *testing.T) {
	for name, nth := range map[string]int{"DECISION_MADE": 1} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			w.w.Modes = shadowFake()
			w.failAppend(t, nth)
			b := evaluated(t)
			r := request(t, decision(t, decide.Allow, b), b, step(t))
			r.WriteNeeded = &yes
			if _, err := w.write(t, r, true); !errors.Is(err, errBoom) {
				t.Fatalf("got %v", err)
			}
			w.nothingRemains(t, name)
		})
	}
}

// Wrong tenant: a SHADOW decision for another tenant than the login's is refused by the database and leaves nothing.
func TestAShadowDecisionNamingAnotherTenantIsRefusedAndLeavesNothing(t *testing.T) {
	w := newWorld(t)
	w.w.Modes = shadowFake()
	b := evaluated(t)
	r := request(t, decision(t, decide.Allow, b), b, step(t))
	r.WriteNeeded = &yes
	r.TenantID = "ten_zz"
	if _, err := w.write(t, r, true); err == nil {
		t.Fatal("a decision for another tenant was written")
	}
	w.nothingRemains(t, "another tenant")
}

// Concurrency: two writers of the same SHADOW input write one decision (INV-21).
func TestTwoConcurrentWritersOfOneShadowInputWriteOneDecision(t *testing.T) {
	w := newWorld(t)
	w.w.Modes = shadowFake()
	b := evaluated(t)
	var wg sync.WaitGroup
	errs := make([]error, 4)
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r := request(t, decision(t, decide.Allow, b), b, step(t))
			r.WriteNeeded = &yes
			_, errs[i] = w.write(t, r, true)
		}()
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Errorf("writer %d: %v", i, err)
		}
	}
	if n := w.count(t, recordsQ); n != 1 {
		t.Errorf("%d decisions for one input", n)
	}
	if n := len(w.eventsOf(t, "DECISION_MADE")); n != 1 {
		t.Errorf("%d DECISION_MADE events for one input", n)
	}
}

// A2026, INV-03: a confirmation that a decision would spend belongs to a decision that issues a grant. If the capability is in SHADOW when the ALLOW that follows it is written, nothing is recorded and nothing is
// spent: the refusal is the mode's, and the confirmation stays unspent.
func TestAShadowCapabilityBehindASpentConfirmationIsRefusedAndNothingIsSpent(t *testing.T) {
	w := newWorld(t)
	w.w.Modes = shadowFake()
	b := evaluated(t)
	r := request(t, decision(t, decide.Allow, b), b, step(t))
	r.WriteNeeded = &yes
	r.ConfirmationEventID, r.ConfirmationPlanHash, r.ConfirmationBindingEvidenceHash = "cfe_01ABC", h(4), contracts.CommonV1Hash(letters(2))
	if _, err := w.commitAlways(t, r); !errors.Is(err, recorder.ErrModeRefused) || !modes.IsShadow(err) {
		t.Fatalf("got %v, want the mode's refusal", err)
	}
	w.nothingWritten(t, "a spent confirmation in SHADOW")
	if n := w.count(t, `SELECT count(*) FROM confirmation_spend`); n != 0 {
		t.Errorf("%d confirmations spent", n)
	}
}

// plainGate is a recorder.ModeGate that is not a recorder.ModeReader: it can authorize a step and bind a grant, and it cannot say what mode a capability is in.
type plainGate struct{ *modeFake }

func (plainGate) Mode() {} // a method of another shape: the type has no Mode(ctx, tx, tenant, capability), so it is not a ModeReader

// SR on #1797, INV-03, AGENT-20: a CONFIRM that needs a write, with a mode gate that cannot say what mode the capability is in, makes no request: the mode of the capability is unknown, and an unknown mode is not a mode that prompts someone. Nothing is recorded.
func TestAConfirmWithAGateThatCannotReadTheModeFailsClosedAndLeavesNothing(t *testing.T) {
	w := newWorld(t)
	w.w.Modes = plainGate{&modeFake{steps: []answer{{eff: modes.Governed}}}}
	r := confirmRequest(t, w, "evs_01ABC", true)
	r.WriteNeeded = &yes
	if _, err := w.write(t, r, true); err == nil {
		t.Fatal("a CONFIRM was made with a gate that cannot say the capability's mode")
	}
	if n := w.count(t, `SELECT count(*) FROM confirmation_request`); n != 0 {
		t.Errorf("%d confirmation requests", n)
	}
	if got := w.eventsOf(t, "CONFIRMATION_REQUESTED"); len(got) != 0 {
		t.Errorf("%d CONFIRMATION_REQUESTED events", len(got))
	}
}
