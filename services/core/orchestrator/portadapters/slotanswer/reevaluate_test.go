package slotanswer_test

// AMB-03 (A743, A786 part 3; REQ-AMB-001, REQ-TRU-001; INV-02, INV-12): after the answer is saved, Trust decides again over the new version. The Reevaluator reads the evidence for the saved
// intent reference with the Evidence port and gives Trust the session of the answer, the reference and that evidence. It decides nothing itself and returns the outcome name. All data is SYNTHETIC.

import (
	"context"
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/slotanswer"
	"github.com/Noemai-org/noema/services/core/understanding"
)

type evidenceFake struct {
	ref   orchestrator.EvidenceRef
	err   error
	calls []string
	sess  orchestrator.Session
}

func (e *evidenceFake) Read(_ context.Context, s orchestrator.Session, intentRef string) (orchestrator.EvidenceRef, error) {
	e.calls = append(e.calls, intentRef)
	e.sess = s
	return e.ref, e.err
}

type trustFake struct {
	out   contracts.EnumsV1DecisionOutcome
	err   error
	calls int
	sess  orchestrator.Session
	ref   string
	ev    orchestrator.EvidenceRef
}

func (t *trustFake) Decide(_ context.Context, s orchestrator.Session, intentRef string, e orchestrator.EvidenceRef) (orchestrator.Decision, error) {
	t.calls++
	t.sess, t.ref, t.ev = s, intentRef, e
	return orchestrator.Decision{ID: "dec_01", Outcome: t.out, IntentRef: intentRef}, t.err
}

func role(understanding.Session) (string, bool) { return "role_synth", true }

func reeval(ev *evidenceFake, tr *trustFake) slotanswer.Reevaluator {
	return slotanswer.Reevaluator{Evidence: ev, Trust: tr, Role: role}
}

func TestTrustDecidesAgainOverTheSavedVersionWithTheEvidenceReadForIt(t *testing.T) {
	ev := &evidenceFake{ref: orchestrator.EvidenceRef{SnapshotID: "snap_1"}}
	tr := &trustFake{out: contracts.EnumsV1DecisionOutcomeALLOW}
	got, err := reeval(ev, tr).Reevaluate(context.Background(), session, "int_01J9X3@2")
	if err != nil || got != "ALLOW" {
		t.Fatalf("outcome %q, %v; want ALLOW", got, err)
	}
	if len(ev.calls) != 1 || ev.calls[0] != "int_01J9X3@2" || tr.calls != 1 || tr.ref != "int_01J9X3@2" || tr.ev.SnapshotID != "snap_1" {
		t.Errorf("evidence read %v, trust called %d times with %q and %+v", ev.calls, tr.calls, tr.ref, tr.ev)
	}
	for _, s := range []orchestrator.Session{ev.sess, tr.sess} {
		if s.TenantID != session.TenantID || s.PrincipalID != session.PrincipalID || s.Role != "role_synth" || s.AuthnRef != session.AuthnRef {
			t.Errorf("session %+v; want the answer's tenant, principal and authentication, and the role the session has", s)
		}
	}
}

func TestEvidenceThatCannotBeReadIsPassedOnAndTrustDecidesWhatThatMeans(t *testing.T) {
	ev := &evidenceFake{ref: orchestrator.EvidenceRef{Unavailable: true}}
	tr := &trustFake{out: contracts.EnumsV1DecisionOutcomeESCALATE}
	got, err := reeval(ev, tr).Reevaluate(context.Background(), session, "int_01J9X3@2")
	if err != nil || got != "ESCALATE" || !tr.ev.Unavailable {
		t.Fatalf("outcome %q, %v, evidence %+v; want ESCALATE with the unavailable flag passed to Trust", got, err, tr.ev)
	}
}

func TestAFailedEvidenceReadOrAFailedDecisionIsAnErrorAndTrustIsNotAskedAfterTheFirst(t *testing.T) {
	boom := errors.New("synthetic")
	ev, tr := &evidenceFake{err: boom}, &trustFake{out: contracts.EnumsV1DecisionOutcomeALLOW}
	if got, err := reeval(ev, tr).Reevaluate(context.Background(), session, "int_01J9X3@2"); err == nil || got != "" || tr.calls != 0 {
		t.Errorf("a failed read: %q, %v, trust calls %d; want an error, no outcome and no decision", got, err, tr.calls)
	}
	ev, tr = &evidenceFake{}, &trustFake{err: boom}
	if got, err := reeval(ev, tr).Reevaluate(context.Background(), session, "int_01J9X3@2"); !errors.Is(err, boom) || got != "" {
		t.Errorf("a failed decision: %q, %v; want the error and no outcome", got, err)
	}
}

func TestAnIncompleteReevaluatorOrARefusedSessionDecidesNothing(t *testing.T) {
	ev, tr := &evidenceFake{}, &trustFake{out: contracts.EnumsV1DecisionOutcomeALLOW}
	for name, r := range map[string]slotanswer.Reevaluator{
		"no evidence port": {Trust: tr, Role: role},
		"no trust port":    {Evidence: ev, Role: role},
		"no role source":   {Evidence: ev, Trust: tr},
		"no role":          {Evidence: ev, Trust: tr, Role: func(understanding.Session) (string, bool) { return "", false }},
	} {
		if got, err := r.Reevaluate(context.Background(), session, "int_01J9X3@2"); !errors.Is(err, slotanswer.ErrIncomplete) || got != "" {
			t.Errorf("%s: %q, %v; want ErrIncomplete and no outcome", name, got, err)
		}
	}
	if _, err := reeval(ev, tr).Reevaluate(context.Background(), understanding.Session{}, "int_01J9X3@2"); !errors.Is(err, slotanswer.ErrIncomplete) {
		t.Errorf("an invalid session: %v; want ErrIncomplete", err)
	}
	if _, err := reeval(ev, tr).Reevaluate(context.Background(), session, "not a reference"); !errors.Is(err, slotanswer.ErrIncomplete) {
		t.Errorf("a malformed reference: %v; want ErrIncomplete", err)
	}
	if len(ev.calls) != 0 || tr.calls != 0 {
		t.Errorf("a refused call read evidence %v or decided %d times", ev.calls, tr.calls)
	}
}
