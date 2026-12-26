package recorder_test

// EXE-18 (REQ-TRU-010, REQ-AUD-001; INV-12, INV-25, EC-E16; A1867, A1879): what the DECISION_MADE event of an ESCALATE says about its handoff: the setting it is bound to, or the disposition it is only a step of.
// A real PostgreSQL. All data is SYNTHETIC.

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/modes"
	"github.com/Noemai-org/noema/services/core/trust/recorder"
)

type fakeSettings struct {
	by    map[string]recorder.HandoffSetting
	err   error
	asked []string
	noTx  bool
}

func (f *fakeSettings) InForce(_ context.Context, tx pgx.Tx, capabilityID string) (recorder.HandoffSetting, bool, error) {
	f.asked = append(f.asked, capabilityID)
	f.noTx = f.noTx || tx == nil
	s, ok := f.by[capabilityID]
	return s, ok, f.err
}

func (w *world) madeOf(t *testing.T, decisionID string) map[string]any {
	t.Helper()
	for _, e := range w.eventsOf(t, "DECISION_MADE") {
		if p := payloadOf(t, e); p["decision_id"] == decisionID {
			return p
		}
	}
	t.Fatalf("no DECISION_MADE of %s", decisionID)
	return nil
}

func escalateRequest(t *testing.T, n int) recorder.Request {
	t.Helper()
	b := evaluated(t)
	r := request(t, decision(t, decide.Escalate, b), b)
	r.IntentHash = h2(n)
	return r
}

func TestAnEscalateIsBoundToTheHandoffSettingInForce(t *testing.T) {
	w := escalationWorld(t)
	f := &fakeSettings{by: map[string]recorder.HandoffSetting{capability: {CapabilityID: "", Version: 4}}}
	w.w.Handoffs = f
	full := escalateRequest(t, 1)
	early := earlyRequest(t, turnA, principalA)
	for name, r := range map[string]recorder.Request{"a complete basis": full, "an early one": early} {
		r.HandoffCapabilityID = capability
		res, err := w.writeAndCommit(t, r)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		got, ok := w.madeOf(t, string(res.Record.DecisionId))["handoff_setting"].(map[string]any)
		if !ok || len(got) != 2 || got["capability_id"] != "" || fmt.Sprint(got["config_version"]) != "4" {
			t.Errorf("%s: the handoff is bound to %v, want version 4 of the tenant's default", name, got)
		}
	}
	if len(f.asked) != 2 || f.asked[0] != capability || f.asked[1] != capability || f.noTx {
		t.Errorf("the settings were asked for %q (without the transaction: %v)", f.asked, f.noTx)
	}
}

// With no setting the decision is still recorded, for the console to show, and names none: nothing can be delivered for it.
func TestAnEscalateWithNoSettingIsRecordedAndNamesNone(t *testing.T) {
	w := escalationWorld(t)
	for name, s := range map[string]recorder.HandoffSettings{"no setting": &fakeSettings{}, "no source": nil} {
		w.w.Handoffs = s
		res, err := w.writeAndCommit(t, escalateRequest(t, 2+len(name)))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if p := w.madeOf(t, string(res.Record.DecisionId)); p["handoff_setting"] != nil {
			t.Errorf("%s: bound to %v", name, p["handoff_setting"])
		}
	}
}

// A setting that cannot be read, or that names no version, is an error and never "none": the Record would say that the tenant had chosen nothing.
func TestAnEscalateWhoseSettingCannotBeReadWritesNothing(t *testing.T) {
	w := escalationWorld(t)
	before := w.counts(t)
	for name, f := range map[string]*fakeSettings{"unreadable": {err: errors.New("synthetic: the read failed")}, "no version": {by: map[string]recorder.HandoffSetting{"": {}}}} {
		w.w.Handoffs = f
		tx, err := w.trust.Begin(ctx(t))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.w.Write(ctx(t), tx, escalateRequest(t, 20)); err == nil {
			t.Errorf("%s: the decision was written", name)
		}
		if err := tx.Rollback(ctx(t)); err != nil {
			t.Fatal(err)
		}
	}
	if after := w.counts(t); after != before {
		t.Errorf("rows went from %+v to %+v", before, after)
	}
}

// Only an ESCALATE of its own is a handoff: no other decision asks for a setting.
func TestADecisionThatIsNoHandoffAsksForNoSetting(t *testing.T) {
	w := escalationWorld(t)
	disp := w.disposition(t, 1)
	f := &fakeSettings{by: map[string]recorder.HandoffSetting{"": {Version: 1}, capability: {Version: 1}}}
	w.w.Handoffs = f
	for name, r := range map[string]recorder.Request{"a REJECT": w.action(t, decide.Reject, ""), "a read": w.action(t, decide.Allow, ""),
		"a step": w.action(t, decide.Allow, disp, packEscalationCapabilities(t)[0])} {
		res, err := w.writeAndCommit(t, r)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if p := w.madeOf(t, string(res.Record.DecisionId)); p["handoff_setting"] != nil {
			t.Errorf("%s carries %v", name, p["handoff_setting"])
		}
	}
	if len(f.asked) != 0 {
		t.Errorf("the settings were asked for %q", f.asked)
	}
}

// An ESCALATE reached on a step of a handoff names that handoff's decision, so nobody opens, delivers or counts it as a second handoff.
func TestAnEscalateOnAStepOfAHandoffIsNoHandoffOfItsOwn(t *testing.T) {
	w := escalationWorld(t)
	disp := w.disposition(t, 1)
	f := &fakeSettings{by: map[string]recorder.HandoffSetting{"": {Version: 1}}}
	w.w.Handoffs = f
	r := w.action(t, decide.Escalate, "")
	r.IntentHash, r.IntentID, _ = w.intentOf(t, disp)
	r.HandoffStepOf = disp
	res, err := w.writeAndCommit(t, r)
	if err != nil {
		t.Fatal(err)
	}
	if p := w.madeOf(t, string(res.Record.DecisionId)); p["disposition_decision_id"] != disp || p["handoff_setting"] != nil || len(f.asked) != 0 {
		t.Errorf("payload %v (settings asked %q), want the disposition %s and no setting", p, f.asked, disp)
	}
}

func TestTheHandoffAnEscalateIsAStepOfMustBeItsOwnIntentsDisposition(t *testing.T) {
	w := escalationWorld(t)
	disp := w.disposition(t, 1)
	notEscalate, err := w.writeAndCommit(t, w.action(t, decide.Reject, ""))
	if err != nil {
		t.Fatal(err)
	}
	before := w.counts(t)
	other := w.action(t, decide.Escalate, "")
	other.HandoffStepOf = disp // another intent's
	rejected := w.action(t, decide.Escalate, "")
	rejected.IntentHash, rejected.IntentID, _ = w.intentOf(t, string(notEscalate.Record.DecisionId))
	rejected.HandoffStepOf = string(notEscalate.Record.DecisionId)
	missing := w.action(t, decide.Escalate, "")
	missing.HandoffStepOf = "dec_nosuchdecision"
	for name, r := range map[string]recorder.Request{"another intent's": other, "not an ESCALATE": rejected, "no such decision": missing} {
		if _, err := w.writeAndCommit(t, r); !errors.Is(err, recorder.ErrDispositionNotValid) {
			t.Errorf("%s: %v, want ErrDispositionNotValid", name, err)
		}
	}
	allow := w.action(t, decide.Allow, "")
	allow.HandoffStepOf = disp
	shape := w.action(t, decide.Escalate, "")
	shape.HandoffStepOf = "not a decision"
	for name, r := range map[string]recorder.Request{"an ALLOW": allow, "a malformed reference": shape} {
		if _, err := w.writeAndCommit(t, r); !errors.Is(err, recorder.ErrRequest) {
			t.Errorf("%s: %v, want ErrRequest", name, err)
		}
	}
	if after := w.counts(t); after != before {
		t.Errorf("a refusal changed the rows from %+v to %+v", before, after)
	}
}

type fakeHandoffModes struct {
	m     modes.Mode
	of    map[string]modes.Mode // the mode of one name ("" is the tenant); any other has m
	err   error
	asked []string
	noTx  bool
}

func (f *fakeHandoffModes) ModeInForce(_ context.Context, tx pgx.Tx, tenantID, capabilityID string) (modes.Mode, error) {
	f.asked = append(f.asked, tenantID+" "+capabilityID)
	f.noTx = f.noTx || tx == nil
	if m, ok := f.of[capabilityID]; ok {
		return m, f.err
	}
	return f.m, f.err
}

// A1855: an item of a capability in SHADOW is marked "would have handed off" and nothing is sent. The Record says which mode was in force when Trust decided; a later change of the mode changes no decision.
func TestAnEscalateNamesTheModeOfTheCapabilityItIsAbout(t *testing.T) {
	w := escalationWorld(t)
	n := 30
	for _, m := range []modes.Mode{modes.Off, modes.Read, modes.Shadow, modes.Assisted, modes.Governed} {
		f := &fakeHandoffModes{m: m}
		w.w.HandoffModes = f
		n++
		r := escalateRequest(t, n)
		r.HandoffCapabilityID = capability
		res, err := w.writeAndCommit(t, r)
		if err != nil {
			t.Fatal(err)
		}
		asked := []string{r.TenantID + " " + capability}
		if m < modes.Shadow { // nobody can open it, so the tenant's own mode is asked for too (A2121)
			asked = append(asked, r.TenantID+" ")
		}
		if p := w.madeOf(t, string(res.Record.DecisionId)); p["mode"] != m.String() || !slices.Equal(f.asked, asked) || f.noTx {
			t.Errorf("%s: the event says %v (asked %q, without the transaction: %v)", m, p["mode"], f.asked, f.noTx)
		}
	}
}

// A1855, A1891: a handoff about no capability (an unclear target, an outage before a plan) names a mode too, or nobody could ever open it. The mode of no capability is asked for with an empty name.
func TestAnEscalateAboutNoCapabilityNamesAMode(t *testing.T) {
	w := escalationWorld(t)
	for i, m := range []modes.Mode{modes.Shadow, modes.Assisted} {
		f := &fakeHandoffModes{m: m}
		w.w.HandoffModes = f
		for n, r := range map[string]recorder.Request{"a complete basis": escalateRequest(t, 40+i), "an early one": earlyRequest(t, []string{turnA, turnB}[i], principalA)} {
			f.asked = nil
			res, err := w.writeAndCommit(t, r)
			if err != nil {
				t.Fatal(err)
			}
			if p := w.madeOf(t, string(res.Record.DecisionId)); p["mode"] != m.String() || len(f.asked) != 1 || f.asked[0] != r.TenantID+" " || f.noTx {
				t.Errorf("%s: the event says %v (asked %q), want %s", n, p["mode"], f.asked, m)
			}
		}
	}
}

func TestOnlyAHandoffNamesAMode(t *testing.T) {
	w := escalationWorld(t)
	disp := w.disposition(t, 1)
	f := &fakeHandoffModes{m: modes.Governed}
	w.w.HandoffModes = f
	stepOf := w.action(t, decide.Escalate, "")
	stepOf.IntentHash, stepOf.IntentID, _ = w.intentOf(t, disp)
	stepOf.HandoffStepOf, stepOf.HandoffCapabilityID = disp, capability
	allowed := w.action(t, decide.Allow, "")
	allowed.HandoffCapabilityID = capability
	for name, r := range map[string]recorder.Request{"an ESCALATE of a step": stepOf, "an ALLOW": allowed} {
		res, err := w.writeAndCommit(t, r)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if p := w.madeOf(t, string(res.Record.DecisionId)); p["mode"] != nil {
			t.Errorf("%s names the mode %v", name, p["mode"])
		}
	}
	if len(f.asked) != 0 {
		t.Errorf("the mode was asked for %q", f.asked)
	}
}

// A mode that cannot be read is an error: without it a matter in SHADOW would look like one that may be sent.
func TestAnEscalateWhoseModeCannotBeReadWritesNothing(t *testing.T) {
	w := escalationWorld(t)
	before := w.counts(t)
	w.w.HandoffModes = &fakeHandoffModes{m: modes.Governed, err: errors.New("synthetic: the read failed")}
	r := escalateRequest(t, 41)
	r.HandoffCapabilityID = capability
	tx, err := w.trust.Begin(ctx(t))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.w.Write(ctx(t), tx, r); err == nil {
		t.Error("the decision was written")
	}
	if err := tx.Rollback(ctx(t)); err != nil {
		t.Fatal(err)
	}
	if after := w.counts(t); after != before {
		t.Errorf("rows went from %+v to %+v", before, after)
	}
}

// The Record says what an ESCALATE is about with its target masked, for the console to show, or that the target is not confirmed (A2044). What is not known is not named, and a step's ESCALATE, which is no handoff, says nothing.
func TestAnEscalateSaysWhatItsHandoffIsAbout(t *testing.T) {
	w := escalationWorld(t)
	disp := w.disposition(t, 30)
	full := recorder.HandoffMatter{Unresolved: capability, TargetConfirmed: true, TargetMasked: "syn.item:****8213", EvidenceRef: "ctx_01"}
	step := w.action(t, decide.Escalate, "")
	step.IntentHash, step.IntentID, _ = w.intentOf(t, disp)
	step.HandoffStepOf, step.HandoffMatter = disp, full
	part, none := escalateRequest(t, 32), escalateRequest(t, 33)
	part.HandoffMatter = recorder.HandoffMatter{Unresolved: capability}
	whole := escalateRequest(t, 31)
	whole.HandoffMatter = full
	for name, c := range map[string]struct {
		r    recorder.Request
		want string
	}{
		"everything known": {whole, fmt.Sprint(map[string]any{"unresolved": capability, "target_confirmed": true, "target_masked": "syn.item:****8213", "evidence_ref": "ctx_01"})},
		"a part known":     {part, fmt.Sprint(map[string]any{"unresolved": capability, "target_confirmed": false})},
		"nothing known":    {none, fmt.Sprint(map[string]any{"target_confirmed": false})},
		"a step":           {step, "<nil>"},
	} {
		res, err := w.writeAndCommit(t, c.r)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if got := fmt.Sprint(w.madeOf(t, string(res.Record.DecisionId))["handoff"]); got != c.want {
			t.Errorf("%s: %s, want %s", name, got, c.want)
		}
	}
}

// AGENT-13: the Writer is the last door before a Record nobody can change, so it takes no target that is not masked, and no free text.
func TestAnUnmaskedTargetIsNeverWritten(t *testing.T) {
	w := escalationWorld(t)
	before := w.counts(t)
	for name, m := range map[string]recorder.HandoffMatter{
		"a raw target": {TargetConfirmed: true, TargetMasked: "syn.item:TX88213"}, "five characters": {TargetConfirmed: true, TargetMasked: "syn.item:****88213"}, "no mask": {TargetConfirmed: true, TargetMasked: "syn.item:8213"},
		"a second line": {TargetConfirmed: true, TargetMasked: "syn.item:****8213\n"}, "a target nobody confirmed": {TargetMasked: "syn.item:****8213"}, "evidence of one nobody confirmed": {EvidenceRef: "ctx_01"},
		"text": {Unresolved: "please call me"}, "two references": {TargetConfirmed: true, EvidenceRef: "ctx_01,ctx_02"},
	} {
		r := escalateRequest(t, 40)
		r.HandoffMatter = m
		tx, err := w.trust.Begin(ctx(t))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.w.Write(ctx(t), tx, r); !errors.Is(err, recorder.ErrRequest) {
			t.Errorf("%s: %v, want ErrRequest", name, err)
		}
		if err := tx.Rollback(ctx(t)); err != nil {
			t.Fatal(err)
		}
	}
	if after := w.counts(t); after != before {
		t.Errorf("rows went from %+v to %+v", before, after)
	}
}

// A2121: a handoff of a capability that is OFF or READ can be opened by nobody. The Record says whether the tenant was live, which the console needs to raise it, and the caller is told, once. In a mode that can be opened,
// and in SHADOW, there is nothing to tell.
func TestAHandoffNobodyCanOpenSaysWhetherTheTenantWasLive(t *testing.T) {
	w := escalationWorld(t)
	n := 60
	for _, c := range []struct {
		capability, tenant modes.Mode
		said               any
		told               *recorder.HandoffUnopenable
	}{
		{modes.Off, modes.Assisted, "ASSISTED", &recorder.HandoffUnopenable{Mode: modes.Off, Raised: true}}, {modes.Read, modes.Assisted, "ASSISTED", &recorder.HandoffUnopenable{Mode: modes.Read, Raised: true}},
		{modes.Off, modes.Shadow, "SHADOW", &recorder.HandoffUnopenable{Mode: modes.Off}}, {modes.Read, modes.Shadow, "SHADOW", &recorder.HandoffUnopenable{Mode: modes.Read}},
		{modes.Shadow, modes.Assisted, nil, nil}, {modes.Assisted, modes.Assisted, nil, nil}, {modes.Governed, modes.Assisted, nil, nil},
	} {
		w.w.HandoffModes = &fakeHandoffModes{m: c.capability, of: map[string]modes.Mode{"": c.tenant}}
		n++
		r := escalateRequest(t, n)
		r.HandoffCapabilityID = capability
		res, err := w.writeAndCommit(t, r)
		if err != nil {
			t.Fatal(err)
		}
		if p := w.madeOf(t, string(res.Record.DecisionId)); p["tenant_mode"] != c.said {
			t.Errorf("%s in a tenant at %s: the event says %v, want %v", c.capability, c.tenant, p["tenant_mode"], c.said)
		}
		if (res.Unopenable == nil) != (c.told == nil) || c.told != nil && *res.Unopenable != *c.told {
			t.Errorf("%s in a tenant at %s: the caller is told %+v, want %+v", c.capability, c.tenant, res.Unopenable, c.told)
		}
		again, err := w.writeAndCommit(t, r)
		if err != nil || again.Record.DecisionId != res.Record.DecisionId || again.Unopenable != nil {
			t.Errorf("the same decision again: %v, told %+v; want the stored one and nothing told", err, again.Unopenable)
		}
	}
}

func TestAHandoffWhoseTenantsModeCannotBeReadWritesNothing(t *testing.T) {
	w := escalationWorld(t)
	before := w.counts(t)
	w.w.HandoffModes = tenantUnread{}
	r := escalateRequest(t, 70)
	r.HandoffCapabilityID = capability
	tx, err := w.trust.Begin(ctx(t))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.w.Write(ctx(t), tx, r); !errors.Is(err, errTenantUnread) {
		t.Errorf("%v, want the error of the read", err)
	}
	if err := tx.Rollback(ctx(t)); err != nil {
		t.Fatal(err)
	}
	if after := w.counts(t); after != before {
		t.Errorf("rows went from %+v to %+v", before, after)
	}
}

var errTenantUnread = errors.New("synthetic: the tenant's settings could not be read")

type tenantUnread struct{}

func (tenantUnread) ModeInForce(_ context.Context, _ pgx.Tx, _, capabilityID string) (modes.Mode, error) {
	if capabilityID == "" {
		return modes.Off, errTenantUnread
	}
	return modes.Off, nil
}
