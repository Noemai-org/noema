package main

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/slotsettle"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/outcome/effectfinding"
)

// SYNTHETIC. Tests of the governed Outcome wrapper (GW1, A1326 gap 8; REQ-VER-001, REQ-EXE-009, INV-04, INV-07, INV-38): after a verdict of a governed write, the target's own answer is kept as a finding
// and the slot is settled; a write that is not governed passes through untouched.

type fakeGovInner struct {
	verdict contracts.EnumsV1Verdict
	err     error
}

func (f fakeGovInner) Verify(context.Context, orchestrator.Session, string, string) (contracts.EnumsV1Verdict, error) {
	return f.verdict, f.err
}

type fakeGovFacts struct {
	f   governedFacts
	err error
}

func (f fakeGovFacts) Facts(context.Context, string, string) (governedFacts, error) {
	return f.f, f.err
}

type fakeFindings struct {
	got []effectfinding.Request
	err error
}

func (f *fakeFindings) Record(_ context.Context, r effectfinding.Request) (effectfinding.Result, error) {
	f.got = append(f.got, r)
	return effectfinding.Result{}, f.err
}

type fakeSlotSettle struct {
	calls []string
	err   error
}

func (f *fakeSlotSettle) Settle(_ context.Context, c string) (slotsettle.Result, error) {
	f.calls = append(f.calls, c)
	return slotsettle.Result{}, f.err
}

type fakeHorizons struct {
	secs int64
	err  error
}

func (f fakeHorizons) InFlightHorizon(context.Context, string, string, string) (int64, error) {
	return f.secs, f.err
}

const govOutCap = "cap.synthetic.governed"

func govFacts() governedFacts {
	return governedFacts{
		CapabilityID: govOutCap, CorrelationID: "corr_01A", DecisionID: "dec_01A", SlotKey: "slot_a", SlotEpoch: 1,
		TargetRef: "t.kind:1", IdempotencyKey: "idem_1", DispatchedAt: time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC),
	}
}

func govWrapper(v fakeGovInner, facts fakeGovFacts, rec *fakeFindings, set *fakeSlotSettle, h fakeHorizons) governedOutcome {
	return governedOutcome{
		Inner:   v,
		Caps:    map[string]governedCap{govOutCap: {ConnectorRef: "conn.x", Command: "do_it", SettleWindowSeconds: 5}},
		Tenants: map[string]governedTenant{"ten_a": {Facts: facts, Findings: rec, Settler: set, Horizons: h}},
		Timeout: time.Second,
	}
}

var govSession = orchestrator.Session{TenantID: "ten_a", PrincipalID: "prn_a"}

func TestAnAchievedGovernedWriteIsFoundThenSettled(t *testing.T) {
	rec, set := &fakeFindings{}, &fakeSlotSettle{}
	w := govWrapper(fakeGovInner{verdict: contracts.EnumsV1VerdictACHIEVED}, fakeGovFacts{f: govFacts()}, rec, set, fakeHorizons{secs: 30})
	got, err := w.Verify(context.Background(), govSession, "dec_01A", "grt_01ABC")
	if err != nil || got != contracts.EnumsV1VerdictACHIEVED {
		t.Fatalf("verdict %q err %v", got, err)
	}
	if len(rec.got) != 1 || len(set.calls) != 1 || set.calls[0] != "corr_01A" {
		t.Fatalf("finding %d, settle %v", len(rec.got), set.calls)
	}
	r := rec.got[0]
	if r.TenantID != "ten_a" || r.SlotKey != "slot_a" || r.SlotEpoch != 1 || r.TargetRef != "t.kind:1" || r.SubjectRef != "t.kind:1" || r.IdempotencyKey != "idem_1" ||
		r.ExpectedCommand != "do_it" || r.Capability != govOutCap || r.ReadID != "evr_01ABC" {
		t.Fatalf("request %+v", r)
	}
	if r.SettleWindowSeconds == nil || *r.SettleWindowSeconds != 5 || r.InFlightHorizonSeconds == nil || *r.InFlightHorizonSeconds != 30 {
		t.Fatalf("numbers %v %v", r.SettleWindowSeconds, r.InFlightHorizonSeconds)
	}
}

func TestAnotherVerdictOfAGovernedWriteIsPassedOnAndNothingIsSettled(t *testing.T) {
	for _, v := range []contracts.EnumsV1Verdict{contracts.EnumsV1VerdictNOTACHIEVED, contracts.EnumsV1VerdictPENDINGEXTERNAL} {
		rec, set := &fakeFindings{}, &fakeSlotSettle{}
		w := govWrapper(fakeGovInner{verdict: v}, fakeGovFacts{f: govFacts()}, rec, set, fakeHorizons{secs: 30})
		got, err := w.Verify(context.Background(), govSession, "dec_01A", "grt_01ABC")
		if err != nil || got != v || len(rec.got) != 0 || len(set.calls) != 0 {
			t.Fatalf("%s: %q %v finding %d settle %v", v, got, err, len(rec.got), set.calls)
		}
	}
}

func TestAnUnknownVerdictIsFoundAndSettledToo(t *testing.T) {
	rec, set := &fakeFindings{}, &fakeSlotSettle{}
	w := govWrapper(fakeGovInner{verdict: contracts.EnumsV1VerdictUNKNOWN}, fakeGovFacts{f: govFacts()}, rec, set, fakeHorizons{secs: 30})
	got, err := w.Verify(context.Background(), govSession, "dec_01A", "grt_01ABC")
	if err != nil || got != contracts.EnumsV1VerdictUNKNOWN || len(rec.got) != 1 || len(set.calls) != 1 {
		t.Fatalf("%q %v %d %v", got, err, len(rec.got), set.calls)
	}
}

func TestAWriteThatIsNotGovernedIsLeftAlone(t *testing.T) {
	f := govFacts()
	f.CapabilityID = "cap.synthetic.other"
	rec, set := &fakeFindings{}, &fakeSlotSettle{}
	w := govWrapper(fakeGovInner{verdict: contracts.EnumsV1VerdictACHIEVED}, fakeGovFacts{f: f}, rec, set, fakeHorizons{secs: 30})
	got, err := w.Verify(context.Background(), govSession, "dec_01A", "grt_01ABC")
	if err != nil || got != contracts.EnumsV1VerdictACHIEVED || len(rec.got) != 0 || len(set.calls) != 0 {
		t.Fatalf("%q %v", got, err)
	}
}

func TestEveryFailureIsAnErrorAndNeverAClaimedSettle(t *testing.T) {
	boom := errors.New("synthetic failure")
	cases := map[string]func() (governedOutcome, *fakeSlotSettle){
		"inner": func() (governedOutcome, *fakeSlotSettle) {
			s := &fakeSlotSettle{}
			return govWrapper(fakeGovInner{err: boom}, fakeGovFacts{f: govFacts()}, &fakeFindings{}, s, fakeHorizons{secs: 30}), s
		},
		"facts": func() (governedOutcome, *fakeSlotSettle) {
			s := &fakeSlotSettle{}
			return govWrapper(fakeGovInner{verdict: contracts.EnumsV1VerdictACHIEVED}, fakeGovFacts{err: boom}, &fakeFindings{}, s, fakeHorizons{secs: 30}), s
		},
		"horizon": func() (governedOutcome, *fakeSlotSettle) {
			s := &fakeSlotSettle{}
			return govWrapper(fakeGovInner{verdict: contracts.EnumsV1VerdictACHIEVED}, fakeGovFacts{f: govFacts()}, &fakeFindings{}, s, fakeHorizons{err: boom}), s
		},
		"finding": func() (governedOutcome, *fakeSlotSettle) {
			s := &fakeSlotSettle{}
			return govWrapper(fakeGovInner{verdict: contracts.EnumsV1VerdictACHIEVED}, fakeGovFacts{f: govFacts()}, &fakeFindings{err: boom}, s, fakeHorizons{secs: 30}), s
		},
		"settle": func() (governedOutcome, *fakeSlotSettle) {
			s := &fakeSlotSettle{err: boom}
			return govWrapper(fakeGovInner{verdict: contracts.EnumsV1VerdictACHIEVED}, fakeGovFacts{f: govFacts()}, &fakeFindings{}, s, fakeHorizons{secs: 30}), s
		},
	}
	for name, mk := range cases {
		w, s := mk()
		got, err := w.Verify(context.Background(), govSession, "dec_01A", "grt_01ABC")
		if err == nil || got != "" {
			t.Fatalf("%s: verdict %q err %v", name, got, err)
		}
		if name != "settle" && len(s.calls) != 0 {
			t.Fatalf("%s: settled after a failure", name)
		}
	}
}

func TestATenantWithNoOutcomePartsIsRefusedAndAMalformedGrantIdToo(t *testing.T) {
	w := govWrapper(fakeGovInner{verdict: contracts.EnumsV1VerdictACHIEVED}, fakeGovFacts{f: govFacts()}, &fakeFindings{}, &fakeSlotSettle{}, fakeHorizons{secs: 30})
	if _, err := w.Verify(context.Background(), orchestrator.Session{TenantID: "ten_b", PrincipalID: "p"}, "d", "grt_01ABC"); err == nil {
		t.Fatal("another tenant was served")
	}
	if _, err := w.Verify(context.Background(), govSession, "dec_01A", "nounderscore"); err == nil || strings.Contains(err.Error(), "nounderscore") {
		t.Fatalf("malformed id: %v", err)
	}
}

func TestWithNoGovernedConnectorTheVerifierIsLeftAsItWas(t *testing.T) { // GW1: nothing is wrapped and nothing is named
	inner := fakeGovInner{verdict: contracts.EnumsV1VerdictACHIEVED}
	s, gaps, err := completeGovernedOutcome(Env{}, governedOutcomeIn{}, writePathSeams{Verifier: inner})
	if err != nil || len(gaps) != 0 {
		t.Fatalf("gaps %v err %v", gaps, err)
	}
	if _, wrapped := s.Verifier.(governedOutcome); wrapped {
		t.Fatal("the verifier was wrapped with no governed connector")
	}
}

func TestTheGrantFactsAreTheReceiptsAndTheGrantsOwnSlot(t *testing.T) { // REQ-EXE-009, INV-37: the slot and the target are the grant's, never a request member
	// the SQL reads only the tenant's own grant row, with bound values
	if !strings.Contains(grantSlotSQL, "tenant_id = $1") || !strings.Contains(grantSlotSQL, "grant_id = $2") || !strings.Contains(grantSlotSQL, "decision_grant") {
		t.Fatalf("query %q", grantSlotSQL)
	}
}
