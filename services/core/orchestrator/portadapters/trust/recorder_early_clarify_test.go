package trustport

// A803, A795 (interim, relayed; A581, A590; REQ-AMB-004, REQ-TRU-001; INV-03, INV-21, EC-E16): the Recorder port serves a CLARIFY reached before the evidence and the policy were
// evaluated (T7). Its basis is incomplete, so the facts are not asked; the request carries the turn, the principal and the clarification facts to the Writer. On the real Record the
// decision and its CLARIFICATION_REQUESTED event commit together, and the history the next round reads (ClarifyHistory) counts them. All data is SYNTHETIC.

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/recordsig"
	"github.com/Noemai-org/noema/services/core/platform/candidaterank"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

// recEarlyClarify is the record request the intake builds for a CLARIFY of an intent no step has read evidence or policy for.
func recEarlyClarify(t *testing.T, turn string, facts *intake.NewClarification) intake.RecordRequest {
	t.Helper()
	b, err := decide.NewBasisBuilder("fin.pack@1.0.0", recEpoch.Unix())
	if err != nil {
		t.Fatal(err)
	}
	u, ok := decide.Admit(decide.IntentView{Version: 2, MaterialFlags: []string{"X"}}).Unresolved()
	if !ok {
		t.Fatal("resolved")
	}
	reason, err := decide.Pack("fin", "fin.reason.slot_missing")
	if err != nil {
		t.Fatal(err)
	}
	d, err := u.Clarify(decide.Clarification{Mode: decide.ModeSlot, QuestionKey: "fin.q.when_was_it"}, reason)
	if err != nil {
		t.Fatal(err)
	}
	if d, err = b.Attach(d); err != nil {
		t.Fatal(err)
	}
	digest, err := b.Digest()
	if err != nil {
		t.Fatal(err)
	}
	return intake.RecordRequest{TenantID: recTenant, CorrelationID: "corr_ABC123", PrincipalID: "usr_01J9X3ABCDEFGHJKMNPQRSTVWX", IntentID: "int_01J9X3", IntentHash: recHash(10), IntentVersion: 2,
		Decision: d, Evaluated: b.Sealed(), BasisDigest: digest, TurnID: turn, Clarification: facts}
}

func recEarlyFacts(round int) *intake.NewClarification {
	return &intake.NewClarification{Slot: "time_window", ExpiresAt: recEpoch.Unix() + 300, Round: round}
}

func TestA803AnEarlyClarifyReachesTheWriterWithTheTurnThePrincipalAndItsFactsAndNoOtherFacts(t *testing.T) {
	r := recEarlyClarify(t, recTurn, recEarlyFacts(1))
	w, tx, f := &recWriter{res: recGrants(0)}, &recTx{}, newRecFacts()
	if _, err := recAdapter(t, &recBegin{tx: tx}, f, w).Record(recCtx(t), r); err != nil {
		t.Fatal(err)
	}
	if f.calls != 0 {
		t.Errorf("the facts were asked %d times; an incomplete basis has no snapshot and no policy to take them from", f.calls)
	}
	if len(w.got) != 1 || w.got[0].TurnID != recTurn || w.got[0].TurnPrincipalID != r.PrincipalID || len(w.got[0].Steps) != 0 || w.got[0].PolicyID != "" ||
		w.got[0].Clarification == nil || w.got[0].Clarification.Slot != "time_window" || w.got[0].Clarification.Round != 1 {
		t.Fatalf("writer got %+v, want the turn, the principal, the clarification facts, no step and no policy", w.got)
	}
}

func TestA803AnEarlyClarifyWithNoWellFormedTurnOrNoFactsIsRefusedBeforeATransaction(t *testing.T) {
	for name, r := range map[string]intake.RecordRequest{
		"no turn":  recEarlyClarify(t, "", recEarlyFacts(1)),
		"no facts": recEarlyClarify(t, recTurn, nil),
	} {
		w, b := &recWriter{res: recGrants(0)}, &recBegin{tx: &recTx{}}
		if _, err := recAdapter(t, b, newRecFacts(), w).Record(recCtx(t), r); !errors.Is(err, ErrRecordRequest) || len(w.got) != 0 || len(b.tenants) != 0 {
			t.Errorf("%s: err %v, writer calls %d, begin calls %d; want ErrRecordRequest and nothing opened", name, err, len(w.got), len(b.tenants))
		}
	}
}

// historyWorld is the real Record with the history adapter over the tenant's own Record reader.
func historyWorld(t *testing.T) (*recWorld, *ClarifyHistory) {
	t.Helper()
	w := newRecWorld(t)
	h := NewClarifyHistory(ClarifyHistoryConfig{Reads: func(string) chain.Queryer { return w.reader }, Expiry: func(context.Context, string, string) (time.Duration, error) { return 72 * time.Hour, nil }})
	return w, h
}

func TestA803TheRoundsAskedAreCountedFromTheRealRecordForTheIntentAndTheSlot(t *testing.T) { // A803 item 3, A795
	w, h := historyWorld(t)
	asked := func(corr, slot string) int {
		n, err := h.Asked(recCtx(t), recTenant, corr, slot)
		if err != nil {
			t.Fatalf("asked: %v", err)
		}
		return n
	}
	if n := asked("corr_ABC123", "time_window"); n != 0 {
		t.Fatalf("asked %d before any question, want 0", n)
	}
	for round := 1; round <= 2; round++ {
		r := recEarlyClarify(t, "0b8f3c1e-5d2a-4e7b-9c41-6a1d2f3e4b5"+string(rune('0'+round)), recEarlyFacts(round))
		r.IntentHash = recHash(byte(10 + round)) // each round is a new intent version
		if _, err := w.a.Record(recCtx(t), r); err != nil {
			t.Fatalf("round %d: %v", round, err)
		}
		if n := asked("corr_ABC123", "time_window"); n != round {
			t.Errorf("asked %d after round %d, want %d", n, round, round)
		}
	}
	if n := asked("corr_ABC123", "another_slot"); n != 0 {
		t.Errorf("another slot counted %d, want 0", n)
	}
	if n := asked("corr_OTHER99", "time_window"); n != 0 {
		t.Errorf("another intent counted %d, want 0", n)
	}
	if _, gr, ev := w.rows(t); gr != 0 || ev != 4 {
		t.Errorf("grants %d events %d, want no grant and DECISION_MADE and CLARIFICATION_REQUESTED for each of the two rounds", gr, ev)
	}
}

func TestA803ASetsVersionIsOnePlusTheEarlierSetsOfTheSameIntentAndAnUnknownSetIsAnError(t *testing.T) { // A803 item 2
	w, h := historyWorld(t)
	set := func(corr, id string) {
		t.Helper()
		if err := w.appendEvent(t, "CANDIDATES_RESOLVED", corr, id, candidaterank.AuditPayload{State: "NEEDS_CLARIFICATION", WhyNot: []string{}, Candidates: []candidaterank.AuditCandidate{}}); err != nil {
			t.Fatal(err)
		}
	}
	set("corr_ABC123", "cns_first01")
	set("corr_OTHER99", "cns_other01")
	set("corr_ABC123", "cns_second02")
	for id, want := range map[string]int64{"cns_first01": 1, "cns_second02": 2} {
		got, err := h.SetVersion(recCtx(t), recTenant, "corr_ABC123", id)
		if err != nil || got != want {
			t.Errorf("version of %s = %d, %v; want %d", id, got, err, want)
		}
	}
	if _, err := h.SetVersion(recCtx(t), recTenant, "corr_ABC123", "cns_other01"); err == nil {
		t.Error("another intent's set has a version for this intent, want an error")
	}
	if _, err := h.SetVersion(recCtx(t), recTenant, "corr_ABC123", "cns_missing9"); err == nil {
		t.Error("a set the Record does not hold has a version, want an error")
	}
}

func TestA803AHistoryThatCannotBeReadIsAnErrorNeverZero(t *testing.T) { // INV-16
	h := NewClarifyHistory(ClarifyHistoryConfig{})
	if _, err := h.Asked(recCtx(t), recTenant, "corr_ABC123", "time_window"); err == nil {
		t.Error("asked with no Record reader returned no error")
	}
	if _, err := h.SetVersion(recCtx(t), recTenant, "corr_ABC123", "cns_first01"); err == nil {
		t.Error("a set version with no Record reader returned no error")
	}
	if _, err := h.Expiry(recCtx(t), recTenant, ""); err == nil {
		t.Error("an expiry with no source returned no error")
	}
	h = NewClarifyHistory(ClarifyHistoryConfig{Reads: func(string) chain.Queryer { return nil }, Expiry: func(context.Context, string, string) (time.Duration, error) { return 0, nil }})
	if _, err := h.Asked(recCtx(t), recTenant, "corr_ABC123", "time_window"); err == nil {
		t.Error("asked with a tenant that has no reader returned no error")
	}
	if _, err := h.Expiry(recCtx(t), recTenant, ""); err == nil {
		t.Error("a zero expiry was returned as usable")
	}
}

// appendEvent appends one event of Trust's own identity (core-trust) in a transaction of its own, as the caller of the ranker does for CANDIDATES_RESOLVED.
func (w *recWorld) appendEvent(t *testing.T, eventType, correlationID, objectRef string, payload any) error {
	t.Helper()
	return w.appendAs(t, eventType, correlationID, objectRef, "core-trust", payload)
}

func (w *recWorld) appendAs(t *testing.T, eventType, correlationID, objectRef, actor string, payload any) error {
	t.Helper()
	clk := clock.NewManual(recEpoch)
	app := &chain.Appender{Clock: clk, IDs: ids.New(clk, nil), Signers: recordsig.For(t, w.admin, "recorder", nil, "core-trust")}
	tx, err := recPool{w.trust}.Begin(recCtx(t), recTenant)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(recCtx(t)) }()
	if _, err := app.Append(recCtx(t), tx, chain.Event{TenantID: recTenant, CorrelationID: correlationID, WrittenBy: "core-trust", Actor: actor, EventType: eventType, ObjectRef: objectRef, Payload: payload}); err != nil {
		return err
	}
	return tx.Commit(recCtx(t))
}
