package verify_test

// REC-07 / REQ-AUD-007 (A2301 to A2306 ruling; PERD 32.4; INV-11, INV-12): the production CorrectionEvidence reads the Record, as the read-only verification login, for the event that records a
// correction: SECURITY_EVENT of the tenant, kind ANCHOR_CORRECTED, object_ref "cor_" and the 32 hex characters of the correction's key. It answers false when there is none and an error when the
// Record cannot be read; a nil port still honours no correction. Every event, tenant and key is SYNTHETIC. The expected reference is computed here from the key's own rule, not by the code under test.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/record/anchor"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/record/verify"
)

// refOf is the object reference the writer gives a correction's event, derived independently of the production code.
func refOf(c anchor.Correction) string {
	sum := sha256.Sum256([]byte(c.WrongKey + "\x00" + c.WrongVersionID))
	return "cor_" + hex.EncodeToString(sum[:16])
}

func foundOf(c anchor.Correction) anchor.FoundCorrection {
	return anchor.FoundCorrection{Doc: c, Key: c.Key(), VersionID: "cv1"}
}

func corr(tenant, wrongKey, version string) anchor.Correction {
	return anchor.Correction{Version: anchor.CorrectionVersion, TenantID: tenant, WrongKey: wrongKey, WrongVersionID: version, Reason: "SYNTHETIC reason", CorrectedAt: "2026-11-03T02:00:00Z", KeyID: "core-record.ed25519.1"}
}

// recordCorrection appends the event of a correction to the tenant's chain as the corrector's emitter writes it (the admin emitter, an operator actor, "admin:<principal>": record/anchorcorrect
// RecordWriter), under the object reference, or whatever the case overrides.
func (w *world) recordCorrection(t *testing.T, tenant, objectRef, eventType, kind string) {
	t.Helper()
	w.recordEventAs(t, tenant, "admin", "admin:op_synth", objectRef, eventType, kind)
}

// emitterPools holds the emitters' logins each world has made, so a case that writes two events as one emitter makes one login.
var emitterPools = map[*world]map[string]*pgxpool.Pool{}

// recordEventAs appends one event with the emitter and actor the case names, through that emitter's own login (the database lets an emitter's login write that emitter and no other), so a hostile
// event of the right kind and reference but from another emitter or with another actor can be put on the Record.
func (w *world) recordEventAs(t *testing.T, tenant, emitter, actor, objectRef, eventType, kind string) {
	t.Helper()
	pool := w.pools[tenant]
	if emitter != "core-execution" {
		key := tenant + "/" + emitter
		if emitterPools[w] == nil {
			emitterPools[w] = map[string]*pgxpool.Pool{}
		}
		if emitterPools[w][key] == nil { // one login for each tenant and emitter in a database: a second would collide
			emitterPools[w][key] = testpg.EmitterLogin(t, w.admin, w.admin.Config().ConnString(), tenant, emitter)
		}
		pool = emitterPools[w][key]
	}
	tx, err := pool.Begin(ctx(t))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.app.Append(ctx(t), tx, chain.Event{TenantID: tenant, CorrelationID: "corr_abc123", WrittenBy: emitter, Actor: actor, EventType: eventType, Kind: kind, ObjectRef: objectRef}); err != nil {
		_ = tx.Rollback(ctx(t))
		t.Fatalf("append: %v", err)
	}
	if err := tx.Commit(ctx(t)); err != nil {
		t.Fatal(err)
	}
}

func (w *world) holds(t *testing.T, tenant string, fc anchor.FoundCorrection) bool {
	t.Helper()
	ok, err := verify.RecordEvidence{DB: w.ver}.Holds(ctx(t), tenant, fc)
	if err != nil {
		t.Fatalf("Holds: %v", err)
	}
	return ok
}

const evVersion = "3sL4kTh-Abcd.EfGh"

func evKey(tenant, seq string) string { return anchor.TenantPrefix(tenant) + seq + "-SCHEDULED.json" }

// The event is in the Record: true.
func TestTheEvidenceHoldsWhenTheRecordHoldsTheCorrectionsEvent(t *testing.T) {
	w := newWorld(t, "ten_aa")
	c := corr("ten_aa", evKey("ten_aa", "00000000000000000002"), evVersion)
	w.recordCorrection(t, "ten_aa", refOf(c), "SECURITY_EVENT", "ANCHOR_CORRECTED")
	if !w.holds(t, "ten_aa", foundOf(c)) {
		t.Fatal("the Record holds the event of the correction; Holds says it does not")
	}
}

// No event: false (and no error).
func TestTheEvidenceDoesNotHoldWhenTheRecordHasNoSuchEvent(t *testing.T) {
	w := newWorld(t, "ten_aa")
	w.appendN(t, "ten_aa", 2)
	c := corr("ten_aa", evKey("ten_aa", "00000000000000000002"), evVersion)
	if w.holds(t, "ten_aa", foundOf(c)) {
		t.Fatal("Holds says true with no event")
	}
}

// INV-12: another tenant's event never counts, even under the very same reference.
func TestAnotherTenantsEventIsNotEvidence(t *testing.T) {
	w := newWorld(t, "ten_aa", "ten_bb")
	c := corr("ten_aa", evKey("ten_aa", "00000000000000000002"), evVersion)
	w.recordCorrection(t, "ten_bb", refOf(c), "SECURITY_EVENT", "ANCHOR_CORRECTED")
	if w.holds(t, "ten_aa", foundOf(c)) {
		t.Fatal("another tenant's event was taken as this tenant's evidence")
	}
	if !w.holds(t, "ten_bb", anchor.FoundCorrection{Doc: c, Key: anchor.TenantPrefix("ten_bb") + "correction-" + strings.TrimPrefix(refOf(c), "cor_") + ".json"}) {
		t.Fatal("control: the same event is evidence for the tenant that holds it")
	}
}

// An event for another correction (another wrong version, another wrong key) is not evidence for this one.
func TestAnEventOfAnotherCorrectionIsNotEvidence(t *testing.T) {
	w := newWorld(t, "ten_aa")
	other := corr("ten_aa", evKey("ten_aa", "00000000000000000002"), evVersion)
	w.recordCorrection(t, "ten_aa", refOf(other), "SECURITY_EVENT", "ANCHOR_CORRECTED")
	for name, c := range map[string]anchor.Correction{
		"another version": corr("ten_aa", other.WrongKey, evVersion+"-2"),
		"another key":     corr("ten_aa", evKey("ten_aa", "00000000000000000003"), evVersion),
	} {
		if w.holds(t, "ten_aa", foundOf(c)) {
			t.Fatalf("%s: the event of a different correction was taken as evidence", name)
		}
	}
}

// Only the event named ANCHOR_CORRECTED counts: the same reference under another kind or another event type is not evidence.
func TestOnlyASecurityEventOfTheKindAnchorCorrectedIsEvidence(t *testing.T) {
	w := newWorld(t, "ten_aa")
	c := corr("ten_aa", evKey("ten_aa", "00000000000000000002"), evVersion)
	w.recordCorrection(t, "ten_aa", refOf(c), "SECURITY_EVENT", "CHAIN_BREAK")
	w.recordCorrection(t, "ten_aa", refOf(c), "GRANT_SPENT", "")
	if w.holds(t, "ten_aa", foundOf(c)) {
		t.Fatal("an event of another kind or type was taken as evidence")
	}
}

// A malformed reference or key is false and is never put to the database as a guess: a key that is not a correction's, another tenant's key, and events whose reference only resembles one.
func TestAMalformedKeyOrReferenceIsNotEvidence(t *testing.T) {
	w := newWorld(t, "ten_aa", "ten_bb")
	c := corr("ten_aa", evKey("ten_aa", "00000000000000000002"), evVersion)
	hexPart := strings.TrimPrefix(refOf(c), "cor_")
	w.recordCorrection(t, "ten_aa", "cor_"+strings.ToUpper(hexPart), "SECURITY_EVENT", "ANCHOR_CORRECTED") // upper case is not the reference
	w.recordCorrection(t, "ten_aa", "cor_"+hexPart[:31], "SECURITY_EVENT", "ANCHOR_CORRECTED")             // one character short
	w.recordCorrection(t, "ten_aa", refOf(c), "SECURITY_EVENT", "ANCHOR_CORRECTED")                        // the true event, for the key cases below
	good := foundOf(c)
	cases := map[string]anchor.FoundCorrection{
		"a key that is not a correction's":     {Doc: c, Key: evKey("ten_aa", "00000000000000000002"), VersionID: "cv1"},
		"an empty key":                         {Doc: c, Key: "", VersionID: "cv1"},
		"a short hash in the key":              {Doc: c, Key: anchor.TenantPrefix("ten_aa") + "correction-" + hexPart[:31] + ".json"},
		"a path in the key":                    {Doc: c, Key: anchor.TenantPrefix("ten_aa") + "x/correction-" + hexPart + ".json"},
		"another tenant's key for this tenant": {Doc: c, Key: anchor.TenantPrefix("ten_bb") + "correction-" + hexPart + ".json"},
	}
	for name, fc := range cases {
		if w.holds(t, "ten_aa", fc) {
			t.Fatalf("%s: taken as evidence", name)
		}
	}
	if !w.holds(t, "ten_aa", good) {
		t.Fatal("control: the true event is evidence")
	}
}

type unreadable struct{}

func (unreadable) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return nil, errors.New("record: unavailable")
}

// The Record cannot be read: an error, never false-as-pass and never true.
func TestWhenTheRecordCannotBeReadTheEvidenceIsAnError(t *testing.T) {
	c := corr("ten_aa", evKey("ten_aa", "00000000000000000002"), evVersion)
	ok, err := verify.RecordEvidence{DB: unreadable{}}.Holds(ctx(t), "ten_aa", foundOf(c))
	if err == nil || ok || !strings.Contains(err.Error(), "unavailable") {
		t.Fatalf("Holds = %v, %v; want an error and not true", ok, err)
	}
	if _, err := (verify.RecordEvidence{}).Holds(ctx(t), "ten_aa", foundOf(c)); err == nil {
		t.Fatal("a port with no database answered; it must be an error")
	}
}

// Through the verifier: the correction is honoured only on the Record's event. With the event the wrong anchor is void; without it the tenant stays stopped; with the Record unreadable the run is an error and nothing is honoured.
func TestTheVerifierHonoursACorrectionOnlyOnTheRecordsEvent(t *testing.T) {
	setup := func(t *testing.T, record bool, db chain.Queryer) (*world, verify.Report, error) {
		w := newWorld(t, "ten_aa")
		store := &memStore{}
		w.withAnchors(store)
		w.v.PinnedCorrectionKeys = []verify.PinnedKey{genuinePin()} // the pin is not what this test is about: the Record's event is
		w.v.Corrections = verify.RecordEvidence{DB: db}
		if db == nil {
			w.v.Corrections = verify.RecordEvidence{DB: w.ver}
		}
		w.appendN(t, "ten_aa", 3)
		key, version := w.wrongAnchor(t, store, "ten_aa", 2, "a")
		c := w.correction(t, store, "ten_aa", key, version, nil)
		if record {
			w.recordCorrection(t, "ten_aa", refOf(c), "SECURITY_EVENT", "ANCHOR_CORRECTED")
		}
		rep, err := w.v.Run(ctx(t))
		return w, rep, err
	}
	t.Run("the Record holds the event: the wrong anchor is void", func(t *testing.T) {
		_, rep, err := setup(t, true, nil)
		if err != nil || !rep.Clean() || rep.Results[0].Anchor.Findings != 0 {
			t.Fatalf("%+v, %v", rep, err)
		}
	})
	t.Run("the Record does not hold it: the tenant stays stopped", func(t *testing.T) {
		w, rep, err := setup(t, false, nil)
		if err != nil || rep.Clean() || rep.Results[0].Finding == nil || !w.killSwitchOn(t, "ten_aa") {
			t.Fatalf("%+v, %v", rep, err)
		}
	})
	t.Run("the Record cannot be read: an error and nothing honoured", func(t *testing.T) {
		_, rep, err := setup(t, true, unreadable{})
		if err == nil || rep.Clean() || rep.Results[0].Status != verify.StatusError || rep.Results[0].Anchor.Outcome != verify.AnchorError {
			t.Fatalf("%+v, %v", rep, err)
		}
	})
}

// SR and SR2 on #1882 (blocking): the schema and the chain bind the kind to no emitter, so the reader must. An event of the right kind and reference written by another emitter is not evidence: a
// hostile or mistaken writer of the Record could otherwise void a halt. Each emitter writes through its own login; the actor is its own.
func TestAnEventOfTheRightKindFromAnotherEmitterIsNotEvidence(t *testing.T) {
	for _, emitter := range []string{"core-execution", "core-edge", "core-record"} {
		t.Run(emitter, func(t *testing.T) {
			w := newWorld(t, "ten_aa")
			c := corr("ten_aa", evKey("ten_aa", "00000000000000000002"), evVersion)
			w.recordEventAs(t, "ten_aa", emitter, "admin:op_synth", refOf(c), "SECURITY_EVENT", "ANCHOR_CORRECTED")
			if w.holds(t, "ten_aa", foundOf(c)) {
				t.Fatalf("an ANCHOR_CORRECTED event written by %s was taken as evidence", emitter)
			}
		})
	}
}

// The admin emitter with an actor that is not an operator ("admin:<principal>") is not evidence either: the emitter's own bare identity, or a principal of another kind. (The chain itself refuses an empty
// principal and an actor named for another emitter at append, so those cannot be put on the Record.)
func TestAnAdminEventWithoutAnOperatorActorIsNotEvidence(t *testing.T) {
	for name, actor := range map[string]string{"the emitter's own bare identity": "admin", "a principal of another kind": "approver:ap_synth"} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t, "ten_aa")
			c := corr("ten_aa", evKey("ten_aa", "00000000000000000002"), evVersion)
			w.recordEventAs(t, "ten_aa", "admin", actor, refOf(c), "SECURITY_EVENT", "ANCHOR_CORRECTED")
			if w.holds(t, "ten_aa", foundOf(c)) {
				t.Fatalf("an ANCHOR_CORRECTED event of the admin emitter with the actor %q was taken as evidence", actor)
			}
		})
	}
}

// Record first (PERD 32.4): the correction document alone honours nothing. The reader asks the Record at the time of the question, so the answer is false until the event is on the chain and true
// from then on; an event appended later does not need the document to be stored again.
func TestACorrectionIsHonouredOnlyFromTheMomentItsEventIsOnTheRecord(t *testing.T) {
	w := newWorld(t, "ten_aa")
	c := corr("ten_aa", evKey("ten_aa", "00000000000000000002"), evVersion)
	if w.holds(t, "ten_aa", foundOf(c)) {
		t.Fatal("honoured before its event was on the Record")
	}
	w.recordCorrection(t, "ten_aa", refOf(c), "SECURITY_EVENT", "ANCHOR_CORRECTED")
	if !w.holds(t, "ten_aa", foundOf(c)) {
		t.Fatal("not honoured once its event is on the Record")
	}
}
