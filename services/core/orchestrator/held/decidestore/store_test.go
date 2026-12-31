package decidestore_test

// UI-08 (O9 of docs#485; REQ-TRU-017, REQ-TRU-007, REQ-SEC-004, REQ-AUD-001; INV-03, INV-04, INV-07, INV-11, INV-12, INV-17; AGENT-08, AGENT-13, AGENT-16; EC-E16): the one decision of an operator on a held
// action, on a real PostgreSQL with every migration. The Record comes first: the event is appended and the row stored in one transaction, or neither. All data is SYNTHETIC (AGENT-25).

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/recordsig"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/migrations"
	"github.com/Noemai-org/noema/services/core/orchestrator/held/decidestore"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/db"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/platform/redaction"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/held"
	"github.com/Noemai-org/noema/services/core/trust/held/heldstore"
)

func TestMain(m *testing.M) { testpg.Main(m) }

const (
	tenantA   = "ten_aa"
	tenantB   = "ten_bb"
	opOne     = "operator:op_synthetic_1"
	reasonMax = 200
)

func ctx(t testing.TB) context.Context {
	t.Helper()
	c, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	return c
}

type failingIDs struct {
	mu    sync.Mutex
	inner chain.IDSource
	fail  bool
}

func (f *failingIDs) ID(prefix string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail {
		return "", errors.New("synthetic: the Record refused the event")
	}
	return f.inner.ID(prefix)
}

type world struct {
	t            *testing.T
	admin        *pgxpool.Pool
	clk          *clock.Manual
	ids          *failingIDs
	adm, trustRW map[string]*pgxpool.Pool
	store        *decidestore.Store
}

func newWorld(t *testing.T) *world {
	t.Helper()
	admin, dsn := testpg.NewDatabase(t)
	if _, err := db.Migrate(ctx(t), admin, migrations.FS); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	clk := clock.NewManual(time.Date(2026, 12, 30, 10, 0, 0, 0, time.UTC))
	w := &world{t: t, admin: admin, clk: clk, ids: &failingIDs{inner: ids.New(clk, nil)}, adm: map[string]*pgxpool.Pool{}, trustRW: map[string]*pgxpool.Pool{}}
	app := &chain.Appender{Clock: clk, IDs: w.ids, Signers: recordsig.All(t, admin, "decidestore", nil)}
	w.store = &decidestore.Store{Appender: app, Clock: clk, ReasonMax: reasonMax, Mask: redaction.New().MaskIdentifiers}
	for _, id := range []string{tenantA, tenantB} {
		if _, err := admin.Exec(ctx(t), `INSERT INTO tenant (tenant_id, name) VALUES ($1, 'Synthetic')`, id); err != nil {
			t.Fatal(err)
		}
		w.adm[id] = testpg.EmitterLogin(t, admin, dsn, id, "admin")
		w.trustRW[id] = testpg.TenantLogin(t, admin, dsn, "trust_rw", id)
	}
	return w
}

func (w *world) tx(p *pgxpool.Pool, f func(pgx.Tx) error) error {
	w.t.Helper()
	c := ctx(w.t)
	tx, err := p.Begin(c)
	if err != nil {
		w.t.Fatal(err)
	}
	if err := f(tx); err != nil {
		_ = tx.Rollback(c)
		return err
	}
	return tx.Commit(c)
}

// hold stores a hold of the tenant for the action `inv_<suffix>` and returns its version.
func (w *world) hold(tenant, suffix string, state held.State, mutate func(*held.Hold)) string {
	w.t.Helper()
	h := held.Hold{Ref: "hld_" + suffix, InvestigationID: "inv_" + suffix, CorrelationID: "corr_" + suffix, DecisionID: "dec_" + suffix, IntentHash: "sha256:" + strings.Repeat("ab", 32),
		RequestedBy: "usr_requester", State: state, ReasonCode: "identity_unreachable", Reason: "The identity source could not be reached.", ReleaseCondition: "The identity source answers again.",
		ActionText: "Change the delivery address", TargetMasked: "Account ending ****", Evidence: []held.Fact{{Label: "Source", Value: "identity"}}, PolicyVersion: "synth_policy@1.0",
		CreatedAt: w.clk.Now(), NotAfter: w.clk.Now().Add(24 * time.Hour)}
	if state == held.SentResultUnknown {
		h.Advice = held.AdviceDoNotResend
	}
	if mutate != nil {
		mutate(&h)
	}
	var v string
	if err := w.tx(w.trustRW[tenant], func(tx pgx.Tx) (err error) { v, err = (&heldstore.Store{}).Open(ctx(w.t), tx, tenant, h); return err }); err != nil {
		w.t.Fatal(err)
	}
	return v
}

func (w *world) decide(tenant, operator, suffix string, r held.Request) (decidestore.Result, error) {
	w.t.Helper()
	var res decidestore.Result
	err := w.tx(w.adm[tenant], func(tx pgx.Tx) (err error) {
		res, err = w.store.Decide(ctx(w.t), tx, tenant, operator, "inv_"+suffix, r)
		return err
	})
	return res, err
}

func (w *world) events(tenant string) int {
	w.t.Helper()
	var n int
	if err := w.admin.QueryRow(ctx(w.t), `SELECT count(*) FROM record_event WHERE tenant_id = $1 AND event_type = 'HOLD_DECISION_RECORDED'`, tenant).Scan(&n); err != nil {
		w.t.Fatal(err)
	}
	return n
}

func (w *world) rows(tenant string) int {
	w.t.Helper()
	var n int
	if err := w.admin.QueryRow(ctx(w.t), `SELECT count(*) FROM held_decision WHERE tenant_id = $1`, tenant).Scan(&n); err != nil {
		w.t.Fatal(err)
	}
	return n
}

const words = "The identity source is back and I checked it myself."

func req(kind held.Kind, version string) held.Request {
	r := held.Request{Kind: kind, Version: version, Reason: words}
	switch kind {
	case held.Recheck:
		r.Reason = ""
	case held.RecordOutcome:
		r.Observed = held.DidNotHappen
	}
	return r
}

func TestAnOverrideIsOnTheRecordFirstWithTheMaskedWordsAndAHashOfThem(t *testing.T) { // O9: the Record keeps the hold, the version, the decision, the approver and the time; AGENT-13
	w := newWorld(t)
	v := w.hold(tenantA, "one", held.NotSent, nil)
	res, err := w.decide(tenantA, opOne, "one", req(held.Override, v))
	if err != nil || res.Kind != held.Override || res.HoldRef != "hld_one" || res.EventID == "" || !res.NeedsFreshDecision {
		t.Fatalf("decide: %+v %v", res, err)
	}
	var actor, written, objectRef, payload, version string
	if err := w.admin.QueryRow(ctx(t), `SELECT actor, written_by, object_ref, payload::text, schema_version FROM record_event WHERE event_id = $1`, res.EventID).Scan(&actor, &written, &objectRef, &payload, &version); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(words))
	if actor != opOne || written != "admin" || objectRef != "hld_one" || version != "4.19" || !strings.Contains(payload, "sha256:"+hex.EncodeToString(sum[:])) || !strings.Contains(payload, "identity source") { // the Record carries the words masked (these have no digits, so as typed) beside the hash of them
		t.Errorf("event: actor %q by %q on %q at %q payload %s", actor, written, objectRef, version, payload)
	}
	var stored string
	if err := w.admin.QueryRow(ctx(t), `SELECT reason FROM held_decision WHERE event_id = $1`, res.EventID).Scan(&stored); err != nil || stored != words {
		t.Errorf("the decision row holds %q (%v)", stored, err)
	}
}

func TestADecisionTheRecordCarriesTheMaskedWordsAndTheHashOfTheUnmaskedOnes(t *testing.T) { // O9 (31 Dec 2026): the Record alone proves who gave what reason
	w := newWorld(t)
	v := w.hold(tenantA, "one", held.NotSent, nil)
	typed := "Card 4111 1111 1111 1111 was checked by hand."
	r := req(held.Override, v)
	r.Reason = typed
	res, err := w.decide(tenantA, opOne, "one", r)
	if err != nil {
		t.Fatalf("a reason with a card number is masked, not refused: %v", err)
	}
	var payload, stored string
	if err := w.admin.QueryRow(ctx(t), `SELECT payload::text FROM record_event WHERE event_id = $1`, res.EventID).Scan(&payload); err != nil {
		t.Fatal(err)
	}
	if err := w.admin.QueryRow(ctx(t), `SELECT reason FROM held_decision WHERE event_id = $1`, res.EventID).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(typed))
	masked := redaction.New().MaskIdentifiers(typed)
	var p map[string]any
	if err := json.Unmarshal([]byte(payload), &p); err != nil {
		t.Fatal(err)
	}
	if p["reason_masked"] != masked || p["reason_hash"] != "sha256:"+hex.EncodeToString(sum[:]) || stored != masked {
		t.Errorf("payload %v, stored %q, want masked %q and the hash of the typed words", p, stored, masked)
	}
	if strings.Contains(payload, "4111 1111") || strings.Contains(stored, "4111 1111") || masked == typed || !strings.Contains(masked, "1111") {
		t.Errorf("the typed digits reached the Record or the row: %s / %s", payload, stored)
	}
}

func TestAnUnknownResultNeverTakesAnOverrideOrARefusalAndTakesARecheckAgain(t *testing.T) { // INV-07
	w := newWorld(t)
	v := w.hold(tenantA, "one", held.SentResultUnknown, nil)
	for _, kind := range []held.Kind{held.Override, held.Refuse} {
		if _, err := w.decide(tenantA, opOne, "one", req(kind, v)); !errors.Is(err, held.ErrNotAllowed) {
			t.Errorf("%s on an unknown result: %v", kind, err)
		}
	}
	if w.events(tenantA) != 0 || w.rows(tenantA) != 0 {
		t.Fatal("a refused decision wrote something")
	}
	for i := 0; i < 2; i++ {
		if res, err := w.decide(tenantA, opOne, "one", req(held.Recheck, v)); err != nil || res.NeedsFreshDecision {
			t.Fatalf("re-check %d: %+v %v", i, res, err)
		}
	}
	res, err := w.decide(tenantA, opOne, "one", req(held.RecordOutcome, v))
	if err != nil || res.NeedsFreshDecision {
		t.Fatalf("record outcome: %+v %v", res, err)
	}
	var observed string
	if err := w.admin.QueryRow(ctx(t), `SELECT payload ->> 'observed' FROM record_event WHERE event_id = $1`, res.EventID).Scan(&observed); err != nil || observed != "DID_NOT_HAPPEN" {
		t.Errorf("the attestation is %q (%v)", observed, err)
	}
	if _, err := w.decide(tenantA, opOne, "one", req(held.Recheck, v)); !errors.Is(err, held.ErrDecided) {
		t.Errorf("a re-check after the outcome is recorded: %v", err)
	}
	var verdicts int
	if err := w.admin.QueryRow(ctx(t), `SELECT count(*) FROM outcome_verdict`).Scan(&verdicts); err != nil || verdicts != 0 {
		t.Errorf("a recorded outcome made a verdict: %d (%v)", verdicts, err) // INV-04: only the Outcome power issues a verdict
	}
}

func TestADecisionIsOnceOnlyEvenUnderConcurrentSubmits(t *testing.T) { // double submit: one wins
	w := newWorld(t)
	v := w.hold(tenantA, "one", held.NotSent, nil)
	var wg sync.WaitGroup
	errs := make([]error, 8)
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			kind := held.Override
			if i%2 == 1 {
				kind = held.Refuse
			}
			_, errs[i] = w.decide(tenantA, opOne, "one", req(kind, v))
		}()
	}
	wg.Wait()
	ok := 0
	for _, err := range errs {
		switch {
		case err == nil:
			ok++
		case !errors.Is(err, held.ErrDecided):
			t.Errorf("a loser got %v, want ErrDecided", err)
		}
	}
	if ok != 1 || w.events(tenantA) != 1 || w.rows(tenantA) != 1 {
		t.Errorf("%d winners, %d events, %d rows", ok, w.events(tenantA), w.rows(tenantA))
	}
}

func TestAStaleExpiredOrOwnDecisionIsRefusedAndWritesNothing(t *testing.T) { // O4, O9: void if the state changed or the hold expired; maker-checker
	w := newWorld(t)
	v := w.hold(tenantA, "one", held.NotSent, nil)
	stale := req(held.Override, "h"+strings.Repeat("a", 64))
	if _, err := w.decide(tenantA, opOne, "one", stale); !errors.Is(err, held.ErrStale) {
		t.Errorf("stale: %v", err)
	}
	if _, err := w.decide(tenantA, "operator:usr_requester", "one", req(held.Override, v)); !errors.Is(err, held.ErrMakerChecker) {
		t.Errorf("the requester: %v", err)
	}
	w.clk.Advance(24*time.Hour + time.Second)
	if _, err := w.decide(tenantA, opOne, "one", req(held.Override, v)); !errors.Is(err, held.ErrExpired) {
		t.Errorf("expired: %v", err)
	}
	if w.events(tenantA) != 0 || w.rows(tenantA) != 0 {
		t.Error("a refused decision wrote something")
	}
}

func TestAnOverrideNeedsTheHoldToOfferItAndARefusalIsAlwaysOpen(t *testing.T) { // O9: a prohibition
	w := newWorld(t)
	v := w.hold(tenantA, "one", held.NotSent, func(h *held.Hold) { h.OverrideDisabledReason = "This action is prohibited by policy." })
	if _, err := w.decide(tenantA, opOne, "one", req(held.Override, v)); !errors.Is(err, held.ErrOverrideNotOffered) {
		t.Errorf("override of a prohibition: %v", err)
	}
	if _, err := w.decide(tenantA, opOne, "one", req(held.Refuse, v)); err != nil {
		t.Errorf("refusal: %v", err)
	}
}

func TestTheWordsAreHeldToTheBoundAndAnUnsetBoundOrMaskRefuses(t *testing.T) { // AGENT-13, AGENT-16
	w := newWorld(t)
	v := w.hold(tenantA, "one", held.NotSent, nil)
	for name, s := range map[string]string{"too long": strings.Repeat("a", reasonMax+1), "blank": "  ", "a control character": "bad\x07words"} {
		r := req(held.Override, v)
		r.Reason = s
		if _, err := w.decide(tenantA, opOne, "one", r); !errors.Is(err, held.ErrReason) {
			t.Errorf("%s: %v", name, err)
		}
	}
	w.store.ReasonMax = 0
	if _, err := w.decide(tenantA, opOne, "one", req(held.Override, v)); !errors.Is(err, held.ErrConfig) {
		t.Errorf("an unset bound: %v", err)
	}
	w.store.ReasonMax = reasonMax
	mask := w.store.Mask
	w.store.Mask = nil // no masker is no decision: a person's words never go to the Record unmasked (O9)
	if _, err := w.decide(tenantA, opOne, "one", req(held.Override, v)); !errors.Is(err, held.ErrConfig) {
		t.Errorf("no masker: %v", err)
	}
	w.store.Mask = func(s string) string { return s } // a masker that leaves a run of digits is refused, never stored
	r := req(held.Override, v)
	r.Reason = "Card 4111 1111 1111 1111 was checked"
	if _, err := w.decide(tenantA, opOne, "one", r); !errors.Is(err, held.ErrReason) {
		t.Errorf("a masker that left the digits: %v", err)
	}
	w.store.Mask = mask
	if w.events(tenantA) != 0 {
		t.Error("a refused decision wrote an event")
	}
}

func TestAnotherTenantsOperatorFindsNoHold(t *testing.T) { // INV-12, REQ-SEC-004
	w := newWorld(t)
	v := w.hold(tenantA, "one", held.NotSent, nil)
	if _, err := w.decide(tenantB, opOne, "one", req(held.Override, v)); !errors.Is(err, decidestore.ErrNotFound) {
		t.Errorf("tenant B's operator: %v", err)
	}
	if _, err := w.decide(tenantA, opOne, "none", req(held.Override, v)); !errors.Is(err, decidestore.ErrNotFound) {
		t.Errorf("an action with no hold: %v", err)
	}
}

func TestTheRecordComesFirst(t *testing.T) { // EC-E16: if the append fails nothing is stored and nothing is decided
	w := newWorld(t)
	v := w.hold(tenantA, "one", held.NotSent, nil)
	w.ids.fail = true
	if _, err := w.decide(tenantA, opOne, "one", req(held.Override, v)); err == nil {
		t.Fatal("a decision was taken with the Record refusing")
	}
	w.ids.fail = false
	if w.rows(tenantA) != 0 || w.events(tenantA) != 0 {
		t.Error("something was stored")
	}
	if _, err := w.decide(tenantA, opOne, "one", req(held.Override, v)); err != nil {
		t.Errorf("the decision after the Record is back: %v", err)
	}
}

// The database holds the rules too, whatever the store does: an event that says an override of an unknown result, or one with another hash than the stored words, is not stored as a decision.
func TestTheDatabaseRefusesWhatTheStoreWouldNotWrite(t *testing.T) {
	w := newWorld(t)
	v := w.hold(tenantA, "one", held.SentResultUnknown, nil)
	app := w.store.Appender
	sum := sha256.Sum256([]byte(words))
	var evidence string
	if err := w.admin.QueryRow(ctx(t), `SELECT held_evidence_hash(hold_reason, evidence) FROM held_action WHERE hold_ref = 'hld_one'`).Scan(&evidence); err != nil {
		t.Fatal(err)
	}
	forge := func(decision, hash string) error {
		return w.tx(w.adm[tenantA], func(tx pgx.Tx) error {
			ev, err := app.Append(ctx(t), tx, chain.Event{TenantID: tenantA, CorrelationID: "corr_one", WrittenBy: "admin", Actor: opOne, EventType: "HOLD_DECISION_RECORDED", SchemaVersion: "4.19", ObjectRef: "hld_one",
				Payload: map[string]any{"hold_ref": "hld_one", "hold_version": v, "decision": decision, "reason_hash": hash, "reason_masked": words, "evidence_hash": evidence, "policy_version": "synth_policy@1.0"}})
			if err != nil {
				return err
			}
			_, err = tx.Exec(ctx(t), `SELECT held_decide_apply_t($1, $2, NULL)`, ev.EventID, words)
			return err
		})
	}
	if err := forge("OVERRIDE", "sha256:"+hex.EncodeToString(sum[:])); err == nil {
		t.Error("the database stored an override of an unknown result")
	}
	if err := forge("RECORD_OUTCOME", "sha256:"+hex.EncodeToString(sum[:])); err == nil {
		t.Error("the database stored a recorded outcome with no attestation")
	}
	if err := forge("RECHECK", "sha256:"+strings.Repeat("00", 32)); err == nil {
		t.Error("the database stored a decision whose words are not the ones the event carries")
	}
	if w.rows(tenantA) != 0 {
		t.Errorf("%d rows after three forgeries", w.rows(tenantA))
	}
}

// Every rule of O9 is also the database's own, so a writer that skips the store (a bug, a second writer) cannot store what the store would refuse: each case below appends a perfectly formed event for
// the decision and asks the database to store it.
func TestTheDatabaseHoldsEveryRuleItselfWhateverTheWriter(t *testing.T) {
	w := newWorld(t)
	app := w.store.Appender
	type forged struct {
		suffix, operator, decision, words, hashOf string
		at                                        time.Duration
	}
	forge := func(f forged) error {
		var v, evidence string
		if err := w.admin.QueryRow(ctx(t), `SELECT version, held_evidence_hash(hold_reason, evidence) FROM held_action WHERE hold_ref = $1`, "hld_"+f.suffix).Scan(&v, &evidence); err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256([]byte(f.hashOf))
		w.clk.Advance(f.at) // time only moves forward: the case that needs a later time is the last
		return w.tx(w.adm[tenantA], func(tx pgx.Tx) error {
			ev, err := app.Append(ctx(t), tx, chain.Event{TenantID: tenantA, CorrelationID: "corr_" + f.suffix, WrittenBy: "admin", Actor: f.operator, EventType: "HOLD_DECISION_RECORDED", SchemaVersion: "4.19", ObjectRef: "hld_" + f.suffix,
				Payload: map[string]any{"hold_ref": "hld_" + f.suffix, "hold_version": v, "decision": f.decision, "reason_hash": "sha256:" + hex.EncodeToString(sum[:]), "reason_masked": f.hashOf, "evidence_hash": evidence, "policy_version": "synth_policy@1.0"}})
			if err != nil {
				return err
			}
			_, err = tx.Exec(ctx(t), `SELECT held_decide_apply_t($1, $2, NULL)`, ev.EventID, f.words)
			return err
		})
	}
	w.hold(tenantA, "one", held.NotSent, nil)
	w.hold(tenantA, "two", held.NotSent, func(h *held.Hold) { h.OverrideDisabledReason = "This action is prohibited by policy." })
	for name, f := range map[string]forged{
		"words that are not the ones the event carries": {"one", opOne, "REFUSE", words, "Other words entirely.", 0},
		"the person who asked for it":                   {"one", "operator:usr_requester", "REFUSE", words, words, 0},
		"an override the hold does not offer":           {"two", opOne, "OVERRIDE", words, words, 0},
	} {
		if err := forge(f); err == nil {
			t.Errorf("%s: the database stored it", name)
		}
	}
	if w.rows(tenantA) != 0 {
		t.Fatalf("%d rows after the forgeries", w.rows(tenantA))
	}
	if err := forge(forged{"one", opOne, "REFUSE", words, words, 0}); err != nil {
		t.Fatalf("a well-formed decision: %v", err)
	}
	if err := forge(forged{"one", opOne, "OVERRIDE", words, words, 0}); err == nil {
		t.Error("a second decision on one hold was stored: the database holds the once")
	}
	if w.rows(tenantA) != 1 {
		t.Errorf("%d rows", w.rows(tenantA))
	}
	w.hold(tenantA, "three", held.NotSent, nil)
	if err := forge(forged{"three", opOne, "REFUSE", words, words, 24*time.Hour + time.Second}); err == nil {
		t.Error("after the expiry: the database stored it")
	}
}

// UI-08 (O4, O9; INV-03, INV-07, INV-17; AGENT-08): the once-only release of an overridden hold to a fresh decision of Trust. The row is Trust's, written with its fresh decision, and only for an override of that
// hold: it names the override's event and the NEW decision, never the one that was held. A hold is released once. Nothing here issues a grant or dispatches: that is Trust's own path.
func TestAnOverriddenHoldIsReleasedOnceToANewDecisionOfTrust(t *testing.T) {
	w := newWorld(t)
	v := w.hold(tenantA, "one", held.NotSent, nil)
	release := func(tenant, hold, event, fresh string) error {
		return w.tx(w.trustRW[tenant], func(tx pgx.Tx) error {
			return (&heldstore.Store{}).Release(ctx(t), tx, tenant, hold, event, fresh, w.clk.Now())
		})
	}
	if err := release(tenantA, "hld_one", "evt_none", "dec_two"); !errors.Is(err, heldstore.ErrNotReleasable) {
		t.Errorf("a release with no override: %v", err)
	}
	res, err := w.decide(tenantA, opOne, "one", req(held.Override, v))
	if err != nil {
		t.Fatal(err)
	}
	var rec held.OverrideRecord
	var found bool
	if err := w.tx(w.trustRW[tenantA], func(tx pgx.Tx) (err error) {
		rec, found, err = (&heldstore.Store{}).OverrideOf(ctx(t), tx, tenantA, "hld_one")
		return err
	}); err != nil || !found || rec.EventID != res.EventID || rec.DecidedBy != opOne || rec.Version != v || rec.HoldRef != "hld_one" {
		t.Fatalf("Trust reads the override as %+v %v %v", rec, found, err)
	}
	if err := release(tenantB, "hld_one", res.EventID, "dec_two"); !errors.Is(err, heldstore.ErrNotReleasable) {
		t.Errorf("tenant B's Trust login: %v", err)
	}
	if err := release(tenantA, "hld_one", res.EventID, "dec_one"); !errors.Is(err, heldstore.ErrNotReleasable) {
		t.Errorf("the held decision stood for the fresh one: %v", err)
	}
	if err := release(tenantA, "hld_one", "evt_forged", "dec_two"); !errors.Is(err, heldstore.ErrNotReleasable) {
		t.Errorf("an event that is not the override's: %v", err)
	}
	if err := release(tenantA, "hld_one", res.EventID, "dec_two"); err != nil {
		t.Fatalf("the release: %v", err)
	}
	if err := release(tenantA, "hld_one", res.EventID, "dec_three"); !errors.Is(err, heldstore.ErrReleased) {
		t.Errorf("a second release of one override: %v", err)
	}
	var n int
	if err := w.admin.QueryRow(ctx(t), `SELECT count(*) FROM decision_grant`).Scan(&n); err != nil || n != 0 {
		t.Errorf("a release issued %d grants: only Trust's own decision does (INV-03)", n)
	}
}

func TestOnlyAnOverrideIsReleasedNeverARefusalAnOutcomeOrAnUnknownResult(t *testing.T) { // INV-07, INV-04
	w := newWorld(t)
	v := w.hold(tenantA, "one", held.NotSent, nil)
	u := w.hold(tenantA, "two", held.SentResultUnknown, nil)
	refused, err := w.decide(tenantA, opOne, "one", req(held.Refuse, v))
	if err != nil {
		t.Fatal(err)
	}
	outcome, err := w.decide(tenantA, opOne, "two", req(held.RecordOutcome, u))
	if err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string][2]string{"a refusal": {"hld_one", refused.EventID}, "a recorded outcome": {"hld_two", outcome.EventID}} {
		err := w.tx(w.trustRW[tenantA], func(tx pgx.Tx) error {
			return (&heldstore.Store{}).Release(ctx(t), tx, tenantA, c[0], c[1], "dec_fresh", w.clk.Now())
		})
		if !errors.Is(err, heldstore.ErrNotReleasable) {
			t.Errorf("%s released the hold: %v", name, err)
		}
	}
}
