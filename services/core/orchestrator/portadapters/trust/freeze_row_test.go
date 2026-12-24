package trustport

// RES-02 (REQ-RES-002, INV-20; A642, A677, interim, relayed): the freeze row on the real Record. CONTRADICTION_FREEZE_SET is appended by Trust's own identity and read back as the
// latest state of the target; CONTRADICTION_FREEZE_CLEARED needs a Trust decision of the tenant that is a resolution (an ALLOW) or an escalation (an ESCALATE), and a freeze that is recorded.
// A reader that cannot answer is FreezeUnknown, never "no freeze". All data is SYNTHETIC.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/evidence/snapshot"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/internal/recordsig"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/intake"
	"github.com/Noemai-org/noema/services/core/trust/reconcile"
	"github.com/Noemai-org/noema/services/core/trust/recorder"
)

const frzTarget = "tx_FrzTarget01"

type frzWorld struct {
	*recWorld
	row *FreezeRow
}

func newFrzWorld(t *testing.T) *frzWorld {
	t.Helper()
	w := newRecWorldWith(t, recorder.NewEscalationSet(recCap))
	clk := clock.NewManual(time.Date(2026, 11, 27, 9, 0, 0, 0, time.UTC))
	app := &chain.Appender{Clock: clk, IDs: ids.New(clk, nil), Signers: recordsig.For(t, w.admin, "recorder", nil, "core-trust")}
	row := NewFreezeRow(FreezeRowConfig{Begin: recPool{w.trust}, Reads: func(string) chain.Queryer { return w.reader }, Appender: app})
	return &frzWorld{recWorld: w, row: row}
}

func (w *frzWorld) state(t *testing.T) reconcile.RecordedFreeze {
	t.Helper()
	return reconcile.ReadFreeze(recCtx(t), w.row, recTenant, frzTarget)
}

// frzCorr is the correlation of the decisions the recorder world writes (recorder_test.go): the freeze row's SET names the same investigation (SR on #1035).
const frzCorr = "corr_ABC123"

func (w *frzWorld) set(t *testing.T) { w.setIn(t, frzCorr) }

func (w *frzWorld) setIn(t *testing.T, corr string) {
	t.Helper()
	fs := reconcile.FreezeSet{TenantID: recTenant, CorrelationID: corr, Target: frzTarget, RulesetID: "fin.recon.rules@2", RuleID: "R4@2", Evidence: []string{"ev_A1", "ev_B2"}, Labels: []string{"switch_failed_credit_credited"}}
	if err := w.row.RecordFreezeSet(recCtx(t), fs); err != nil {
		t.Fatal(err)
	}
}

func (w *frzWorld) events(t *testing.T) []chain.Row {
	t.Helper()
	rows, err := chain.ReadChain(recCtx(t), w.reader)
	if err != nil {
		t.Fatal(err)
	}
	var out []chain.Row
	for _, r := range rows {
		if r.EventType == "CONTRADICTION_FREEZE_SET" || r.EventType == "CONTRADICTION_FREEZE_CLEARED" {
			out = append(out, r)
		}
	}
	return out
}

func TestATargetWithNoFreezeRowReadsAsNone(t *testing.T) {
	w := newFrzWorld(t)
	if got := w.state(t); got != reconcile.FreezeNone {
		t.Fatalf("got %v, want FreezeNone", got)
	}
}

func TestAFreezeSetIsRecordedByTrustAndReadBack(t *testing.T) {
	w := newFrzWorld(t)
	w.set(t)
	if got := w.state(t); got != reconcile.FreezeRecorded {
		t.Fatalf("got %v, want FreezeRecorded", got)
	}
	ev := w.events(t)
	if len(ev) != 1 || ev[0].EventType != "CONTRADICTION_FREEZE_SET" || ev[0].WrittenBy != "core-trust" || ev[0].ObjectRef != frzTarget {
		t.Fatalf("Record events %+v, want one CONTRADICTION_FREEZE_SET by core-trust about %s", ev, frzTarget)
	}
}

func TestAFreezeIsClearedOnlyByARecordedEscalationOrResolution(t *testing.T) {
	w := newFrzWorld(t)
	w.set(t)
	esc, err := w.a.Record(recCtx(t), escalateDisposition(t, 50))
	if err != nil || esc.DecisionID == "" {
		t.Fatalf("the escalation: %+v %v", esc, err)
	}
	for name, lift := range map[string]reconcile.FreezeLift{
		"a decision that does not exist":      {TenantID: recTenant, Target: frzTarget, By: reconcile.ClearedByEscalation, DecisionID: "dec_01NOSUCHDECISION"},
		"an escalation named as a resolution": {TenantID: recTenant, Target: frzTarget, By: reconcile.ClearedByResolution, DecisionID: esc.DecisionID},
	} {
		if err := w.row.RecordFreezeCleared(recCtx(t), lift); err == nil {
			t.Errorf("%s: the freeze was cleared", name)
		}
		if got := w.state(t); got != reconcile.FreezeRecorded {
			t.Errorf("%s: state %v, want FreezeRecorded", name, got)
		}
	}
	if err := w.row.RecordFreezeCleared(recCtx(t), reconcile.FreezeLift{TenantID: recTenant, Target: frzTarget, By: reconcile.ClearedByEscalation, DecisionID: esc.DecisionID}); err != nil {
		t.Fatal(err)
	}
	if got := w.state(t); got != reconcile.FreezeCleared {
		t.Fatalf("got %v, want FreezeCleared", got)
	}
	if ev := w.events(t); len(ev) != 2 || ev[1].EventType != "CONTRADICTION_FREEZE_CLEARED" || ev[1].ObjectRef != frzTarget {
		t.Fatalf("Record events %+v, want the SET then the CLEARED", ev)
	}
}

func TestThereIsNothingToClearWhereNoFreezeIsRecorded(t *testing.T) {
	w := newFrzWorld(t)
	esc, err := w.a.Record(recCtx(t), escalateDisposition(t, 51))
	if err != nil {
		t.Fatal(err)
	}
	if err := w.row.RecordFreezeCleared(recCtx(t), reconcile.FreezeLift{TenantID: recTenant, Target: frzTarget, By: reconcile.ClearedByEscalation, DecisionID: esc.DecisionID}); err == nil {
		t.Fatal("a freeze that was never recorded was cleared")
	}
	if ev := w.events(t); len(ev) != 0 {
		t.Fatalf("Record events %+v, want none", ev)
	}
}

func TestANewContradictionAfterAClearingFreezesAgain(t *testing.T) {
	w := newFrzWorld(t)
	w.set(t)
	esc, err := w.a.Record(recCtx(t), escalateDisposition(t, 52))
	if err != nil {
		t.Fatal(err)
	}
	if err := w.row.RecordFreezeCleared(recCtx(t), reconcile.FreezeLift{TenantID: recTenant, Target: frzTarget, By: reconcile.ClearedByEscalation, DecisionID: esc.DecisionID}); err != nil {
		t.Fatal(err)
	}
	w.set(t)
	if got := w.state(t); got != reconcile.FreezeRecorded {
		t.Fatalf("got %v, want FreezeRecorded (the latest row decides)", got)
	}
}

type brokenQueryer struct{}

func (brokenQueryer) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return nil, errors.New("synthetic: the Record is unreachable")
}

func TestAReaderThatCannotAnswerIsUnknownNeverNone(t *testing.T) {
	w := newFrzWorld(t)
	for name, reads := range map[string]func(string) chain.Queryer{
		"the Record is unreachable": func(string) chain.Queryer { return brokenQueryer{} },
		"no reader for the tenant":  func(string) chain.Queryer { return nil },
	} {
		row := NewFreezeRow(FreezeRowConfig{Begin: recPool{w.trust}, Reads: reads, Appender: w.row.c.Appender})
		if got := reconcile.ReadFreeze(recCtx(t), row, recTenant, frzTarget); got != reconcile.FreezeUnknown {
			t.Errorf("%s: got %v, want FreezeUnknown", name, got)
		}
	}
}

// A756 (interim, relayed): the target reference is in the payload of both freeze events and is verified against the freeze row. A row whose payload names another target than its object
// reference is a defect: the reader answers unknown (frozen), and a clearing is refused where the recorded SET does not name the target.
func (w *frzWorld) appendRaw(t *testing.T, eventType, objectRef string, payload map[string]any) {
	t.Helper()
	tx, err := recPool{w.trust}.Begin(recCtx(t), recTenant)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(recCtx(t)) }()
	if _, err := w.row.c.Appender.Append(recCtx(t), tx, chain.Event{TenantID: recTenant, CorrelationID: frzCorr, WrittenBy: "core-trust", Actor: "core-trust", EventType: eventType, ObjectRef: objectRef, Payload: payload}); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(recCtx(t)); err != nil {
		t.Fatal(err)
	}
}

func payloadOf(t *testing.T, r chain.Row) map[string]any {
	t.Helper()
	var m map[string]any
	if r.Payload == nil {
		t.Fatalf("%s has no payload", r.EventType)
	}
	if err := json.Unmarshal([]byte(*r.Payload), &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestBothFreezeEventsCarryTheTargetReference(t *testing.T) {
	w := newFrzWorld(t)
	w.set(t)
	esc, err := w.a.Record(recCtx(t), escalateDisposition(t, 53))
	if err != nil {
		t.Fatal(err)
	}
	if err := w.row.RecordFreezeCleared(recCtx(t), reconcile.FreezeLift{TenantID: recTenant, Target: frzTarget, By: reconcile.ClearedByEscalation, DecisionID: esc.DecisionID}); err != nil {
		t.Fatal(err)
	}
	ev := w.events(t)
	if len(ev) != 2 {
		t.Fatalf("events %+v", ev)
	}
	for _, e := range ev {
		if got := payloadOf(t, e)["target_ref"]; got != frzTarget {
			t.Errorf("%s payload target_ref %v, want %s", e.EventType, got, frzTarget)
		}
	}
}

func TestARowThatNamesAnotherTargetInItsPayloadReadsAsUnknown(t *testing.T) {
	for _, kind := range []string{eventSet, eventCleared} {
		w := newFrzWorld(t)
		w.appendRaw(t, kind, frzTarget, map[string]any{"target_ref": "tx_OtherTarget9", "ruleset_id": "fin.recon.rules@2", "rule_id": "R4@2", "evidence": []string{"ev_A1"}, "labels": []string{"l"}, "cleared_by": "ESCALATION", "decision_id": "dec_01X"})
		if got := w.state(t); got != reconcile.FreezeUnknown {
			t.Errorf("%s: got %v, want FreezeUnknown", kind, got)
		}
	}
}

func TestAClearingIsRefusedWhereTheRecordedFreezeNamesAnotherTarget(t *testing.T) {
	w := newFrzWorld(t)
	w.appendRaw(t, eventSet, frzTarget, map[string]any{"target_ref": "tx_OtherTarget9", "ruleset_id": "fin.recon.rules@2", "rule_id": "R4@2", "evidence": []string{"ev_A1"}, "labels": []string{"l"}})
	esc, err := w.a.Record(recCtx(t), escalateDisposition(t, 54))
	if err != nil {
		t.Fatal(err)
	}
	if err := w.row.RecordFreezeCleared(recCtx(t), reconcile.FreezeLift{TenantID: recTenant, Target: frzTarget, By: reconcile.ClearedByEscalation, DecisionID: esc.DecisionID}); err == nil {
		t.Fatal("a freeze row that names another target was cleared")
	}
}

// SR on #1035 (finding 1; A756): a freeze is lifted by the decision that resolves THIS investigation, not by any decision of the tenant with the right outcome. The clearing decision names the
// same correlation as the recorded SET and is recorded after it. (The Decision Record has no target member; a target member is a contracts PR for both Founders and is listed.)
func TestADecisionOfAnotherInvestigationCannotClearTheFreeze(t *testing.T) {
	w := newFrzWorld(t)
	w.setIn(t, "corr_Other7")
	esc, err := w.a.Record(recCtx(t), escalateDisposition(t, 60))
	if err != nil {
		t.Fatal(err)
	}
	if err := w.row.RecordFreezeCleared(recCtx(t), reconcile.FreezeLift{TenantID: recTenant, Target: frzTarget, By: reconcile.ClearedByEscalation, DecisionID: esc.DecisionID}); err == nil {
		t.Fatal("a decision of another investigation cleared the freeze")
	}
	if got := w.state(t); got != reconcile.FreezeRecorded {
		t.Fatalf("state %v, want FreezeRecorded", got)
	}
}

func TestADecisionRecordedBeforeTheFreezeCannotClearIt(t *testing.T) {
	w := newFrzWorld(t)
	esc, err := w.a.Record(recCtx(t), escalateDisposition(t, 61))
	if err != nil {
		t.Fatal(err)
	}
	w.set(t)
	if err := w.row.RecordFreezeCleared(recCtx(t), reconcile.FreezeLift{TenantID: recTenant, Target: frzTarget, By: reconcile.ClearedByEscalation, DecisionID: esc.DecisionID}); err == nil {
		t.Fatal("a decision recorded before the freeze cleared it")
	}
}

// Codex on #1035 (P2): a lift whose `By` is neither ESCALATION nor RESOLUTION (a literal that skipped NewFreezeCleared) is refused, whatever decision follows the SET. REQ-RES-002; INV-20.
func TestAClearingWithAnUnknownByIsRefusedWhateverDecisionFollowsTheFreeze(t *testing.T) {
	w := newFrzWorld(t)
	w.set(t)
	esc, err := w.a.Record(recCtx(t), escalateDisposition(t, 62))
	if err != nil {
		t.Fatal(err)
	}
	for _, by := range []reconcile.ClearedBy{"", "BOGUS", "escalation"} {
		if err := w.row.RecordFreezeCleared(recCtx(t), reconcile.FreezeLift{TenantID: recTenant, Target: frzTarget, By: by, DecisionID: esc.DecisionID}); !errors.Is(err, ErrClearingDecision) {
			t.Errorf("By %q: error %v; want ErrClearingDecision", by, err)
		}
	}
	if got := w.state(t); got != reconcile.FreezeRecorded {
		t.Fatalf("state %v, want FreezeRecorded (nothing was cleared)", got)
	}
}

// Finding 2 and condition 4: a SET that cannot be appended is an error the caller must treat as a refusal (no grant, no write, retry), and a SET with no correlation writes nothing.
func TestAFreezeSetThatCannotBeAppendedIsAnErrorAndWritesNothing(t *testing.T) {
	w := newFrzWorld(t)
	fs := reconcile.FreezeSet{TenantID: recTenant, CorrelationID: "", Target: frzTarget, RulesetID: "fin.recon.rules@2", RuleID: "R4@2", Evidence: []string{"ev_A1"}, Labels: []string{"l"}}
	if err := w.row.RecordFreezeSet(recCtx(t), fs); err == nil {
		t.Fatal("a SET with no correlation was written")
	}
	broken := NewFreezeRow(FreezeRowConfig{Begin: recPool{w.trust}, Reads: func(string) chain.Queryer { return w.reader }, Appender: &chain.Appender{Clock: clock.NewManual(time.Date(2026, 11, 27, 9, 0, 0, 0, time.UTC)), IDs: ids.New(clock.NewManual(time.Date(2026, 11, 27, 9, 0, 0, 0, time.UTC)), nil)}}) // no signer for core-trust: the append fails
	fs.CorrelationID = frzCorr
	if err := broken.RecordFreezeSet(recCtx(t), fs); err == nil {
		t.Fatal("a SET whose append failed was reported as written")
	}
	if ev := w.events(t); len(ev) != 0 {
		t.Fatalf("Record events %+v, want none", ev)
	}
}

// Condition 3: two clearings at once write one CLEARED, never two.
func TestTwoClearingsAtOnceWriteOneClearedEvent(t *testing.T) {
	w := newFrzWorld(t)
	w.set(t)
	esc, err := w.a.Record(recCtx(t), escalateDisposition(t, 62))
	if err != nil {
		t.Fatal(err)
	}
	lift := reconcile.FreezeLift{TenantID: recTenant, Target: frzTarget, By: reconcile.ClearedByEscalation, DecisionID: esc.DecisionID}
	errs := make(chan error, 4)
	for i := 0; i < 4; i++ {
		go func() { errs <- w.row.RecordFreezeCleared(recCtx(t), lift) }()
	}
	ok := 0
	for i := 0; i < 4; i++ {
		if <-errs == nil {
			ok++
		}
	}
	cleared := 0
	for _, e := range w.events(t) {
		if e.EventType == "CONTRADICTION_FREEZE_CLEARED" {
			cleared++
		}
	}
	if cleared != 1 || ok != 1 {
		t.Fatalf("%d CLEARED events and %d successes from four clearings, want exactly one of each", cleared, ok)
	}
}

// sealedAllow records a real read ALLOW (no step, so no disposition) of the freeze's own investigation whose Decision Record names a snapshot SEALED by the real sealer over a real
// evidence item, with the classification given (SR on #1035, condition 1: a resolution ALLOW is not proof of resolution when its own snapshot still says the contradiction stands).
func (w *frzWorld) sealedAllow(t *testing.T, classification string) intake.RecordResult {
	t.Helper()
	ctx := recCtx(t)
	evidence := testpg.TenantLogin(t, w.admin, w.admin.Config().ConnString(), "evidence_rw", recTenant)
	payload := map[string]any{"credit_state": "NOT_CREDITED"}
	canon, err := crypto.CanonicalJSON(payload)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(canon)
	hash := "sha256:" + hex.EncodeToString(sum[:])
	raw, _ := json.Marshal(payload)
	at := time.Date(2026, 11, 6, 8, 59, 0, 0, time.UTC)
	ref, evID := "pay_frz_"+classification, "ev_frz_"+classification
	if _, err := evidence.Exec(ctx, `INSERT INTO evidence_payload (payload_ref, tenant_id, json, raw_hash, sensitivity, created_at) VALUES ($1, $2, $3::jsonb, $4, 'S2_internal', $5)`,
		ref, recTenant, string(raw), recHash(9), at); err != nil {
		t.Fatalf("payload: %v", err)
	}
	if _, err := evidence.Exec(ctx, `INSERT INTO evidence_item (evidence_id, tenant_id, correlation_id, source, source_record_id, read_by, read_at, effective_at, freshness_sla_seconds,
		authority_class, resource_scope, principal_scope, sensitivity, fact_status, payload_hash, payload_ref, created_at)
		VALUES ($1, $2, $3, 'fin.src.ledger', 'src_1', 'TRUST', $4, $4, 600, 'AUTHORITATIVE_FOR:debit_posted_or_reversed', 'res_synthetic', 'prn_synthetic', 'S2_internal', 'KNOWN', $5, $6, $4)`,
		evID, recTenant, frzCorr, at, hash, ref); err != nil {
		t.Fatalf("item: %v", err)
	}
	clk := clock.NewManual(time.Date(2026, 11, 27, 9, 0, 0, 0, time.UTC))
	sealer := &snapshot.Sealer{Rec: &chain.Appender{Clock: clk, IDs: ids.New(clk, nil), Signers: recordsig.For(t, w.admin, "recorder", nil, "core-trust")}, Clock: clk, IDs: ids.New(clk, nil)}
	tx, err := w.trust.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	sealed, err := sealer.Seal(ctx, tx, snapshot.Input{TenantID: recTenant, CorrelationID: frzCorr, EvidenceIDs: []string{evID}, ReconciliationID: "rec_synthetic", Classification: classification})
	if err != nil {
		t.Fatalf("seal: %v", err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	res, err := w.a.Record(ctx, allowNamingSnapshot(t, sealed.SnapshotID))
	if err != nil || res.DecisionID == "" {
		t.Fatalf("the ALLOW: %+v %v", res, err)
	}
	return res
}

// allowNamingSnapshot is recRequest with no step, with the evidence of its basis naming the snapshot given.
func allowNamingSnapshot(t *testing.T, snapshotID string) intake.RecordRequest {
	t.Helper()
	b, err := decide.NewBasisBuilder("fin.pack@1.0.0", recEpoch.Unix())
	if err != nil {
		t.Fatal(err)
	}
	if err := b.RecordEvidence(snapshotID, []decide.Freshness{{EvidenceID: "ev_1", EffectiveAt: recEpoch.Unix() - 30, Source: "fin.src.ledger", AgeSeconds: 30, EffectiveLimitSeconds: 300, LimitSetBy: decide.LimitByTrustProfile}}); err != nil {
		t.Fatal(err)
	}
	if err := b.RecordPolicy([]decide.PolicyRuleVersion{{RuleID: "fin.pol.default.permit_case_writes", PolicyID: "fin.pol", Version: "3.1"}}); err != nil {
		t.Fatal(err)
	}
	res, ok := decide.Admit(decide.IntentView{Version: 2}).Resolved()
	if !ok {
		t.Fatal("not resolved")
	}
	d, err := res.Allow(decide.Authority{Technical: decide.Pass, Policy: decide.Pass, Business: decide.Pass})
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
	return intake.RecordRequest{TenantID: recTenant, CorrelationID: "corr_ABC123", PrincipalID: "usr_88213", IntentID: "int_01J9X3", IntentHash: recHash(1), IntentVersion: 2,
		Decision: d, Evaluated: b.Sealed(), BasisDigest: digest, PlanHash: recHash(4)}
}

func (w *frzWorld) liftBy(t *testing.T, by reconcile.ClearedBy, decisionID string) error {
	t.Helper()
	return w.row.RecordFreezeCleared(recCtx(t), reconcile.FreezeLift{TenantID: recTenant, Target: frzTarget, By: by, DecisionID: decisionID})
}

// SR on #1035, condition 1 (REQ-RES-002, INV-20): an ALLOW of the same investigation recorded after the SET is not enough to resolve the contradiction when the sealed snapshot the
// ALLOW rests on still says CONTRADICTORY_STATE.
func TestAnAllowWhoseSealedSnapshotStillSaysContradictoryCannotClearTheFreeze(t *testing.T) {
	w := newFrzWorld(t)
	w.set(t)
	allow := w.sealedAllow(t, "CONTRADICTORY_STATE")
	if err := w.liftBy(t, reconcile.ClearedByResolution, allow.DecisionID); !errors.Is(err, ErrClearingDecision) {
		t.Fatalf("error %v; want ErrClearingDecision", err)
	}
	if got := w.state(t); got != reconcile.FreezeRecorded {
		t.Fatalf("state %v, want FreezeRecorded", got)
	}
}

// A snapshot that cannot be read (the ALLOW names one that was never sealed) is not proof either: fail closed.
func TestAnAllowWithNoReadableSnapshotCannotClearTheFreeze(t *testing.T) {
	w := newFrzWorld(t)
	w.set(t)
	allow, err := w.a.Record(recCtx(t), recRequest(t, 0))
	if err != nil || allow.DecisionID == "" {
		t.Fatalf("the ALLOW: %+v %v", allow, err)
	}
	if err := w.liftBy(t, reconcile.ClearedByResolution, allow.DecisionID); !errors.Is(err, ErrClearingDecision) {
		t.Fatalf("error %v; want ErrClearingDecision", err)
	}
	if got := w.state(t); got != reconcile.FreezeRecorded {
		t.Fatalf("state %v, want FreezeRecorded", got)
	}
}

// The same ALLOW with a snapshot that no longer says the contradiction stands is a resolution, and the freeze is cleared.
func TestAnAllowWhoseSealedSnapshotIsNotContradictoryClearsTheFreeze(t *testing.T) {
	w := newFrzWorld(t)
	w.set(t)
	allow := w.sealedAllow(t, "SUCCESS_CONFIRMED")
	if err := w.liftBy(t, reconcile.ClearedByResolution, allow.DecisionID); err != nil {
		t.Fatalf("a resolution ALLOW over a non-contradictory snapshot was refused: %v", err)
	}
	if got := w.state(t); got != reconcile.FreezeCleared {
		t.Fatalf("state %v, want FreezeCleared", got)
	}
}

// NEU-10, DEBT-72 slice B (INV-21): the freeze row reads the stored classification of a snapshot sealed under either name of a renamed class. The version 1 row is planted as the core wrote it.
func TestASnapshotOfEitherVersionIsReadByTheFreezeRow(t *testing.T) {
	const oldName = string(contracts.EnumsV1TransactionClassificationSETTLEMENTPENDING)
	for name, storedAs := range map[string]string{"version 1": oldName, "version 2": "FINALITY_PENDING"} {
		t.Run(name, func(t *testing.T) {
			w := newFrzWorld(t)
			w.set(t)
			allow := w.sealedAllow(t, "FINALITY_PENDING")
			if name == "version 1" {
				for _, q := range []string{`ALTER TABLE context_snapshot DISABLE TRIGGER USER`, `UPDATE context_snapshot SET reconciliation_classification = '` + oldName + `'`, `ALTER TABLE context_snapshot ENABLE TRIGGER USER`} {
					if _, err := w.admin.Exec(recCtx(t), q); err != nil {
						t.Fatal(err)
					}
				}
			}
			var got string
			if err := w.admin.QueryRow(recCtx(t), `SELECT reconciliation_classification FROM context_snapshot`).Scan(&got); err != nil || got != storedAs {
				t.Fatalf("stored as %q, %v; want %q", got, err, storedAs)
			}
			if err := w.liftBy(t, reconcile.ClearedByResolution, allow.DecisionID); err != nil {
				t.Fatalf("the ALLOW over a snapshot that is not contradictory was refused: %v", err)
			}
			if got := w.state(t); got != reconcile.FreezeCleared {
				t.Fatalf("state %v, want FreezeCleared", got)
			}
		})
	}
}
