package main

// A1649 (REQ-EXP-001, REQ-EXP-002, INV-13, INV-14): the explainer's facts of an outcome use the fact kinds of the pack that owns it. With the REAL fin and acct packs in one tenant's set, a source is built
// for the acct pack from its own vocabulary and answers its outcome with the subject's identifier suffix as a KNOWN fact, and the router gives a decision to the source whose pack owns the outcome.
// The rows, the tenant and the locale seam are SYNTHETIC; the packs are the files on main.

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/explanation"
	"github.com/Noemai-org/noema/services/core/explanation/factsource/rowreader"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/trust/packset"
)

type rowsFake struct{ rows rowreader.Rows }

func (r rowsFake) Read(context.Context, string, string) (rowreader.Rows, error) { return r.rows, nil }

type localeFake struct{}

func (localeFake) Locale(context.Context, explanation.Subject, string) (string, error) {
	return "en-NG", nil
}

func explainerRealSet(t *testing.T) packset.Set {
	t.Helper()
	root, manifests, hashes := realPackRoot(t)
	l, err := newDirPackLoader(mapEnv(root, manifests))
	if err != nil {
		t.Fatal(err)
	}
	var bindings []packset.Binding
	var verified []packset.Verified
	for _, rp := range realPacks {
		v, err := l.Load(rp.ref)
		if err != nil {
			t.Fatal(err)
		}
		bindings = append(bindings, packset.Binding{Ref: rp.ref, ManifestSHA256: hashes[rp.ref], Locale: "en-NG"})
		verified = append(verified, v)
	}
	set, err := packset.Resolve(bindings, verified)
	if err != nil {
		t.Fatal(err)
	}
	return set
}

const (
	acctOutcomeID = "acct.outcome.contact_channel.updated"
	acctSubject   = "syn.subject:CUS7216"
)

func acctRows(verdict string) rowreader.Rows {
	return rowreader.Rows{DecisionID: "dec_01", CorrelationID: "corr_01", Classification: "REJECTED_CONFIRMED", SubjectRef: acctSubject, DecisionOutcome: string(contracts.EnumsV1DecisionOutcomeALLOW),
		Executions: []rowreader.Execution{{GrantID: "grt_01", CapabilityID: "acct.cap.update_contact_channel", OwnGrant: true, ReceiptID: "rcp_01", State: "ACKNOWLEDGED", Verdict: verdict, OutcomeID: acctOutcomeID}}}
}

func TestTheAcctPacksOwnFactKindsExplainItsOutcomeAndTheRouterAsksTheSourceThatOwnsIt(t *testing.T) {
	zone, err := time.LoadLocation("Africa/Lagos")
	if err != nil {
		t.Fatal(err)
	}
	set := explainerRealSet(t)
	clk := clock.NewManual(time.Date(2026, 11, 12, 10, 0, 0, 0, time.UTC))
	base := rowreader.Config{Label: "SYNTHETIC", CaseCapability: "syn.cap.case", Locales: []string{"en-NG"}, ExplainsByVerdict: map[string]bool{acctOutcomeID: true}}
	reader := rowsFake{rows: acctRows("ACHIEVED")}
	others, err := extraSources(map[string]packset.Set{"ten_aa": set}, "syn", "en-NG", zone, base, reader, localeFake{}, clk)
	if err != nil || len(others) != len(realPacks) {
		t.Fatalf("extra sources %d, %v; want one for each real pack that carries a vocabulary (%d)", len(others), err, len(realPacks))
	}
	sub := explanation.Subject{TenantID: "ten_aa", PrincipalID: "usr_01"}
	var f contracts.ExplanationFactsV3
	owners := 0
	for _, src := range others {
		out, err := src.Facts(context.Background(), sub, "dec_01")
		if errors.Is(err, rowreader.ErrOtherOutcome) {
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		f, owners = out, owners+1
	}
	if owners != 1 {
		t.Fatalf("%d sources answered the outcome; want the one source of its pack", owners)
	}
	var got []string
	for _, x := range f.Facts {
		if x.FactStatus == contracts.ExplanationFactsV3FactsItemFactStatusKNOWN {
			got = append(got, x.Kind+"="+x.ValueMasked)
		}
	}
	if string(f.OutcomeId) != acctOutcomeID || f.Classification != "ACHIEVED" || len(got) != 1 || got[0] != "profile.identifier=ending 7216" {
		t.Errorf("outcome %q variant %q known facts %v; want the acct outcome, the verdict ACHIEVED and the one KNOWN profile.identifier fact", f.OutcomeId, f.Classification, got)
	}
	// An outcome no pack owns: every source refuses it, and the router ends with the refusal.
	other := acctRows("ACHIEVED")
	other.Executions[0].OutcomeID = "syn.outcome.other"
	routed := routedFacts{}
	srcs, err := extraSources(map[string]packset.Set{"ten_aa": set}, "syn", "en-NG", zone, base, rowsFake{rows: other}, localeFake{}, clk)
	if err != nil {
		t.Fatal(err)
	}
	routed = append(routed, srcs...)
	if _, err := routed.Facts(context.Background(), sub, "dec_01"); !errors.Is(err, rowreader.ErrOtherOutcome) {
		t.Errorf("no source owns the outcome: %v; want ErrOtherOutcome", err)
	}
	if yes, err := routed.ExplainsReject(context.Background(), sub, "dec_01"); err != nil || yes {
		t.Errorf("a source that explains no REJECT: %v, %v; want false", yes, err)
	}
	if yes, err := (routedFacts{}).ExplainsReject(context.Background(), sub, "dec_01"); err != nil || yes {
		t.Errorf("no source: %v, %v; want false", yes, err)
	}
}

// A1949 (INV-14): the capability whose receipt acknowledges an opened target is the one each pack binds, whatever the base configuration says, and a pack that binds none shows no target.
func TestEachPacksSourceTakesTheOpeningCapabilityFromItsOwnArchetypes(t *testing.T) {
	zone, err := time.LoadLocation("Africa/Lagos")
	if err != nil {
		t.Fatal(err)
	}
	ack := "TGT-SYNTHETIC-01"
	clk := clock.NewManual(time.Date(2026, 11, 12, 10, 0, 0, 0, time.UTC))
	shipped := workItemsPackBytes(t)
	sets := map[string]packset.Set{"ten_aa": routeSet(t, map[string]map[string][]byte{"fin@1": membersOf(workItemsVerified(t))})}
	opens := packCap(t, shipped, opensTarget)
	o, err := newPackOutcomes(shipped)
	if err != nil {
		t.Fatal(err)
	}
	for capability, want := range map[string]bool{opens: true, packCap(t, shipped, addsEvidence): false, "": false} {
		rows := rowreader.Rows{DecisionID: "dec_01", CorrelationID: "corr_01", Classification: "REJECTED_CONFIRMED", SubjectRef: acctSubject, DecisionOutcome: string(contracts.EnumsV1DecisionOutcomeALLOW),
			Executions: []rowreader.Execution{{GrantID: "grt_01", CapabilityID: capability, OwnGrant: true, ReceiptID: "rcp_01", State: "ACKNOWLEDGED", Verdict: "ACHIEVED", OutcomeID: o.bindings[opens].OutcomeID, ExternalAck: &ack}}}
		base := rowreader.Config{Label: "SYNTHETIC", CaseCapability: "syn.cap.other", Locales: []string{"en-NG"}, ExplainsByVerdict: map[string]bool{o.bindings[opens].OutcomeID: true}}
		srcs, err := extraSources(sets, "syn", "en-NG", zone, base, rowsFake{rows: rows}, localeFake{}, clk)
		if err != nil {
			t.Fatal(err)
		}
		f, err := routedFacts(srcs).Facts(context.Background(), explanation.Subject{TenantID: "ten_aa", PrincipalID: "usr_01"}, "dec_01")
		if err != nil {
			t.Fatal(err)
		}
		shown := false
		for _, x := range f.Facts {
			shown = shown || (x.FactStatus == contracts.ExplanationFactsV3FactsItemFactStatusKNOWN && x.ValueMasked == ack)
		}
		if shown != want {
			t.Errorf("a receipt of %q: the target is shown %v, want %v (%+v)", capability, shown, want, f.Facts)
		}
	}
}
