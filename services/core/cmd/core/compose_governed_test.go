package main

// The governed-write gate over the real fintech pack (GW1, A1320; REQ-TRU-014, INV-31, INV-32, INV-20, AGENT-16). The pack's lattice, limits and reason codes are read as data; the meter is a
// fake that stands for exposure_read; every value is SYNTHETIC.

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpack"
	"github.com/Noemai-org/noema/services/core/platform/packload"
	"github.com/Noemai-org/noema/services/core/trust/finality"
	"github.com/Noemai-org/noema/services/core/trust/intake"
	"github.com/Noemai-org/noema/services/core/trust/lattice"
)

var govCap = firstPackID("cap.reverse_failed_debit")

type fakeMeter struct {
	used, limit int64
	declared    bool
	err         error
}

func (f fakeMeter) Read(context.Context, string, string) (int64, int64, bool, error) {
	return f.used, f.limit, f.declared, f.err
}

func govGate(t *testing.T, m ExposureReader) *governedGate {
	t.Helper()
	dir := psrcCopy(t)
	p, err := packload.Load(dir, psrcManifest, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	pk, err := trustpack.LoadVerifiedWithLimits(p.Pack, p.ActionGraphs, p.Limits)
	if err != nil {
		t.Fatal(err)
	}
	g, err := newGovernedGate(pk, m)
	if err != nil || g == nil {
		t.Fatalf("gate %v %v", g, err)
	}
	g.slots = slotStub{} // A1437: the slot view the composition plugs in; here no earlier dispatch is held
	return g
}

// slotStub stands for the Execution side's slot view (tested over the database with the Execution package's own tests). It answers held and err, and keeps the keys it was asked.
type slotStub struct {
	held bool
	err  error
	keys *[]string
}

func (s slotStub) Unresolved(_ context.Context, tenantID, key string) (bool, error) {
	if s.keys != nil {
		*s.keys = append(*s.keys, tenantID+"|"+key)
	}
	return s.held, s.err
}

// govGateDeclaring is govGate over a lattice that declares where the sealed original names its write (A1338), as a pack that supports a remedy would.
func govGateDeclaring(t *testing.T, m ExposureReader) *governedGate {
	t.Helper()
	g := govGate(t, m)
	for _, raw := range g.pack.LimitsFiles() {
		var doc map[string]any
		if json.Unmarshal(raw, &doc) != nil || doc["original"] == nil {
			continue
		}
		doc["original"].(map[string]any)["watch"] = map[string]any{"key": "k_field", "correlation": "c_field", "capability": "p_field", "target": "t_field"}
		edited, _ := json.Marshal(doc)
		tbl, err := lattice.Load(edited)
		if err != nil {
			t.Fatal(err)
		}
		g.table = tbl
		return g
	}
	t.Fatal("the pack declares no original")
	return nil
}

// govGateUndeclaring is govGate over a lattice whose original write names no members (the pack declares none, A1338): a remedy is never allowed over it.
func govGateUndeclaring(t *testing.T, m ExposureReader) *governedGate {
	t.Helper()
	g := govGate(t, m)
	for _, raw := range g.pack.LimitsFiles() {
		var doc map[string]any
		if json.Unmarshal(raw, &doc) != nil || doc["original"] == nil {
			continue
		}
		delete(doc["original"].(map[string]any), "watch")
		edited, _ := json.Marshal(doc)
		tbl, err := lattice.Load(edited)
		if err != nil {
			t.Fatal(err)
		}
		g.table = tbl
		return g
	}
	t.Fatal("the pack declares no original")
	return nil
}

func govQuery(class string, value int64, unit string) intake.GovernedQuery {
	return intake.GovernedQuery{TenantID: "ten_aa", CapabilityID: govCap, Classification: class, Step: intake.PlanStep{CapabilityID: govCap, TargetRef: "TX1", Magnitude: &intake.PlanMagnitude{Value: value, Unit: unit}},
		Original: &intake.PlanMagnitude{Value: value, Unit: unit, Ref: &intake.OriginalRef{Key: "key", CorrelationID: "corr", Capability: "cap", TargetRef: "ref", Finality: "IRREVOCABLE"}}} // the fixture states its finality (A1353): unset would be UNDECLARED
}

func TestGovernedGateAnswersFromThePackAndTheMeter(t *testing.T) {
	t.Parallel()
	g := govGateDeclaring(t, fakeMeter{used: 0, limit: 500000000, declared: true})
	unit := g.limits.Limits.Unit
	r := g.table.Reasons()
	cases := []struct {
		name  string
		class string
		val   int64
		unit  string
		want  finality.Disposition
		code  string
		res   int64
	}{
		{"confirmed absence with room is eligible and reserves", "REJECTED_CONFIRMED", 250000, unit, finality.Eligible, "", 250000},
		{"a confirmed success is rejected", "SUCCESS_CONFIRMED", 250000, unit, finality.Reject, r.Reject, 0},
		{"a correction that exists is rejected", "REVERSED_CONFIRMED", 250000, unit, finality.Reject, r.Reject, 0},
		{"a frozen contradictory state escalates", "CONTRADICTORY_STATE", 250000, unit, finality.Escalate, r.NotEstablished, 0},
		{"an unmapped classification does not establish finality", "NO_SUCH_CLASS", 250000, unit, finality.Wait, r.NotEstablished, 0},
		{"another unit escalates", "REJECTED_CONFIRMED", 250000, "XXX", finality.Escalate, r.NotEstablished, 0},
		{"no magnitude escalates", "REJECTED_CONFIRMED", 0, unit, finality.Escalate, r.NotEstablished, 0},
	}
	for _, c := range cases {
		a, err := g.Evaluate(context.Background(), govQuery(c.class, c.val, c.unit))
		if err != nil || !a.Governed || a.Disposition != c.want || a.ReasonCode != c.code || a.Reserve != c.res {
			t.Errorf("%s: %+v %v", c.name, a, err)
		}
	}
}

func TestGovernedGateEscalatesWhenTheEnvelopeIsFull(t *testing.T) {
	t.Parallel()
	g := govGateDeclaring(t, fakeMeter{used: 499999999, limit: 500000000, declared: true})
	a, err := g.Evaluate(context.Background(), govQuery("REJECTED_CONFIRMED", 250000, g.limits.Limits.Unit))
	if err != nil || a.Disposition != finality.Escalate || a.ReasonCode != g.table.Reasons().EnvelopeFull || a.Reserve != 0 {
		t.Fatalf("%+v %v", a, err)
	}
}

func TestGovernedGateIsClosedWhenTheMeterCannotBeRead(t *testing.T) {
	t.Parallel()
	g := govGateDeclaring(t, fakeMeter{err: errors.New("down")})
	if a, err := g.Evaluate(context.Background(), govQuery("REJECTED_CONFIRMED", 250000, g.limits.Limits.Unit)); !errors.Is(err, ErrGovernedGate) || a.Governed {
		t.Fatalf("%+v %v", a, err)
	}
}

func TestGovernedGateLeavesAnUngovernedCapabilityAlone(t *testing.T) {
	t.Parallel()
	g := govGate(t, fakeMeter{})
	q := govQuery("REJECTED_CONFIRMED", 1, g.limits.Limits.Unit)
	q.CapabilityID = "x.cap.other"
	if a, err := g.Evaluate(context.Background(), q); err != nil || a.Governed {
		t.Fatalf("%+v %v", a, err)
	}
}

// A1337 (REQ-TRU-015; INV-34; AGENT-16): a remedy strictly above the pack's approval threshold is eligible and needs a person; one at the threshold does not.
func TestGovernedGateAsksForAnApprovalStrictlyAboveTheThresholdOnly(t *testing.T) {
	t.Parallel()
	g := govGateDeclaring(t, fakeMeter{used: 0, limit: 500000000, declared: true})
	unit, above := g.limits.Limits.Unit, g.limits.Limits.ApprovalAbove
	for _, c := range []struct {
		name string
		val  int64
		want bool
	}{{"at the threshold", above, false}, {"one minor unit above it", above + 1, true}} {
		a, err := g.Evaluate(context.Background(), govQuery("REJECTED_CONFIRMED", c.val, unit))
		if err != nil || a.Disposition != finality.Eligible || a.Confirm != c.want {
			t.Errorf("%s: %+v %v; want eligible with confirm %v", c.name, a, err, c.want)
		}
	}
}

// A1337: the terms of a governed approval are the pack's: the requirement and the texts of its packet labels, the descriptor's summary and magnitude parameter, and the validity of its limits.
func TestTheGovernedTermsAreThePacksAndEveryGovernedCapabilityHasThem(t *testing.T) {
	t.Parallel()
	dir := psrcCopy(t)
	p, err := packload.Load(dir, psrcManifest, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	pk, err := trustpack.LoadVerifiedWithLimits(p.Pack, p.ActionGraphs, p.Limits)
	if err != nil {
		t.Fatal(err)
	}
	pk = pk.WithPacketLabels(p.PacketLabels)
	pol, err := newPackConfirmationPolicy(pk, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	got, err := pol.GovernedTerms(context.Background(), intake.AdmittedIntent{RequestedCapability: govCap})
	if err != nil || !got.Required || got.Requirement != "MAKER_CHECKER" || got.Packet == nil || got.Packet.ExecutedParam == "" || got.Packet.OnApprove == "" ||
		got.Packet.DerivationLabel == "" || got.Packet.ReasonCode == "" || got.Packet.Summary == "" || got.ExpiresIn <= 0 || got.ExpiresIn > time.Hour {
		t.Fatalf("%+v %v; want the pack's terms for a governed approval", got, err)
	}
	if none, err := pol.GovernedTerms(context.Background(), intake.AdmittedIntent{RequestedCapability: "no.such.capability"}); err != nil || none.Required {
		t.Fatalf("%+v %v; want no terms for a capability the pack governs no write of", none, err)
	}
}

// A1338 (REQ-TRU-013; INV-02; fail closed): a pack whose lattice declares no original write cannot have a remedy allowed, and neither can a remedy whose sealed original named none.
func TestGovernedGateAllowsNoRemedyWithoutADeclaredOriginalWrite(t *testing.T) {
	t.Parallel()
	m := fakeMeter{used: 0, limit: 500000000, declared: true}
	for _, c := range []struct {
		name string
		g    *governedGate
		edit func(q *intake.GovernedQuery)
	}{
		{"the pack declares none", govGateUndeclaring(t, m), func(*intake.GovernedQuery) {}},
		{"the sealed original named none", govGateDeclaring(t, m), func(q *intake.GovernedQuery) { q.Original.Ref = nil }},
		{"there is no sealed original", govGateDeclaring(t, m), func(q *intake.GovernedQuery) { q.Original = nil }},
	} {
		q := govQuery("REJECTED_CONFIRMED", 250000, c.g.limits.Limits.Unit)
		c.edit(&q)
		a, err := c.g.Evaluate(context.Background(), q)
		if err != nil || a.Disposition != finality.Escalate || a.ReasonCode != c.g.table.Reasons().NotEstablished || a.Reserve != 0 {
			t.Errorf("%s: %+v %v", c.name, a, err)
		}
	}
}

// A1353 (INV-32; fail closed): what the sealed original states about its finality decides which variant of the row applies; an absent, unknown or mis-cased value is UNDECLARED, never irrevocable, and no
// stated value allows a remedy that the irrevocable one would not.
func TestTheStatedFinalityDecidesTheVariantAndUnsetIsNeverIrrevocable(t *testing.T) {
	t.Parallel()
	unit := govGateDeclaring(t, fakeMeter{}).limits.Limits.Unit
	meters := map[string]fakeMeter{"room": {used: 0, limit: 500000000, declared: true}, "full": {used: 499999999, limit: 500000000, declared: true}, "none declared": {declared: false}}
	for meterName, m := range meters {
		g := govGateDeclaring(t, m)
		answer := func(stated string) intake.GovernedAnswer {
			q := govQuery("REJECTED_CONFIRMED", 250000, unit)
			q.Original.Ref.Finality = stated
			a, err := g.Evaluate(context.Background(), q)
			if err != nil {
				t.Fatalf("%s %q: %v", meterName, stated, err)
			}
			return a
		}
		irrevocable := answer("IRREVOCABLE")
		for _, stated := range []string{"", "UNDECLARED", "REVOCABLE", "irrevocable", "FINAL", " IRREVOCABLE", "REVOCABLE_WITHIN"} {
			a := answer(stated)
			if a.Disposition == finality.Eligible && irrevocable.Disposition != finality.Eligible {
				t.Errorf("%s, stated %q: allowed where the irrevocable one is not: %+v vs %+v", meterName, stated, a, irrevocable)
			}
			if stated != "REVOCABLE" && a.Disposition != finality.Escalate {
				t.Errorf("%s, stated %q: want ESCALATE (undeclared fails closed), got %+v", meterName, stated, a)
			}
			if stated != "REVOCABLE" && a.ReasonCode != g.table.Reasons().NotEstablished || a.Reserve != 0 && stated != "REVOCABLE" {
				t.Errorf("%s, stated %q: %+v", meterName, stated, a)
			}
		}
		rev := answer("REVOCABLE")
		switch meterName {
		case "room": // exposure is recorded per the existing gate: the remedy fits the envelope and reserves
			if rev.Disposition != finality.Eligible || rev.Reserve != 250000 {
				t.Errorf("revocable with room: %+v", rev)
			}
		default: // revocable without room, or with no envelope: escalates, never allows
			if rev.Disposition != finality.Escalate || rev.Reserve != 0 {
				t.Errorf("revocable, %s: %+v", meterName, rev)
			}
		}
	}
}

// RCV-06, A1437 (REQ-TRU-014, REQ-RCV-003; INV-07, INV-17, AGENT-08): when the action's effect slot already holds an earlier dispatch whose outcome is not resolved, the gate answers "not
// established" by its existing branch: a governed ESCALATE with the pack's existing absence code, no reservation and no new ALLOW, whatever the classification says. The slot asked is the one the
// grant would name: the tenant's, with the capability's family and the step's target.
func TestA1437AnUnresolvedEarlierDispatchIsNotEstablished(t *testing.T) {
	t.Parallel()
	for _, class := range []string{"REJECTED_CONFIRMED", "SUCCESS_CONFIRMED", "NO_SUCH_CLASS"} {
		var asked []string
		g := govGateDeclaring(t, fakeMeter{used: 0, limit: 500000000, declared: true})
		g.slots = slotStub{held: true, keys: &asked}
		a, err := g.Evaluate(context.Background(), govQuery(class, 250000, g.limits.Limits.Unit))
		if err != nil || !a.Governed || a.Disposition != finality.Escalate || a.ReasonCode != g.table.Reasons().NotEstablished || a.Reserve != 0 || a.Confirm {
			t.Errorf("%s: %+v %v; want a governed ESCALATE with the absence code and no reservation", class, a, err)
		}
		if want := "ten_aa|" + g.families[govCap] + ":TX1"; len(asked) != 1 || asked[0] != want || g.families[govCap] == "" {
			t.Errorf("%s: slots asked %v; want [%s]", class, asked, want)
		}
	}
}

// A1437: a slot that holds nothing changes no answer (the cases of TestGovernedGateAnswersFromThePackAndTheMeter run with it); a slot that cannot be read, no slot view, or a target that forms
// no key fails closed, never as a free slot.
func TestA1437ASlotThatCannotBeReadClosesTheGate(t *testing.T) {
	t.Parallel()
	for name, fix := range map[string]func(*governedGate, *intake.GovernedQuery){
		"the read fails": func(g *governedGate, _ *intake.GovernedQuery) {
			g.slots = slotStub{err: errors.New("synthetic slot read failure")}
		},
		"no slot view":         func(g *governedGate, _ *intake.GovernedQuery) { g.slots = nil },
		"no target":            func(_ *governedGate, q *intake.GovernedQuery) { q.Step.TargetRef = "" },
		"a family of no write": func(g *governedGate, _ *intake.GovernedQuery) { g.families = map[string]string{} },
	} {
		g := govGateDeclaring(t, fakeMeter{used: 0, limit: 500000000, declared: true})
		q := govQuery("REJECTED_CONFIRMED", 250000, g.limits.Limits.Unit)
		fix(g, &q)
		if a, err := g.Evaluate(context.Background(), q); !errors.Is(err, ErrGovernedGate) || a.Governed {
			t.Errorf("%s: %+v %v; want ErrGovernedGate", name, a, err)
		}
	}
}

// rsView answers a fixed slot reading and records the tenant it was asked for.
type rsView struct {
	held  bool
	asked []string
}

func (v *rsView) SlotHeld(ctx context.Context, tenantID, key string) (bool, error) {
	return v.SlotUnresolved(ctx, tenantID, key)
}

func (v *rsView) SlotUnresolved(_ context.Context, tenantID, _ string) (bool, error) {
	v.asked = append(v.asked, tenantID)
	return v.held, nil
}

// A1437, INV-12: a tenant with no slot view (absent or nil) closes the gate; it never borrows another tenant's view and never reads as "nothing held".
func TestA1437ATenantWithNoSlotViewClosesTheGateAndNeverBorrowsAnother(t *testing.T) {
	t.Parallel()
	other := &rsView{held: false}
	for name, views := range map[string]map[string]slotReader{
		"absent": {"ten_other": other},
		"nil":    {"ten_mine": nil, "ten_other": other},
	} {
		held, err := tenantSlots{views: views, timeout: time.Second}.Unresolved(context.Background(), "ten_mine", "slot_key")
		if !errors.Is(err, ErrGovernedGate) || held {
			t.Errorf("%s: %v, %v; want ErrGovernedGate", name, held, err)
		}
	}
	if len(other.asked) != 0 {
		t.Fatalf("another tenant's view was asked: %v", other.asked)
	}
	mine := &rsView{held: true}
	held, err := tenantSlots{views: map[string]slotReader{"ten_mine": mine, "ten_other": other}, timeout: time.Second}.Unresolved(context.Background(), "ten_mine", "slot_key")
	if err != nil || !held || len(mine.asked) != 1 || mine.asked[0] != "ten_mine" || len(other.asked) != 0 {
		t.Fatalf("%v, %v, mine asked %v, other asked %v; want the tenant's own view only", held, err, mine.asked, other.asked)
	}
}
