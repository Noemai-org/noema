package store_test

// OUT-06 slice 3, round 3 (A1132, A1147, A1133, A1129; REQ-VER-006, REQ-VER-007, REQ-AUD-001; INV-37, INV-11, INV-38; EC-E16, PERD 32.4): Outcome opens the watch on the original in the same transaction that
// stores the remedy's ACHIEVED verdict, and, when the remedy reaches ACHIEVED late through an A985 finding, in the transaction of that finding. Never for any other verdict. The watch takes its first read of
// the original when it opens, and when that read finds the original the incident opens at once and the room is never released. Real PostgreSQL, a real signed chain, a real effect slot.
// SYNTHETIC data only (AGENT-25).

import (
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/recordsig"
	"github.com/Noemai-org/noema/services/core/internal/sigfixture"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/outcome/effectfinding"
	"github.com/Noemai-org/noema/services/core/outcome/effectverify"
	"github.com/Noemai-org/noema/services/core/outcome/postremedy"
	"github.com/Noemai-org/noema/services/core/outcome/store"
	"github.com/Noemai-org/noema/services/core/outcome/verifier"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

const (
	origCorr = "corr_original1"
	rUnit    = "ex.unit.items"
	// the remedy's decision: a decision id of the contract's shape (the world's own, dec_<grant>, has an underscore the contract's DecisionId does not allow)
	rDecision = "dec_remedyone"
)

// remedyWatch is the watch the composition asks Outcome to open for the remedy of the slot of makeRemedySlot: its decision, slot and grant, the window, and the first read of the original, whose
// answer is the caller's.
func remedyWatch(now time.Time, answer string, magnitude int64) *verifier.RemedyWatch {
	read := &verifier.OriginalRead{CorrelationID: origCorr, Answer: answer, Capability: fCapability, TargetRef: fTarget, AsOf: now.Add(-time.Second), InFlightHorizonSeconds: i64(60)}
	if answer == postremedy.AnswerFound {
		read.Unit, read.Magnitude = rUnit, magnitude
	}
	return &verifier.RemedyWatch{DecisionID: rDecision, SlotKey: fSlot, SlotEpoch: 1, GrantID: fGrant, WindowMS: i64(3600 * 1000), FirstRead: read}
}

// makeRemedySlot reserves the slot of the remedy's decision with the grant fGrant and advances it to the state; the remedy's watch is of this slot.
func (w *world) makeRemedySlot(t *testing.T, exec *pgxpool.Pool, state string) {
	t.Helper()
	if _, err := w.admin.Exec(ctx(t), `INSERT INTO decision_record (decision_id, tenant_id, json, outcome, intent_hash, policy_versions_json, sig_key_id, sig_value) VALUES ($2::text, $1, jsonb_build_object('decision_id', $2::text, 'tenant_id', $1::text, 'outcome', 'ALLOW', 'sig', jsonb_build_object('key_id', 'k', 'value', 's')) || `+testpg.BoundFieldsSQL+`, 'ALLOW', 'sha256:' || repeat('0', 64), '[]', 'k', 's')`, tenant, rDecision); err != nil {
		t.Fatalf("decision of the remedy: %v", err)
	}
	if _, err := w.admin.Exec(ctx(t), `INSERT INTO decision_grant (grant_id, tenant_id, decision_id, nonce, json, policy_id, policy_version, expires_at, sig_key_id, sig_value)
		SELECT $1, $2, d.decision_id, 'n_' || $1, jsonb_build_object('decision_id', d.decision_id, 'tenant_id', $2::text, 'capability_id', $4::text, 'target_ref', $5::text, 'correlation_id', $6::text, 'slot_key', $7::text) || `+testpg.GrantBoundSQL+`,
		'pol_1', '1', now() + interval '1 hour', 'k1', 'aa' FROM decision_record d WHERE d.tenant_id = $2 AND d.decision_id = $3`,
		fGrant, tenant, rDecision, fCapability, fTarget, corr, fSlot); err != nil {
		t.Fatalf("grant of the slot: %v", err)
	}
	tx, err := exec.Begin(ctx(t))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx(t)) }()
	if _, err := tx.Exec(ctx(t), `INSERT INTO grant_spend (grant_id, tenant_id, nonce, idempotency_key, attempt, spent_at) SELECT grant_id, tenant_id, nonce, 'idk_' || grant_id, 1, now() FROM decision_grant WHERE grant_id = $1`, fGrant); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx(t), `SELECT * FROM effect_slot_reserve($1, $2, $3, $4, $5)`, fSlot, fCapability, "lk_synth1", fGrant, rDecision); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx(t)); err != nil {
		t.Fatal(err)
	}
	if state != "RESERVED" {
		w.dispatchEvent(t, exec, fGrant)
	}
	for _, to := range map[string][]string{"RESERVED": nil, "DISPATCHED": {"DISPATCHED"}, "UNKNOWN": {"DISPATCHED", "UNKNOWN"}}[state] {
		if _, err := exec.Exec(ctx(t), `SELECT effect_slot_advance($1, 1, $2, $3)`, fSlot, to, fGrant); err != nil {
			t.Fatalf("advance to %s: %v", to, err)
		}
	}
	time.Sleep(20 * time.Millisecond) // a finding is read strictly after the slot's last transition (A945)
}

// executionSigner signs as core-execution with the world's own SYNTHETIC key, the one this database already holds for that identity (the receipts are signed with it).
type executionSigner struct{ k sigfixture.Key }

func (e executionSigner) SignRecordEvent(ctx context.Context, body map[string]any) (string, string, []byte, error) {
	jcs, err := crypto.CanonicalJSON(body)
	if err != nil {
		return "", "", nil, err
	}
	return e.k.ID, hex.EncodeToString(ed25519.Sign(e.k.Priv, append([]byte("noema/record-event/v1\n"), jcs...))), jcs, nil
}

// dispatchEvent puts the remedy's DISPATCH_ATTEMPTED on the Record as Execution writes it (A1200: the database refuses a watch that opens before it, or for a remedy with none): object_ref is the grant it
// spent, the instant is an hour before the earliest instant any test here uses for the watch's opening.
func (w *world) dispatchEvent(t *testing.T, exec *pgxpool.Pool, grant string) {
	t.Helper()
	clk := clock.NewManual(verifiedAt.Add(-time.Hour))
	app := &chain.Appender{Clock: clk, IDs: ids.New(clk, nil), Signers: map[string]chain.Signer{"core-execution": executionSigner{w.key}}}
	tx, err := exec.Begin(ctx(t))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx(t)) }()
	if _, err := app.Append(ctx(t), tx, chain.Event{TenantID: tenant, CorrelationID: corr, WrittenBy: "core-execution", Actor: "core-execution", EventType: "DISPATCH_ATTEMPTED", ObjectRef: grant}); err != nil {
		t.Fatalf("DISPATCH_ATTEMPTED of %s: %v", grant, err)
	}
	if err := tx.Commit(ctx(t)); err != nil {
		t.Fatal(err)
	}
}

// watcherOn is the post-remedy writer on Outcome's own login, with the same appender and clock as the store that uses it.
func (w *world) watcherOn(t *testing.T, reader chain.Queryer, rec *chain.Appender, gen postremedy.IDSource, clk clock.Clock) *postremedy.Writer {
	t.Helper()
	return &postremedy.Writer{Pool: w.outcome(t), Reader: reader, Rec: rec, Clock: clk, IDs: gen, RollbackTimeout: 5 * time.Second}
}

// newRemedyFlow is a verdict flow whose store has a watcher and whose slot is the remedy's, dispatched.
func newRemedyFlow(t *testing.T, failAppend int32) *flow {
	t.Helper()
	f := newFlow(t, verifier.AuthValid, failAppend)
	f.makeRemedySlot(t, testpg.TenantLogin(t, f.admin, f.dsn, "execution_rw", tenant), "DISPATCHED")
	f.st.Watcher = f.watcherOn(t, testpg.TenantLogin(t, f.admin, f.dsn, "record_read", tenant), f.st.Rec, f.st.IDs, f.clk)
	return f
}

// newRemedyRig is a finding rig whose slot is the remedy's (in the given state) and whose store has a watcher.
func newRemedyRig(t *testing.T, slotState string, failAppend int32) *findingRig {
	t.Helper()
	w := newWorld(t)
	exec := testpg.TenantLogin(t, w.admin, w.dsn, "execution_rw", tenant)
	reader := testpg.TenantLogin(t, w.admin, w.dsn, "record_read", tenant)
	gen := ids.New(clock.System{}, nil)
	var recIDs chain.IDSource = gen
	if failAppend > 0 {
		recIDs = &failingIDs{inner: gen, n: failAppend}
	}
	rec := &chain.Appender{Clock: clock.System{}, IDs: recIDs, Signers: recordsig.For(t, w.admin, "finding", nil, "core-outcome")}
	fs := &store.FindingStore{Pool: w.outcome(t), Reader: reader, Rec: rec, RollbackTimeout: 5 * time.Second}
	rd := &answerReader{answer: absentNow}
	wr, err := effectfinding.New(effectfinding.Config{Clock: clock.System{}, Reader: rd, Store: fs})
	if err != nil {
		t.Fatal(err)
	}
	fs.Watcher = w.watcherOn(t, reader, rec, gen, clock.System{})
	r := &findingRig{world: w, exec: exec, store: fs, writer: wr, rd: rd, ids: gen}
	w.makeRemedySlot(t, exec, slotState)
	return r
}

func (w *world) remedyEvents(t testing.TB) []string {
	t.Helper()
	rows, err := w.admin.Query(ctx(t), `SELECT event_type FROM record_event WHERE tenant_id = $1 AND event_type IN ('VERDICT', 'POST_REMEDY_WATCH_OPENED', 'POST_REMEDY_WATCH_CLOSED', 'INCIDENT_OPENED', 'VERIFICATION_READ') ORDER BY seq`, tenant)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		out = append(out, s)
	}
	return out
}

// A1132, REQ-VER-007, EC-E16: Outcome opens the watch on the original in the same transaction in which it stores the remedy's ACHIEVED verdict. The verdict row, the VERDICT event, the watch row, its
// opening event and its first read are written by one transaction, in that order of the Record: the reads of the verdict, the verdict, then the watch.
func TestAnAchievedRemedyVerdictOpensItsWatchInTheSameTransaction(t *testing.T) {
	f := newRemedyFlow(t, 0)
	f.req.RemedyWatch = remedyWatch(f.clk.Now(), postremedy.AnswerAbsentAuthoritative, 0)
	res, err := f.v.Verify(ctx(t), f.req)
	if err != nil || res.Verdict != verifier.Achieved {
		t.Fatalf("%+v %v", res, err)
	}
	if got := f.remedyEvents(t); !eq(got, []string{"VERIFICATION_READ", "VERIFICATION_READ", "VERDICT", "POST_REMEDY_WATCH_OPENED", "VERIFICATION_READ"}) {
		t.Fatalf("events = %v, want the reads and the verdict of the verification, then the opening of the watch and its first read", got)
	}
	var verdictXmin, watchXmin, eventXmin string
	if err := f.admin.QueryRow(ctx(t), `SELECT xmin::text FROM outcome_verdict WHERE verdict_id = $1`, res.VerdictID).Scan(&verdictXmin); err != nil {
		t.Fatal(err)
	}
	if err := f.admin.QueryRow(ctx(t), `SELECT xmin::text FROM post_remedy_watch WHERE decision_id = $1 AND state = 'OPEN'`, rDecision).Scan(&watchXmin); err != nil {
		t.Fatalf("the watch: %v", err)
	}
	if err := f.admin.QueryRow(ctx(t), `SELECT xmin::text FROM record_event WHERE event_type = 'POST_REMEDY_WATCH_OPENED'`).Scan(&eventXmin); err != nil {
		t.Fatal(err)
	}
	if verdictXmin != watchXmin || verdictXmin != eventXmin {
		t.Errorf("verdict %s, watch %s, opening event %s: one transaction must have written all three", verdictXmin, watchXmin, eventXmin)
	}
	f.verifyChain(t)
}

// A1132: the store never opens a watch for a verdict other than ACHIEVED, whatever it is asked: the verdict is stored, no watch, no event of one, no first read, and so the room stays taken (nothing
// can release it, because nothing closes). Every other verdict value of the enum is asked, through a verifier that hands the store the watch with each of them.
func TestTheStoreOpensNoWatchForAnyVerdictButAchieved(t *testing.T) {
	for name, c := range map[string]struct {
		verdict verifier.Verdict
		arrange func(*flow)
	}{
		"UNKNOWN": {verifier.Unknown, func(f *flow) { f.pages.err = &verifier.ReadError{Kind: verifier.ReadUnavailable} }},
		"NOT_ACHIEVED": {verifier.NotAchieved, func(f *flow) {
			f.pages.byKey, f.pages.byTx = []verifier.TargetPage{done()}, []verifier.TargetPage{done()}
		}},
		"PENDING_EXTERNAL": {verifier.PendingExternal, func(f *flow) {
			f.pages.byKey, f.pages.byTx = []verifier.TargetPage{done(theCase("CLOSED"))}, []verifier.TargetPage{done(theCase("CLOSED"))}
			now := f.clk.Now()
			f.req.Definition.Pending = &verifier.Pending{Predicate: "exists(case where case.status == 'CLOSED')", Triggers: []string{"synthetic.evt.case.updated"}, NextCheckAt: now.Add(time.Minute), DeadlineAt: now.Add(time.Hour)}
		}},
	} {
		t.Run(name, func(t *testing.T) {
			f := newRemedyFlow(t, 0)
			c.arrange(f)
			asked := &watchGiver{inner: f.st, watch: remedyWatch(f.clk.Now(), postremedy.AnswerFound, 5)}
			res, err := f.build(asked).Verify(ctx(t), f.req)
			if err != nil || res.Verdict != c.verdict {
				t.Fatalf("%+v %v, want %s", res, err, c.verdict)
			}
			if asked.writes != 1 || asked.verdicts[0] != c.verdict {
				t.Fatalf("the store was asked to write %v, want one %s verdict with the watch", asked.verdicts, c.verdict)
			}
			for _, q := range []string{`SELECT count(*) FROM post_remedy_watch`, `SELECT count(*) FROM incident`,
				`SELECT count(*) FROM record_event WHERE event_type IN ('POST_REMEDY_WATCH_OPENED', 'POST_REMEDY_WATCH_CLOSED', 'INCIDENT_OPENED')`} {
				if n := f.count(t, q); n != 0 {
					t.Errorf("%s = %d for a %s verdict", q, n, c.verdict)
				}
			}
			if n := f.count(t, `SELECT count(*) FROM outcome_verdict WHERE verdict = $1`, string(c.verdict)); n != 1 {
				t.Errorf("%d %s verdicts stored, want the verdict stored without a watch", n, c.verdict)
			}
		})
	}
}

// watchGiver is a verifier.Store that hands the real store the watch with every verdict it is asked to write, whatever the verdict is: it shows what the store itself does with it.
type watchGiver struct {
	inner    *store.Store
	watch    *verifier.RemedyWatch
	writes   int
	verdicts []verifier.Verdict
}

func (g *watchGiver) FindVerdict(c context.Context, tenantID, verificationID string) (verifier.Found, bool, error) {
	return g.inner.FindVerdict(c, tenantID, verificationID)
}
func (g *watchGiver) LoadReceipt(c context.Context, tenantID, receiptID string) (verifier.Receipt, error) {
	return g.inner.LoadReceipt(c, tenantID, receiptID)
}
func (g *watchGiver) RecordVerdict(c context.Context, w verifier.Write) error {
	g.writes++
	g.verdicts = append(g.verdicts, w.Verdict.Verdict)
	w.RemedyWatch = g.watch
	return g.inner.RecordVerdict(c, w)
}

// A1132, EC-E16: a failure of the watch's opening rolls the verdict back with it: no verdict, no VERDICT event, no read of the verification, no outbox event. A watch the database refuses (the slot is
// not the remedy's) and a refused append at each of the five places the Record is written are tried.
func TestAFailedWatchOpenLeavesNoVerdictAndNoEvent(t *testing.T) {
	check := func(t *testing.T, f *flow) {
		t.Helper()
		for _, q := range []string{`SELECT count(*) FROM outcome_verdict`, `SELECT count(*) FROM post_remedy_watch`, `SELECT count(*) FROM outbox_event`, `SELECT count(*) FROM record_event WHERE event_type <> 'DISPATCH_ATTEMPTED'`} {
			if n := f.count(t, q); n != 0 {
				t.Fatalf("%s = %d after the watch failed to open", q, n)
			}
		}
	}
	t.Run("the database refuses the watch", func(t *testing.T) {
		f := newRemedyFlow(t, 0)
		bad := remedyWatch(f.clk.Now(), postremedy.AnswerAbsentAuthoritative, 0)
		bad.GrantID = "grt_notthis1"
		f.req.RemedyWatch = bad
		res, err := f.v.Verify(ctx(t), f.req)
		if !errors.Is(err, postremedy.ErrRefused) || res != (verifier.Result{}) {
			t.Fatalf("%+v %v, want ErrRefused and no result", res, err)
		}
		check(t, f)
		f.req.RemedyWatch = remedyWatch(f.clk.Now(), postremedy.AnswerAbsentAuthoritative, 0)
		if res, err := f.v.Verify(ctx(t), f.req); err != nil || res.Verdict != verifier.Achieved {
			t.Fatalf("control: the same verification with the remedy's own watch is stored: %+v %v", res, err)
		}
	})
	for n := int32(1); n <= 5; n++ { // two reads, VERDICT, the watch's opening, its first read
		t.Run(fmt.Sprintf("append %d is refused", n), func(t *testing.T) {
			f := newRemedyFlow(t, n)
			f.req.RemedyWatch = remedyWatch(f.clk.Now(), postremedy.AnswerAbsentAuthoritative, 0)
			if res, err := f.v.Verify(ctx(t), f.req); err == nil {
				t.Fatalf("a refused append returned a result: %+v", res)
			}
			check(t, f)
		})
	}
}

// Fail closed: a verdict that asks for a watch of a store that has no watcher is not stored.
func TestAStoreWithNoWatcherStoresNoVerdictThatAsksForAWatch(t *testing.T) {
	f := newRemedyFlow(t, 0)
	f.st.Watcher = nil
	f.req.RemedyWatch = remedyWatch(f.clk.Now(), postremedy.AnswerAbsentAuthoritative, 0)
	if res, err := f.v.Verify(ctx(t), f.req); err == nil {
		t.Fatalf("a verdict that asks for a watch was stored by a store with no watcher: %+v", res)
	}
	if n := f.count(t, `SELECT count(*) FROM outcome_verdict`); n != 0 {
		t.Errorf("%d verdicts stored", n)
	}
	f.req.RemedyWatch = nil
	if res, err := f.v.Verify(ctx(t), f.req); err != nil || res.Verdict != verifier.Achieved {
		t.Fatalf("control: a verdict that asks for none is stored: %+v %v", res, err)
	}
}

// ---- A1147: the remedy reaches ACHIEVED late, through an A985 finding ----

func (r *findingRig) foundByTheRemedy() {
	r.rd.answer = func() effectfinding.Answer {
		return effectfinding.Answer{Kind: effectverify.Found, Effect: &effectfinding.Effect{Command: fCommand, EffectRef: "eff_synth1", AppliedAt: clock.System{}.Now().UTC()}}
	}
}

func (r *findingRig) lateRequest(answer string, magnitude int64) effectfinding.Request {
	q := r.request()
	q.RemedyWatch = remedyWatch(clock.System{}.Now().UTC().Truncate(time.Millisecond), answer, magnitude)
	return q
}

func (r *findingRig) types(t testing.TB) []string { return r.remedyEvents(t) }

// A1147 (a of the ruling's first paragraph), A1132: the remedy slot is UNKNOWN. When the A985 finding says the remedy's effect exists (EFFECT_CONFIRMED, FOUND) its verdict is ACHIEVED, and Outcome opens the
// watch then, in the same transaction as that finding: the finding's event and its slot finding, then the watch and its first read. The first read finds the original absent, so the watch stays OPEN.
func TestARemedyThatReachesAchievedLateThroughAFindingOpensItsWatchThen(t *testing.T) {
	r := newRemedyRig(t, "UNKNOWN", 0)
	r.foundByTheRemedy()
	res, err := r.run(t, r.lateRequest(postremedy.AnswerAbsentAuthoritative, 0))
	if err != nil || res.Verdict != verifier.Achieved || res.Answer != effectverify.Found {
		t.Fatalf("%+v %v, want ACHIEVED on a FOUND finding", res, err)
	}
	if got := r.types(t); !eq(got, []string{"VERIFICATION_READ", "POST_REMEDY_WATCH_OPENED", "VERIFICATION_READ"}) {
		t.Fatalf("events = %v, want the finding, the opening of the watch and its first read", got)
	}
	if fs := r.slotFindings(t); len(fs) != 1 || fs[0].State != "EFFECT_CONFIRMED" {
		t.Errorf("slot findings %+v, want the one EFFECT_CONFIRMED of the remedy", fs)
	}
	var xs int
	if err := r.admin.QueryRow(ctx(t), `SELECT count(DISTINCT xmin::text) FROM record_event WHERE event_type IN ('VERIFICATION_READ', 'POST_REMEDY_WATCH_OPENED')`).Scan(&xs); err != nil || xs != 1 {
		t.Errorf("%d transactions wrote the finding and the watch (%v), want one", xs, err)
	}
	if n := r.count(t, `SELECT count(*) FROM post_remedy_watch WHERE state = 'OPEN'`); n != 1 {
		t.Errorf("%d open watches, want 1", n)
	}
	r.mustVerifyChain(t)
}

// A1147 (a), the REQUIRED TEST; A1129, A1133, A1134, INV-37: the original's late success happens BEFORE the watch opens. The remedy then reaches ACHIEVED late, through the A985 finding. The watch opens
// and its first read finds the original, so INCIDENT_OPENED is written and the watch closes LATE_SUCCESS with the hash of that read, in the same transaction. Trust's release path reads only the Record:
// the Record holds no NO_LATE_SUCCESS close, the database refuses one, the writer refuses one. No slot finding is written for the original, whose epoch is released (A1133).
func TestTheOriginalsLateSuccessBeforeTheWatchOpensIsCaughtByTheFirstReadAndTheRoomIsNeverReleased(t *testing.T) {
	r := newRemedyRig(t, "UNKNOWN", 0)
	r.foundByTheRemedy()
	res, err := r.run(t, r.lateRequest(postremedy.AnswerFound, 8))
	if err != nil || res.Verdict != verifier.Achieved {
		t.Fatalf("%+v %v", res, err)
	}
	if got := r.types(t); !eq(got, []string{"VERIFICATION_READ", "POST_REMEDY_WATCH_OPENED", "VERIFICATION_READ", "INCIDENT_OPENED", "POST_REMEDY_WATCH_CLOSED"}) {
		t.Fatalf("events = %v, want the finding, the watch, the first read, INCIDENT_OPENED and the close", got)
	}
	var xs int
	if err := r.admin.QueryRow(ctx(t), `SELECT count(DISTINCT xmin::text) FROM record_event WHERE event_type IN ('VERIFICATION_READ', 'POST_REMEDY_WATCH_OPENED', 'INCIDENT_OPENED', 'POST_REMEDY_WATCH_CLOSED')`).Scan(&xs); err != nil || xs != 1 {
		t.Errorf("%d transactions wrote the finding, the watch, the incident and the close (%v), want one", xs, err)
	}
	var result, incident, hash, readHash string
	if err := r.admin.QueryRow(ctx(t), `SELECT w.result, w.incident_id, w.evidence_hash, e.payload_hash FROM post_remedy_watch w
		JOIN record_event e ON e.event_type = 'VERIFICATION_READ' AND e.correlation_id = $1 WHERE w.state = 'CLOSED'`, origCorr).Scan(&result, &incident, &hash, &readHash); err != nil {
		t.Fatalf("the closed watch: %v", err)
	}
	if result != "LATE_SUCCESS" || incident == "" || hash != readHash || !strings.HasPrefix(hash, "sha256:") {
		t.Errorf("watch closed %s naming %q with hash %s, the first read's payload hash is %s", result, incident, hash, readHash)
	}
	var mag int64
	var u string
	if err := r.admin.QueryRow(ctx(t), `SELECT unit, magnitude FROM incident WHERE incident_id = $1`, incident).Scan(&u, &mag); err != nil || u != rUnit || mag != 8 {
		t.Errorf("incident %s %d (%v), want the full realised 8 of %s", u, mag, err, rUnit)
	}
	if fs := r.slotFindings(t); len(fs) != 1 || fs[0].State != "EFFECT_CONFIRMED" || fs[0].Key != fSlot {
		t.Errorf("slot findings %+v: want only the remedy's own, none written for the original (A1133)", fs)
	}
	// the Record is what Trust reads: no close with no late success is on it
	rows, err := r.admin.Query(ctx(t), `SELECT payload->>'result' FROM record_event WHERE event_type = 'POST_REMEDY_WATCH_CLOSED'`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	closes := 0
	for rows.Next() {
		var res string
		if err := rows.Scan(&res); err != nil {
			t.Fatal(err)
		}
		closes++
		if res != "LATE_SUCCESS" {
			t.Errorf("a close on the Record that is not a late success: %s", res)
		}
	}
	if closes != 1 {
		t.Errorf("%d closes on the Record, want exactly the late one", closes)
	}
	var closedID string
	if err := r.admin.QueryRow(ctx(t), `SELECT event_id FROM record_event WHERE event_type = 'POST_REMEDY_WATCH_CLOSED'`).Scan(&closedID); err != nil {
		t.Fatal(err)
	}
	var watchID string
	if err := r.admin.QueryRow(ctx(t), `SELECT post_remedy_watch_id FROM post_remedy_watch`).Scan(&watchID); err != nil {
		t.Fatal(err)
	}
	if _, err := r.outcome(t).Exec(ctx(t), `SELECT post_remedy_watch_close($1, 'NO_LATE_SUCCESS', NULL, NULL, $2)`, watchID, closedID); err == nil {
		t.Error("the database let a closed watch close with no late success")
	}
	if _, err := r.store.Watcher.CloseWatch(ctx(t), postremedy.CloseRequest{TenantID: tenant, CorrelationID: corr, WatchID: watchID}); !errors.Is(err, postremedy.ErrClosedDifferently) {
		t.Errorf("the writer's close with no late success: %v, want ErrClosedDifferently", err)
	}
	r.mustVerifyChain(t)
}

// A1147 (b): the remedy settled absent (EFFECT_ABSENT_CONFIRMED) leaves only the original's effect, so there is no double effect: no watch opens and no incident, even when the composition supplied the
// watch. The finding is written as before.
func TestARemedySettledAbsentOpensNoWatchAndNoIncident(t *testing.T) {
	r := newRemedyRig(t, "UNKNOWN", 0)
	res, err := r.run(t, r.lateRequest(postremedy.AnswerFound, 5)) // the default reader answers ABSENT_AUTHORITATIVE
	if err != nil || res.Verdict != verifier.NotAchieved || !res.AbsenceProven {
		t.Fatalf("%+v %v", res, err)
	}
	if got := r.types(t); !eq(got, []string{"VERIFICATION_READ"}) {
		t.Fatalf("events = %v, want the finding alone", got)
	}
	if n := r.count(t, `SELECT count(*) FROM post_remedy_watch`) + r.count(t, `SELECT count(*) FROM incident`); n != 0 {
		t.Errorf("%d watches and incidents, want none", n)
	}
}

// A1132 and A1147: only a verdict of ACHIEVED opens a watch. A FOUND finding of an effect that is not the remedy's command (NOT_ACHIEVED), one whose command cannot be told (UNKNOWN), and an answer
// that is not yet knowledge (PENDING_EXTERNAL) open none and leave the room taken.
func TestAFindingThatIsNotAnAchievedVerdictOpensNoWatch(t *testing.T) {
	for name, answer := range map[string]effectfinding.Answer{
		"FOUND of another command (NOT_ACHIEVED)": {Kind: effectverify.Found, Effect: &effectfinding.Effect{Command: "ex.cmd.other", EffectRef: "eff_synth1", AppliedAt: clock.System{}.Now().UTC()}},
		"FOUND with no effect (UNKNOWN)":          {Kind: effectverify.Found},
		"NOT_YET_KNOWN (PENDING_EXTERNAL)":        {Kind: effectverify.NotYetKnown},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRemedyRig(t, "UNKNOWN", 0)
			answer := answer
			r.rd.answer = func() effectfinding.Answer { return answer }
			res, err := r.run(t, r.lateRequest(postremedy.AnswerFound, 5))
			if err != nil || res.Verdict == verifier.Achieved {
				t.Fatalf("%+v %v, want a verdict that is not ACHIEVED", res, err)
			}
			if n := r.count(t, `SELECT count(*) FROM post_remedy_watch`) + r.count(t, `SELECT count(*) FROM incident`); n != 0 {
				t.Errorf("%d watches and incidents for a %s verdict, want none", n, res.Verdict)
			}
			for _, e := range r.types(t) {
				if e != "VERIFICATION_READ" {
					t.Errorf("event %s on the Record", e)
				}
			}
		})
	}
}

// A1147, EC-E16: the watch is opened in the finding's transaction, so the failure of one is the failure of both: a watch the database refuses, and a refused append at each of the four places, leave no
// finding event, no slot finding and no watch; and a finding that asks for a watch of a store with no watcher is not stored.
func TestAFailedWatchOpenLeavesNoFindingEither(t *testing.T) {
	check := func(t *testing.T, r *findingRig) {
		t.Helper()
		if n := len(r.events(t)); n != 0 {
			t.Errorf("%d findings on the Record", n)
		}
		if n := len(r.slotFindings(t)); n != 0 {
			t.Errorf("%d slot findings", n)
		}
		if n := r.count(t, `SELECT count(*) FROM post_remedy_watch`); n != 0 {
			t.Errorf("%d watches", n)
		}
	}
	t.Run("the database refuses the watch", func(t *testing.T) {
		r := newRemedyRig(t, "UNKNOWN", 0)
		r.foundByTheRemedy()
		q := r.lateRequest(postremedy.AnswerAbsentAuthoritative, 0)
		q.RemedyWatch.GrantID = "grt_notthis1"
		if res, err := r.run(t, q); !errors.Is(err, postremedy.ErrRefused) {
			t.Fatalf("%+v %v, want ErrRefused", res, err)
		}
		check(t, r)
	})
	for n := int32(1); n <= 4; n++ { // the finding, the watch's opening, its first read, and for a found original the incident
		t.Run(fmt.Sprintf("append %d is refused", n), func(t *testing.T) {
			r := newRemedyRig(t, "UNKNOWN", n)
			r.foundByTheRemedy()
			if res, err := r.run(t, r.lateRequest(postremedy.AnswerFound, 5)); err == nil {
				t.Fatalf("a refused append returned a result: %+v", res)
			}
			check(t, r)
		})
	}
	t.Run("no watcher", func(t *testing.T) {
		r := newRemedyRig(t, "UNKNOWN", 0)
		r.store.Watcher = nil
		r.foundByTheRemedy()
		if res, err := r.run(t, r.lateRequest(postremedy.AnswerAbsentAuthoritative, 0)); err == nil {
			t.Fatalf("a finding that asks for a watch was stored by a store with no watcher: %+v", res)
		}
		check(t, r)
	})
}

// A1147, A1132: the finding store opens a watch for a FOUND finding only. A finding of any other answer that is handed a watch (the finding writer never does) is stored alone, and the watch is not opened.
func TestTheFindingStoreOpensNoWatchForAFindingThatIsNotFound(t *testing.T) {
	r := newRemedyRig(t, "UNKNOWN", 0)
	now := clock.System{}.Now().UTC().Truncate(time.Millisecond)
	_, err := r.store.Record(ctx(t), effectfinding.Write{TenantID: tenant, CorrelationID: corr, ReadID: fRead,
		Finding: effectfinding.Finding{Answer: effectverify.AbsentAuthoritative, Capability: fCapability, TargetRef: fTarget, AsOf: now, InFlightHorizonSeconds: 60},
		Slot:    &effectfinding.SlotFinding{Key: fSlot, Epoch: 1, State: effectfinding.SlotEffectAbsentConfirmed, AsOf: now}, Watch: remedyWatch(now, postremedy.AnswerFound, 5)})
	if err != nil {
		t.Fatal(err)
	}
	if n := r.count(t, `SELECT count(*) FROM post_remedy_watch`) + r.count(t, `SELECT count(*) FROM incident`); n != 0 {
		t.Errorf("%d watches and incidents for an absence", n)
	}
	if got := r.types(t); !eq(got, []string{"VERIFICATION_READ"}) {
		t.Errorf("events %v, want the finding alone", got)
	}
}
