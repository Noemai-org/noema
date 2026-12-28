package main

// AMB-02 (A803 item 2, A1290, A1297, A1161; REQ-AMB-004, REQ-SEC-004; INV-06, INV-16, INV-21): the id of a candidate set and the pack set that answers for a tenant. All data is SYNTHETIC.

import (
	"context"
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/candidaterank"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/reconstruct"
	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

type clzRead struct {
	tc  intake.TargetCandidates
	err error
}

func (r clzRead) ScopedCandidates(context.Context, string, string, intake.AdmittedIntent) (intake.TargetCandidates, error) {
	return r.tc, r.err
}

type clzRanker struct{ clzRead }

func (r clzRanker) RankResolved(context.Context, string, string, intake.AdmittedIntent) (intake.TargetCandidates, error) {
	return r.tc, r.err
}

type clzNoID struct{}

func (clzNoID) ID(string) (string, error) { return "", errors.New("synthetic") }

func TestAMB02OnlyARankingWithoutASetIDIsNamedAndNothingElseChanges(t *testing.T) {
	gen := ids.New(clock.NewManual(clzNow), nil)
	ranked := intake.TargetCandidates{ReferenceSlot: "slot", Resolution: &candidaterank.Resolution{State: candidaterank.Ambiguous}}
	own := ranked
	own.SetID = "cns_own00001"
	ask := func(base intake.Candidates, resolved bool) (intake.TargetCandidates, error) {
		n := namedSets{base: base, ids: gen}
		if resolved {
			return n.RankResolved(t.Context(), "ten_aa", "usr_alice", intake.AdmittedIntent{})
		}
		return n.ScopedCandidates(t.Context(), "ten_aa", "usr_alice", intake.AdmittedIntent{})
	}
	for _, resolved := range []bool{false, true} {
		first, err := ask(clzRanker{clzRead{tc: ranked}}, resolved)
		second, err2 := ask(clzRanker{clzRead{tc: ranked}}, resolved)
		if err != nil || err2 != nil || first.SetID == "" || first.SetID == second.SetID || first.ReferenceSlot != "slot" || first.Resolution != ranked.Resolution {
			t.Errorf("resolved %v: %+v then %+v (%v, %v); want each read its own set id and nothing else changed", resolved, first, second, err, err2)
		}
		if got, err := ask(clzRanker{clzRead{tc: own}}, resolved); err != nil || got.SetID != "cns_own00001" {
			t.Errorf("resolved %v: set %q, %v; want the id the read gave", resolved, got.SetID, err)
		}
		if got, err := ask(clzRanker{clzRead{}}, resolved); err != nil || got.SetID != "" {
			t.Errorf("resolved %v: set %q, %v; a read with no ranking records none and is named nothing", resolved, got.SetID, err)
		}
		if _, err := ask(clzRanker{clzRead{err: errReadTenant}}, resolved); !errors.Is(err, errReadTenant) {
			t.Errorf("resolved %v: %v; want the read's own error", resolved, err)
		}
	}
	if _, err := ask(clzRead{tc: ranked}, true); !errors.Is(err, intake.ErrCandidatesNotNeeded) {
		t.Errorf("a port that cannot rank a resolved reference: %v; want ErrCandidatesNotNeeded, as without the wrapper", err)
	}
	if got, err := (namedSets{base: clzRead{tc: ranked}, ids: clzNoID{}}).ScopedCandidates(t.Context(), "ten_aa", "usr_alice", intake.AdmittedIntent{}); !errors.Is(err, errSetID) || got.Resolution != nil {
		t.Errorf("no id: %+v, %v; want errSetID and no candidates", got, err)
	}
}

// A1297: the reference Understanding marked RESOLVED, which Trust's own ranking does not settle, is asked about and recorded through the composed service as an unresolved one is.
func TestAMB02AResolvedReferenceTrustDoesNotSettleIsAskedAboutAndRecorded(t *testing.T) {
	w := newClzWorld(t)
	w.compose(nil)
	_, kind := tiOwnedNode(t)
	w.gates.intent.TargetRef = kind + ":TX0001"
	w.gates.intent.View.RequiredSlots["subject_resource"] = decide.SlotResolved
	res := w.ask(clzTurn + "1")
	if res.Decision.Outcome() != decide.Clarify || res.DecisionID == "" {
		t.Fatalf("%s, decision %q (%s %v); want the recorded CLARIFY", res.Decision.Outcome(), res.DecisionID, res.FailedBecause, res.FailedError)
	}
	if c := w.stored(res.DecisionID); c.Slot != "subject_resource" || c.CandidateSetVersion == nil || int(*c.CandidateSetVersion) != 1 {
		t.Errorf("stored question %+v", c)
	}
}

// A803 items 2 and 3: the rounds and the set versions are the intent's own; another intent of the tenant starts at one.
func TestAMB02AnotherIntentsQuestionsAndSetsAreNotCounted(t *testing.T) {
	w := newClzWorld(t)
	w.compose(nil)
	for i, corr := range []string{"corr_synth01", "corr_synth02"} {
		w.gates.intent.CorrelationID, w.gates.intent.IntentID = corr, "int_synth0"+string(rune('1'+i))
		res := w.ask(clzTurn + string(rune('1'+i)))
		if res.DecisionID == "" {
			t.Fatalf("%s: %s (%s %v)", corr, res.Decision.Outcome(), res.FailedBecause, res.FailedError)
		}
		if c := w.stored(res.DecisionID); int(c.Round) != 1 || int(*c.CandidateSetVersion) != 1 {
			t.Errorf("%s: round %d, version %d; want 1 and 1", corr, c.Round, *c.CandidateSetVersion)
		}
	}
}

// A1161: with pack sets, the process composition never gives a tenant without a set the single pack's lifetime.
func TestAMB02TheProcessCompositionReadsTheLifetimeFromTheTenantsOwnSet(t *testing.T) {
	d := twDeps(&loaded{})
	d.TrustAdapters = func(Env, reconstruct.TenantDBs, clock.Clock) (TrustAdapters, error) {
		return fullAdapters(), &UnbuiltAdaptersError{Names: []string{"Candidates"}}
	}
	pack := clzPack(t, tiVerified(t), nil)
	d.WireTrust = func(trustWiringIn) (trustWired, error) {
		return trustWired{Routed: &routedTrust{router: &packRouter{tenants: map[string]tenantRoutes{"ten_bb": {packs: map[string]routedPack{"a@1": {Pack: pack}}}}}}}, nil
	}
	_, parts, closer, err := twBuild(t, twProductionEnv(t), d, &twCalls{})
	if err != nil {
		t.Fatal(err)
	}
	defer closer()
	if _, err := parts.Service.Clarifications.Expiry(t.Context(), "ten_aa", ""); !errors.Is(err, errNoLifetime) {
		t.Errorf("a tenant with no set: %v; want errNoLifetime", err)
	}
	if _, err := parts.Service.Clarifications.Expiry(t.Context(), "ten_bb", ""); err != nil {
		t.Errorf("a tenant with a set: %v", err)
	}
}
