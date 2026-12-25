package trustpg_test

// RCV-02, ruling A1549 D-2 (PERD 30.2; REQ-RCV-001, REQ-RCV-002, REQ-SEC-004; US-16, EC-E04; INV-04, INV-12, AGENT-08, AGENT-21): whether a dispatch of a key was acknowledged by the target
// and then found without its effect is read from the Record, through the receipt the verdict names and the grant that receipt is for. Real PostgreSQL, real logins. SYNTHETIC.

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/recordsig"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpg"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

const unverified = "POSTCONDITION_UNVERIFIED"

type lied struct {
	*world
	outcomeA *pgxpool.Pool
	verdicts *chain.Appender
	keys     *trustpg.KeyDispatches
}

func newLied(t *testing.T) *lied {
	t.Helper()
	w := newWorld(t)
	k, err := trustpg.NewKeyDispatches(readers{tenantA: w.readerA, tenantB: w.readerB})
	if err != nil {
		t.Fatal(err)
	}
	return &lied{world: w, keys: k, outcomeA: testpg.TenantLogin(t, w.admin, w.admin.Config().ConnString(), "outcome_rw", tenantA),
		verdicts: &chain.Appender{Clock: w.appender.Clock, IDs: w.appender.IDs, Signers: recordsig.For(t, w.admin, "trustpgoutcome", nil, "core-outcome")}}
}

func (l *lied) put(t *testing.T, app *chain.Appender, pool *pgxpool.Pool, writer, correlation, eventType, ref string, payload any) {
	t.Helper()
	tx, err := pool.Begin(ctx(t))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx(t))) }()
	if _, err := app.Append(ctx(t), tx, chain.Event{TenantID: tenantA, CorrelationID: correlation, WrittenBy: writer, Actor: writer, EventType: eventType, ObjectRef: ref, Payload: payload}); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx(t)); err != nil {
		t.Fatal(err)
	}
}

// sent appends what Execution writes for one dispatch and its receipt; judged what Outcome writes for the verdict on that receipt.
func (l *lied) sent(t *testing.T, correlation, grant, receipt string, key any) {
	l.put(t, l.appender, l.execA, "core-execution", correlation, "DISPATCH_ATTEMPTED", grant, key)
	l.put(t, l.appender, l.execA, "core-execution", correlation, "RECEIPT", grant, map[string]any{"grant_id": grant, "receipt_id": receipt, "execution_state": "ACKNOWLEDGED"})
}

func (l *lied) judged(t *testing.T, correlation string, payload any) {
	l.put(t, l.verdicts, l.outcomeA, "core-outcome", correlation, "VERDICT", "ver_direct", payload)
}

func verdictOn(receipt, verdict, reason string) map[string]any {
	return map[string]any{"verdict": map[string]any{"verdict": verdict, "receipt_id": receipt}, "reason": reason}
}

func keyOf(capabilityID, targetRef string) map[string]any {
	return map[string]any{"capability": capabilityID, "target_ref": targetRef}
}

func (l *lied) ask(t *testing.T, correlation, capabilityID, targetRef string) bool {
	t.Helper()
	got, err := l.keys.PostconditionUnverified(ctx(t), intake.DispatchKey{TenantID: tenantA, CorrelationID: correlation, CapabilityID: capabilityID, TargetRef: targetRef})
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestA1549AnAcknowledgedDispatchWithNoEffectIsFoundForItsOwnKeyOnly(t *testing.T) {
	l := newLied(t)
	if l.ask(t, corr, capability, target) {
		t.Fatal("an empty Record says the target lied")
	}
	l.sent(t, corr, "grt_first", "rcp_first", keyOf(capability, target))
	for _, reason := range []string{"VERIFIED_ABSENT", "PREDICATE_FALSE", "READS_EXHAUSTED", "PREDICATE_TRUE"} {
		l.judged(t, corr, verdictOn("rcp_first", "NOT_ACHIEVED", reason))
	}
	if l.ask(t, corr, capability, target) {
		t.Fatal("a verdict with another reason was read as POSTCONDITION_UNVERIFIED")
	}
	l.sent(t, corr, "grt_other", "rcp_other", keyOf("sim.cap.other", target))
	l.judged(t, corr, verdictOn("rcp_other", "NOT_ACHIEVED", unverified))
	if l.ask(t, corr, capability, target) || !l.ask(t, corr, "sim.cap.other", target) {
		t.Fatal("the verdict on another capability's dispatch must count for that capability and for no other")
	}
	l.judged(t, corr, verdictOn("rcp_first", "NOT_ACHIEVED", unverified))
	if !l.ask(t, corr, capability, target) {
		t.Fatal("the dispatch of the key was acknowledged with no effect and the reader does not say so")
	}
	if l.ask(t, corr, capability, "sim.transaction:OTHER") || l.ask(t, "corr_OTHERS", capability, "sim.transaction:OTHER") || l.ask(t, "corr_OTHERS", "sim.cap.third", target) {
		t.Fatal("another target or another capability took the key's verdict")
	}
	// A1954: never resent. A follow-up, or a new conversation, about the same target has its own correlation, and the same write is still not asked for again.
	if !l.ask(t, "corr_OTHERS", capability, target) {
		t.Fatal("a new conversation may send again a write the target acknowledged and did not make")
	}
	// PERD 30.2, "any attempts": a later dispatch and a later verdict do not take it back.
	l.sent(t, corr, "grt_second", "rcp_second", keyOf(capability, target))
	l.judged(t, corr, verdictOn("rcp_second", "UNKNOWN", "READS_EXHAUSTED"))
	if !l.ask(t, corr, capability, target) {
		t.Fatal("a later attempt hid the unverified postcondition")
	}
	l.sent(t, corr, "grt_third", "rcp_third", keyOf("sim.cap.other", target))
	l.judged(t, corr, verdictOn("rcp_third", "NOT_ACHIEVED", unverified))
	if !l.ask(t, corr, capability, target) {
		t.Fatal("a later unverified postcondition of another key hid this key's")
	}
}

// Fail closed (AGENT-20), as the dispatch count does: a verdict whose reason, receipt or dispatch cannot be read counts against every key of its correlation, and of no other.
func TestA1549AVerdictThatCannotBeTracedCountsAgainstTheWholeCorrelation(t *testing.T) {
	l := newLied(t)
	for name, c := range map[string]struct {
		correlation string
		dispatch    any
		verdict     any
	}{
		"no reason":                       {"corr_NOREASON", keyOf(capability, target), map[string]any{"verdict": map[string]any{"receipt_id": "rcp_doubtful"}}},
		"a reason that is not text":       {"corr_BADREASON", keyOf(capability, target), map[string]any{"reason": 7, "verdict": map[string]any{"receipt_id": "rcp_doubtful"}}},
		"no receipt named":                {"corr_NORECEIPT", keyOf(capability, target), map[string]any{"reason": unverified}},
		"a receipt not on the Record":     {"corr_LOSTRECEIPT", keyOf(capability, target), verdictOn("rcp_nowhere", "NOT_ACHIEVED", unverified)},
		"a dispatch with no readable key": {"corr_NOKEY", map[string]any{"note": "no key"}, verdictOn("rcp_doubtful", "NOT_ACHIEVED", unverified)},
	} {
		l.sent(t, c.correlation, "grt_doubtful", "rcp_doubtful", c.dispatch)
		if l.ask(t, c.correlation, capability, target) {
			t.Errorf("%s: unverified before any verdict", name)
		}
		l.judged(t, c.correlation, c.verdict)
		if !l.ask(t, c.correlation, capability, target) {
			t.Errorf("%s: the doubtful verdict was read as nothing", name)
		}
	}
	if l.ask(t, corr, capability, target) {
		t.Error("a doubtful verdict of another correlation counted")
	}
}

// SR and SR2 on noema#1830 (RCV-02, EXE-18; REQ-RCV-001, INV-04): Outcome's verdict that a handoff was opened is about no write. It has no reason and no receipt, so it was read as a doubtful verdict on a
// receipt, and a valid write later in the same conversation went to a person.
func TestTheVerdictOnAHandoffIsNoVerdictOnAWrite(t *testing.T) {
	l := newLied(t)
	handoff := map[string]any{"schema_version": "1.0", "handoff_ref": "hof_synth0001", "basis": "OPENED",
		"verdict": map[string]any{"verdict": "ACHIEVED", "evidence_reads": []string{"recev_synth0001"}, "verified_at": "2026-01-02T03:04:05Z"}}
	l.put(t, l.verdicts, l.outcomeA, "core-outcome", corr, "VERDICT", "hof_synth0001", handoff)
	if l.ask(t, corr, capability, target) {
		t.Fatal("the opening of a handoff was read as a write with no effect")
	}
	// It hides nothing: the write that has no effect is still found, and the same payload under a reference that is not a handoff's still counts.
	l.sent(t, corr, "grt_first", "rcp_first", keyOf(capability, target))
	l.judged(t, corr, verdictOn("rcp_first", "NOT_ACHIEVED", unverified))
	if !l.ask(t, corr, capability, target) {
		t.Fatal("a handoff's verdict hid a write with no effect")
	}
	l.judged(t, "corr_NOHANDOFF", handoff)
	if !l.ask(t, "corr_NOHANDOFF", "sim.cap.third", target) {
		t.Fatal("a verdict that says it is a handoff's, under another reference, was believed")
	}
}

// REQ-SEC-004, INV-12 and fail closed: another tenant's Record is never read for the key, and a question that cannot be answered is an error, never "verified".
func TestA1549TheUnverifiedReaderNeverCrossesATenantAndNeverGuesses(t *testing.T) {
	l := newLied(t)
	l.sent(t, corr, "grt_first", "rcp_first", keyOf(capability, target))
	l.judged(t, corr, verdictOn("rcp_first", "NOT_ACHIEVED", unverified))
	key := intake.DispatchKey{TenantID: tenantB, CorrelationID: corr, CapabilityID: capability, TargetRef: target}
	if got, err := l.keys.PostconditionUnverified(ctx(t), key); err != nil || got {
		t.Fatalf("tenant B: %t, %v; want false", got, err)
	}
	only, err := trustpg.NewKeyDispatches(readers{tenantA: l.readerA})
	if err != nil {
		t.Fatal(err)
	}
	for name, k := range map[string]intake.DispatchKey{
		"no tenant":      {CorrelationID: corr, CapabilityID: capability, TargetRef: target},
		"no correlation": {TenantID: tenantA, CapabilityID: capability, TargetRef: target},
		"no capability":  {TenantID: tenantA, CorrelationID: corr, TargetRef: target},
		"no target":      {TenantID: tenantA, CorrelationID: corr, CapabilityID: capability},
		"unknown tenant": key,
	} {
		if got, err := only.PostconditionUnverified(ctx(t), k); err == nil {
			t.Errorf("%s: %t and no error", name, got)
		}
	}
	good := intake.DispatchKey{TenantID: tenantA, CorrelationID: corr, CapabilityID: capability, TargetRef: target}
	if _, err := l.keys.PostconditionUnverified(context.Background(), good); err == nil {
		t.Error("a call with no deadline was answered")
	}
	l.readerA.Close()
	if got, err := l.keys.PostconditionUnverified(ctx(t), good); err == nil {
		t.Errorf("a Record that cannot be read: %t and no error", got)
	}
}
