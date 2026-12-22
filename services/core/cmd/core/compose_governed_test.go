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
	return g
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
	return intake.GovernedQuery{TenantID: "ten_aa", CapabilityID: govCap, Classification: class, Step: intake.PlanStep{CapabilityID: govCap, Magnitude: &intake.PlanMagnitude{Value: value, Unit: unit}},
		Original: &intake.PlanMagnitude{Value: value, Unit: unit, Ref: &intake.OriginalRef{Key: "key", CorrelationID: "corr", Capability: "cap", TargetRef: "ref", Finality: "IRREVOCABLE"}}} // the fixture states its finality (A1353): unset would be UNDECLARED
}

func TestGovernedGateAnswersFromThePackAndTheMeter(t *testing.T) {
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
	g := govGateDeclaring(t, fakeMeter{used: 499999999, limit: 500000000, declared: true})
	a, err := g.Evaluate(context.Background(), govQuery("REJECTED_CONFIRMED", 250000, g.limits.Limits.Unit))
	if err != nil || a.Disposition != finality.Escalate || a.ReasonCode != g.table.Reasons().EnvelopeFull || a.Reserve != 0 {
		t.Fatalf("%+v %v", a, err)
	}
}

func TestGovernedGateIsClosedWhenTheMeterCannotBeRead(t *testing.T) {
	g := govGateDeclaring(t, fakeMeter{err: errors.New("down")})
	if a, err := g.Evaluate(context.Background(), govQuery("REJECTED_CONFIRMED", 250000, g.limits.Limits.Unit)); !errors.Is(err, ErrGovernedGate) || a.Governed {
		t.Fatalf("%+v %v", a, err)
	}
}

func TestGovernedGateLeavesAnUngovernedCapabilityAlone(t *testing.T) {
	g := govGate(t, fakeMeter{})
	q := govQuery("REJECTED_CONFIRMED", 1, g.limits.Limits.Unit)
	q.CapabilityID = "x.cap.other"
	if a, err := g.Evaluate(context.Background(), q); err != nil || a.Governed {
		t.Fatalf("%+v %v", a, err)
	}
}

// A1337 (REQ-TRU-015; INV-34; AGENT-16): a remedy strictly above the pack's approval threshold is eligible and needs a person; one at the threshold does not.
func TestGovernedGateAsksForAnApprovalStrictlyAboveTheThresholdOnly(t *testing.T) {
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
