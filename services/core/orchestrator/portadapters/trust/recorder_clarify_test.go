package trustport

// A795, A563, A786 (interim, relayed; REQ-AMB-004, REQ-TRU-001; INV-03, EC-E16): the Recorder port serves a CLARIFY. The intake's clarification facts (slot, candidate set, expiry, round) reach
// the Writer value for value; a CLARIFY with none, and any other outcome with one, is refused before a transaction opens. The fake-port tests run anywhere. All data is SYNTHETIC.

import (
	"errors"
	"reflect"
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/intake"
	"github.com/Noemai-org/noema/services/core/trust/recorder"
)

// rcRequest is a CLARIFY record request of SLOT mode, built the way the intake builds it, with the clarification facts given.
func rcRequest(t *testing.T, facts *intake.NewClarification) intake.RecordRequest {
	t.Helper()
	b := recBuilder(t)
	u, ok := decide.Admit(decide.IntentView{Version: 2, MaterialFlags: []string{"X"}}).Unresolved()
	if !ok {
		t.Fatal("not unresolved")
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
		Decision: d, Evaluated: b.Sealed(), BasisDigest: digest, Clarification: facts}
}

func rcFacts() *intake.NewClarification {
	return &intake.NewClarification{Slot: "time_window", CandidateSetID: "cns_01ABC", CandidateSetVersion: 3, ExpiresAt: recEpoch.Unix() + 300, Round: 2, OfferedRefs: []string{"syn.thing:TX4411", "syn.thing:TX88213"}}
}

func TestTheClarificationFactsOfAClarifyReachTheWriterUnchanged(t *testing.T) {
	r := rcRequest(t, rcFacts())
	w := &recWriter{res: recGrants(0)}
	if _, err := recAdapter(t, &recBegin{tx: &recTx{}}, newRecFacts(), w).Record(recCtx(t), r); err != nil {
		t.Fatal(err)
	}
	c := rcFacts()
	if len(w.got) != 1 || w.got[0].Clarification == nil || !reflect.DeepEqual(*w.got[0].Clarification, recorder.NewClarification{Slot: c.Slot, CandidateSetID: c.CandidateSetID, CandidateSetVersion: c.CandidateSetVersion, ExpiresAt: c.ExpiresAt, Round: c.Round, OfferedRefs: c.OfferedRefs}) {
		t.Fatalf("writer got %+v, want the intake's facts value for value", w.got)
	}
}

func TestAClarifyWithNoFactsAndAnotherOutcomeWithSomeAreRefusedBeforeAnyTransaction(t *testing.T) {
	b, w := &recBegin{tx: &recTx{}}, &recWriter{res: recGrants(0)}
	if _, err := recAdapter(t, b, newRecFacts(), w).Record(recCtx(t), rcRequest(t, nil)); !errors.Is(err, ErrRecordRequest) {
		t.Errorf("a CLARIFY with no clarification facts: err %v; want ErrRecordRequest", err)
	}
	for _, other := range []string{"REJECT", "UNKNOWN", "CONFIRM"} {
		r := rnaRequest(t, other, false)
		r.Clarification = rcFacts()
		if _, err := recAdapter(t, b, newRecFacts(), w).Record(recCtx(t), r); !errors.Is(err, ErrRecordRequest) {
			t.Errorf("%s with clarification facts: err %v; want ErrRecordRequest", other, err)
		}
	}
	if len(b.tenants) != 0 || len(w.got) != 0 {
		t.Errorf("a refused request reached the database: tenants %v, writer %d", b.tenants, len(w.got))
	}
}
