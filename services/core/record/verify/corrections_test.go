package verify_test

// REC-07 / REQ-AUD-007 (A2241, approved as A2243; INV-11, INV-21): the correction anchor. A correction that verifies (its form, its Record key and its signature) voids the one wrong anchor it names,
// by key and version id, and nothing else; one that does not verify changes nothing. The tenant stays halted (the kill switch is cleared by its own audited action, never by a correction). Every
// event, tenant, key and anchor is SYNTHETIC; the Record key is the SYNTHETIC core-record key of this test world.

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/signing"
	"github.com/Noemai-org/noema/services/core/internal/recordsig"
	"github.com/Noemai-org/noema/services/core/record/anchor"
	"github.com/Noemai-org/noema/services/core/record/verify"
)

// wrongAnchor stores an anchor of the tenant that names a head the chain does not hold (a mismatch) and returns where it is.
func (w *world) wrongAnchor(t *testing.T, store *memStore, tenant string, seq int64, hashChar string) (key, version string) {
	t.Helper()
	d := anchor.Document{Version: anchor.DocumentVersion, TenantID: tenant, Seq: seq, HeadHash: "sha256:" + strings.Repeat(hashChar, 64), Kind: anchor.KindScheduled, AnchoredAt: "2026-11-03T01:00:00Z"}
	canon, err := d.Canonical()
	if err != nil {
		t.Fatal(err)
	}
	rc, err := store.Put(ctx(t), d.Key(), canon)
	if err != nil {
		t.Fatal(err)
	}
	return d.Key(), rc.VersionID
}

// correction builds a correction that names (wrongKey, wrongVersion), signs it as the identity signs (the Record key by default), lets mutate change it after signing, and stores it.
type corrOpt func(c *anchor.Correction)

func (w *world) correction(t *testing.T, store *memStore, tenant, wrongKey, wrongVersion string, afterSigning corrOpt) anchor.Correction {
	t.Helper()
	return w.correctionAs(t, store, tenant, wrongKey, wrongVersion, "core-record", afterSigning)
}

func (w *world) correctionAs(t *testing.T, store *memStore, tenant, wrongKey, wrongVersion, identity string, afterSigning corrOpt) anchor.Correction {
	t.Helper()
	return w.correctionWith(t, store, tenant, wrongKey, wrongVersion, identity, nil, afterSigning)
}

// correctionWith lets beforeSigning change the document before it is signed (so the signature covers it, as a signer's own choice of corrected_at is) and afterSigning after.
func (w *world) correctionWith(t *testing.T, store *memStore, tenant, wrongKey, wrongVersion, identity string, beforeSigning, afterSigning corrOpt) anchor.Correction {
	t.Helper()
	c := anchor.Correction{Version: anchor.CorrectionVersion, TenantID: tenant, WrongKey: wrongKey, WrongVersionID: wrongVersion,
		Reason: "The head was written for another run by mistake.", CorrectedAt: "2026-11-03T02:00:00Z", KeyID: identity + ".ed25519.1"}
	if beforeSigning != nil {
		beforeSigning(&c)
	}
	sb, err := c.SigningBytes()
	if err != nil {
		t.Fatalf("signing bytes: %v", err)
	}
	c.KeyID, c.Sig = recordsig.SignDoc("verify", identity, string(signing.AnchorCorrectionTag), sb)
	if afterSigning != nil {
		afterSigning(&c)
	}
	canon, err := c.Canonical()
	if err != nil {
		t.Fatalf("canonical: %v", err)
	}
	if _, err := store.Put(ctx(t), c.Key(), canon); err != nil {
		t.Fatal(err)
	}
	return c
}

// recordEvidence is a fake of the port that says whether the Record holds the event of a correction. holds answers every question; err makes it fail; asked is what it was asked.
type recordEvidence struct {
	mu      sync.Mutex
	holds   bool
	err     error
	asked   []anchor.FoundCorrection
	tenants []string
}

func (e *recordEvidence) Holds(_ context.Context, tenantID string, c anchor.FoundCorrection) (bool, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.asked = append(e.asked, c)
	e.tenants = append(e.tenants, tenantID)
	return e.holds, e.err
}

func (e *recordEvidence) count() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return len(e.asked)
}

// withCorrections wires the anchors and a Record that holds the event of every correction, for the tests that are about what a correction does once the Record has it.
func (w *world) withCorrections(store *memStore) *recordEvidence {
	w.withAnchors(store)
	e := &recordEvidence{holds: true}
	w.v.Corrections = e
	w.v.PinnedCorrectionKeys = []verify.PinnedKey{genuinePin()} // a deployment pins the Record key outside the database
	return e
}

func (w *world) killSwitchOn(t *testing.T, tenant string) bool { return w.killed(t, tenant) }

// REQ-AUD-007: the wrong anchor halts the tenant; a verified correction that names it voids it, so the next run finds nothing; the kill switch stays on.
func TestAVerifiedCorrectionVoidsTheWrongAnchorAndTheTenantStaysStopped(t *testing.T) {
	w := newWorld(t, "ten_aa")
	store := &memStore{}
	w.withCorrections(store)
	w.appendN(t, "ten_aa", 3)
	w.anchorHead(t, store, "ten_aa")
	key, version := w.wrongAnchor(t, store, "ten_aa", 2, "a")
	rep, err := w.v.Run(ctx(t))
	if err != nil || rep.Results[0].Finding == nil || rep.Results[0].Finding.Kind != verify.BreakAnchorMismatch || !w.killSwitchOn(t, "ten_aa") {
		t.Fatalf("before the correction: %+v, %v (killed %v)", rep, err, w.killSwitchOn(t, "ten_aa"))
	}
	w.correction(t, store, "ten_aa", key, version, nil)
	rep, err = w.v.Run(ctx(t))
	if err != nil || !rep.Clean() {
		t.Fatalf("after the correction: %+v, %v", rep, err)
	}
	if a := rep.Results[0].Anchor; a.Outcome != verify.AnchorOK || a.Anchors != 2 || a.Findings != 0 || a.Malformed != 0 {
		t.Fatalf("anchor report %+v: the corrected anchor is read but is no finding, and the correction is no anchor", a)
	}
	if !w.killSwitchOn(t, "ten_aa") {
		t.Fatal("a correction cleared the kill switch: clearing is its own audited action")
	}
	if len(w.alert.findings) != 1 {
		t.Fatalf("alerts %v, want only the first run's", w.alert.findings)
	}
	rows := w.rows(t, "ten_aa")
	if len(rows) != 2 || rows[0].anchor != "FINDINGS" || rows[1].anchor != "OK" || rows[1].findings != 0 {
		t.Fatalf("stored rows %+v", rows)
	}
}

// INV-11: a correction that does not verify changes nothing: the wrong anchor still halts the tenant, and the forged document is itself an alerted finding (a malformed object).
func TestACorrectionThatDoesNotVerifyChangesNothingAndIsAnAlertedFinding(t *testing.T) {
	flip := func(c *anchor.Correction) {
		b := []byte(c.Sig)
		if b[0] == 'a' {
			b[0] = 'b'
		} else {
			b[0] = 'a'
		}
		c.Sig = string(b)
	}
	cases := map[string]struct {
		identity string
		after    corrOpt
	}{
		"a signature that is not the Record key's":     {"core-record", flip},
		"a signature over another reason":              {"core-record", func(c *anchor.Correction) { c.Reason = "A different reason, signed for another document." }},
		"a signature over another named version":       {"core-record", func(c *anchor.Correction) { c.WrongVersionID = c.WrongVersionID + "x" }},
		"another identity's key (core-trust)":          {"core-trust", nil},
		"a key that is not registered":                 {"core-record", func(c *anchor.Correction) { c.KeyID = "core-record.ed25519.9" }},
		"a key of another identity under the wrong id": {"core-record", func(c *anchor.Correction) { c.KeyID = "core-trust.ed25519.1" }},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t, "ten_aa")
			store := &memStore{}
			w.withCorrections(store)
			w.appendN(t, "ten_aa", 3)
			key, version := w.wrongAnchor(t, store, "ten_aa", 2, "a")
			named := version
			if strings.Contains(name, "another named version") {
				named = version // the correction is signed over this version, then stored naming another one (the mutation)
			}
			w.correctionAs(t, store, "ten_aa", key, named, c.identity, c.after)
			rep, err := w.v.Run(ctx(t))
			if err != nil {
				t.Fatal(err)
			}
			r := rep.Results[0]
			if r.Finding == nil || r.Finding.Kind != verify.BreakAnchorMismatch || !w.killSwitchOn(t, "ten_aa") || rep.Clean() {
				t.Fatalf("result %+v (killed %v): the wrong anchor must still halt the tenant", r, w.killSwitchOn(t, "ten_aa"))
			}
			if r.Anchor.Findings != 2 || r.Anchor.Malformed != 1 {
				t.Fatalf("anchor report %+v, want the mismatch and the forged correction as a malformed finding", r.Anchor)
			}
			if len(w.alert.findings) != 1 {
				t.Fatalf("alerts %v", w.alert.findings)
			}
		})
	}
}

// A correction names one anchor by key and version id: another version of the same key, another key with the same version id, and a second wrong anchor are all untouched.
func TestACorrectionVoidsExactlyTheAnchorItNames(t *testing.T) {
	w := newWorld(t, "ten_aa")
	store := &memStore{}
	w.withCorrections(store)
	w.appendN(t, "ten_aa", 4)
	k1, v1 := w.wrongAnchor(t, store, "ten_aa", 2, "a")
	k1b, v1b := w.wrongAnchor(t, store, "ten_aa", 2, "c") // the same key again: a second version, also wrong
	k2, v2 := w.wrongAnchor(t, store, "ten_aa", 3, "b")
	if k1 != k1b || v1 == v1b || k2 == k1 {
		t.Fatalf("test setup: %s %s %s %s %s", k1, v1, k1b, v1b, k2)
	}
	w.correction(t, store, "ten_aa", k1, v1, nil)
	rep, err := w.v.Run(ctx(t))
	if err != nil {
		t.Fatal(err)
	}
	if a := rep.Results[0].Anchor; a.Findings != 2 || a.Anchors != 3 {
		t.Fatalf("after correcting (k1, v1): %+v, want the other version of k1 and the anchor k2 to remain", a)
	}
	w.correction(t, store, "ten_aa", k1, v1b, nil)
	if rep, err = w.v.Run(ctx(t)); err != nil || rep.Results[0].Anchor.Findings != 1 || rep.Results[0].Finding == nil || rep.Results[0].Finding.Seq != 3 {
		t.Fatalf("after correcting (k1, v1b): %+v, %v, want only k2's mismatch at 3", rep.Results[0], err)
	}
	// the right key with another version id, and another key with the version id: no effect on k2
	w.correction(t, store, "ten_aa", k2, "not-"+v2, nil)
	w.correction(t, store, "ten_aa", "anchors/v1/ten_aa/00000000000000000009-SCHEDULED.json", v2, nil)
	if rep, err = w.v.Run(ctx(t)); err != nil || rep.Results[0].Anchor.Findings != 1 || !w.killSwitchOn(t, "ten_aa") {
		t.Fatalf("corrections that name no stored anchor: %+v, %v", rep.Results[0].Anchor, err)
	}
	w.correction(t, store, "ten_aa", k2, v2, nil)
	if rep, err = w.v.Run(ctx(t)); err != nil || !rep.Clean() {
		t.Fatalf("after correcting k2: %+v, %v", rep, err)
	}
}

// A2240 with A2241: a malformed object cannot be removed from a write-once store, so a correction may name it too (by key and version id, there is nothing else to name); this is what lets a
// tenant that holds one become CURRENT again.
func TestACorrectionMayNameAMalformedObjectAndThenTheTenantHasNoFinding(t *testing.T) {
	w := newWorld(t, "ten_aa")
	store := &memStore{}
	w.withCorrections(store)
	w.appendN(t, "ten_aa", 2)
	w.anchorHead(t, store, "ten_aa")
	junkKey := anchor.TenantPrefix("ten_aa") + "00000000000000000009-SCHEDULED.json"
	rc, err := store.Put(ctx(t), junkKey, []byte("not an anchor"))
	if err != nil {
		t.Fatal(err)
	}
	rep, err := w.v.Run(ctx(t))
	if err != nil || rep.Results[0].Anchor.Malformed != 1 || w.killSwitchOn(t, "ten_aa") {
		t.Fatalf("before: %+v, %v", rep.Results[0], err)
	}
	w.correction(t, store, "ten_aa", junkKey, rc.VersionID, nil)
	rep, err = w.v.Run(ctx(t))
	if err != nil || !rep.Clean() || rep.Results[0].Anchor.Findings != 0 || rep.Results[0].Anchor.Outcome != verify.AnchorOK {
		t.Fatalf("after: %+v, %v", rep.Results[0], err)
	}
}

// INV-11: a correction of one anchor does not hide a truncation shown by another.
func TestACorrectionDoesNotHideATruncationOfAnotherAnchor(t *testing.T) {
	w := newWorld(t, "ten_aa")
	store := &memStore{}
	w.withCorrections(store)
	w.appendN(t, "ten_aa", 4)
	w.anchorHead(t, store, "ten_aa") // the true anchor at 4
	key, version := w.wrongAnchor(t, store, "ten_aa", 2, "a")
	w.correction(t, store, "ten_aa", key, version, nil)
	w.tamper(t, `DELETE FROM record_event WHERE tenant_id = 'ten_aa' AND seq > 2;
		UPDATE record_chain_head SET seq = 2, hash = (SELECT hash FROM record_event WHERE tenant_id = 'ten_aa' AND seq = 2) WHERE tenant_id = 'ten_aa'`)
	rep, err := w.v.Run(ctx(t))
	if err != nil {
		t.Fatal(err)
	}
	if r := rep.Results[0]; r.Finding == nil || r.Finding.Kind != verify.BreakAnchorTruncated || !w.killSwitchOn(t, "ten_aa") {
		t.Fatalf("result %+v: the truncation must still stop the tenant", r)
	}
}

// REQ-SEC-004, INV-12: a correction is read under its own tenant's prefix only. A correction stored under another tenant's prefix, or naming another tenant's anchor, voids nothing, and the
// other tenant is unaffected.
func TestACorrectionNeverReachesAnotherTenant(t *testing.T) {
	w := newWorld(t, "ten_aa", "ten_bb")
	store := &memStore{}
	w.withCorrections(store)
	w.appendN(t, "ten_aa", 3)
	w.appendN(t, "ten_bb", 3)
	keyB, versionB := w.wrongAnchor(t, store, "ten_bb", 2, "a")
	// ten_aa's own (valid) correction document, naming ten_bb's anchor: refused as a document (the key is not under its tenant's prefix)
	c := anchor.Correction{Version: anchor.CorrectionVersion, TenantID: "ten_aa", WrongKey: keyB, WrongVersionID: versionB, Reason: "x", CorrectedAt: "2026-11-03T02:00:00Z", KeyID: "core-record.ed25519.1"}
	if err := c.Validate(); err == nil {
		t.Fatal("a correction of another tenant's anchor is a valid document")
	}
	// a correction that is ten_bb's, stored under ten_aa's prefix: ten_aa sees a malformed object, ten_bb does not see it at all
	cb := w.correction(t, store, "ten_bb", keyB, versionB, nil)
	rep, err := w.v.Run(ctx(t))
	if err != nil {
		t.Fatal(err)
	}
	_ = cb
	for _, r := range rep.Results {
		if r.TenantID == "ten_bb" && (r.Anchor.Findings != 0 || r.Status != verify.StatusOK) {
			t.Fatalf("ten_bb: %+v: its own verified correction must void its wrong anchor", r)
		}
		if r.TenantID == "ten_aa" && (r.Anchor.Findings != 0 || r.Status != verify.StatusOK) {
			t.Fatalf("ten_aa is affected by ten_bb's correction: %+v", r)
		}
	}
	// now the same document written under ten_aa's prefix by a hostile writer: malformed for ten_aa, no effect on ten_bb's findings
	canon, _ := cb.Canonical()
	if _, err := store.Put(ctx(t), anchor.TenantPrefix("ten_aa")+"correction-"+strings.Repeat("3", 32)+".json", canon); err != nil {
		t.Fatal(err)
	}
	rep, err = w.v.Run(ctx(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rep.Results {
		if r.TenantID == "ten_aa" && (r.Anchor.Malformed != 1 || r.Anchor.Findings != 1) {
			t.Fatalf("ten_aa: %+v, want the misplaced correction as one malformed object", r.Anchor)
		}
	}
}

// DEC-2026-11-01 D5: a correction signed under a key that was revoked at or before the correction does not verify (the rule that makes an event UNTRUSTED_KEY); one signed before the key was
// found compromised still does.
func TestACorrectionSignedUnderARevokedKeyOnlyVerifiesFromBeforeItWasCompromised(t *testing.T) {
	for name, c := range map[string]struct {
		compromisedSince string
		voids            bool
	}{
		"the key was compromised before the correction":                    {"2026-11-03 01:00:00+00", false},
		"the key was compromised at the instant of the correction":         {"2026-11-03 02:00:00+00", false},
		"the key was found compromised only after the correction was made": {"2026-11-03 03:00:00+00", true},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t, "ten_aa")
			store := &memStore{}
			w.withCorrections(store)
			w.appendN(t, "ten_aa", 3)
			key, version := w.wrongAnchor(t, store, "ten_aa", 2, "a")
			w.correction(t, store, "ten_aa", key, version, nil) // corrected_at 2026-11-03T02:00:00Z
			if _, err := w.admin.Exec(ctx(t), `SELECT key_revoke('core-record.ed25519.1', $1::timestamptz)`, c.compromisedSince); err != nil {
				t.Fatal(err)
			}
			rep, err := w.v.Run(ctx(t))
			if err != nil {
				t.Fatal(err)
			}
			if got := rep.Results[0].Anchor.Findings == 0; got != c.voids {
				t.Fatalf("anchor report %+v: voided %v, want %v", rep.Results[0].Anchor, got, c.voids)
			}
		})
	}
}

// Codex on #1882 (key-revocation effective time): the rule keys on REVOKED with compromised_since alone, read against the verifier's own clock. A routine retirement of the Record key (status RETIRED, no
// compromise) never un-voids an old correction: it is the ordinary end of a key's service, and a halt must not come back because a key was rotated. Only a key found compromised at or before the read
// does (the test above), which is the safe direction: a correction signed by a compromised key must not void a halt, at the cost of the halt returning (availability) until a new correction under a good key.
func TestARoutinelyRetiredKeyStillVerifiesAnOldCorrection(t *testing.T) {
	w := newWorld(t, "ten_aa")
	store := &memStore{}
	w.withCorrections(store)
	w.appendN(t, "ten_aa", 3)
	key, version := w.wrongAnchor(t, store, "ten_aa", 2, "a")
	w.correction(t, store, "ten_aa", key, version, nil)
	if _, err := w.admin.Exec(ctx(t), `SELECT key_retire('core-record.ed25519.1')`); err != nil {
		t.Fatal(err)
	}
	rep, err := w.v.Run(ctx(t))
	if err != nil {
		t.Fatal(err)
	}
	if rep.Results[0].Anchor.Findings != 0 {
		t.Fatalf("a routinely retired key un-voided a correction: %+v", rep.Results[0].Anchor)
	}
}

// REQ-AUD-007, PERD 32.4 (the Record comes first), INV-11: a correction is honoured only when the Record holds its event. A correction that is signed and well formed but has no Record evidence
// (no port wired, the port says no, or the port cannot answer) changes nothing: the wrong anchor still halts the tenant, and a port that cannot answer is an error, never a pass.
func TestASignedCorrectionTheRecordDoesNotHoldChangesNothing(t *testing.T) {
	cases := map[string]struct {
		wire    func(w *world) *recordEvidence
		wantErr bool
	}{
		"no evidence port is wired (the default)": {func(w *world) *recordEvidence { return nil }, false},
		"the Record does not hold the event":      {func(w *world) *recordEvidence { e := &recordEvidence{holds: false}; w.v.Corrections = e; return e }, false},
		"the Record cannot be read": {func(w *world) *recordEvidence {
			e := &recordEvidence{err: errors.New("record: unavailable")}
			w.v.Corrections = e
			return e
		}, true},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t, "ten_aa")
			store := &memStore{}
			w.withAnchors(store)
			w.v.PinnedCorrectionKeys = []verify.PinnedKey{genuinePin()} // the pin is not what these cases are about: only the evidence port is
			ev := c.wire(w)
			w.appendN(t, "ten_aa", 3)
			key, version := w.wrongAnchor(t, store, "ten_aa", 2, "a")
			w.correction(t, store, "ten_aa", key, version, nil) // a valid signature by the Record key
			rep, err := w.v.Run(ctx(t))
			if (err != nil) != c.wantErr {
				t.Fatalf("Run error %v, want an error: %v", err, c.wantErr)
			}
			r := rep.Results[0]
			if c.wantErr {
				if !strings.Contains(err.Error(), "unavailable") || r.Status != verify.StatusError || r.Anchor.Outcome != verify.AnchorError || rep.Clean() {
					t.Fatalf("result %+v: an evidence port that cannot answer must be an error, never a pass", r)
				}
				return
			}
			if r.Finding == nil || r.Finding.Kind != verify.BreakAnchorMismatch || !w.killSwitchOn(t, "ten_aa") || rep.Clean() || r.Anchor.Findings != 1 {
				t.Fatalf("result %+v (killed %v): a correction the Record does not hold voided nothing it may", r, w.killSwitchOn(t, "ten_aa"))
			}
			if ev != nil && ev.count() != 1 {
				t.Fatalf("the evidence port was asked %d times, want once for the one correction", ev.count())
			}
		})
	}
}

// The port is asked about the correction the verifier read, for the tenant under verification (INV-12): the document, its key and its version.
func TestTheRecordIsAskedAboutTheCorrectionOfTheTenantUnderVerification(t *testing.T) {
	w := newWorld(t, "ten_aa")
	store := &memStore{}
	ev := w.withCorrections(store)
	w.appendN(t, "ten_aa", 3)
	key, version := w.wrongAnchor(t, store, "ten_aa", 2, "a")
	c := w.correction(t, store, "ten_aa", key, version, nil)
	if rep, err := w.v.Run(ctx(t)); err != nil || !rep.Clean() {
		t.Fatalf("%+v, %v", rep, err)
	}
	if len(ev.asked) != 1 || ev.tenants[0] != "ten_aa" || ev.asked[0].Doc != c || ev.asked[0].Key != c.Key() || ev.asked[0].VersionID == "" {
		t.Fatalf("asked %+v for %v", ev.asked, ev.tenants)
	}
}

// A correction that does not verify is never put to the Record: the forged document is a malformed finding and the port is not asked, so a forgery cannot reach Record evidence.
func TestACorrectionThatDoesNotVerifyIsNotPutToTheRecord(t *testing.T) {
	w := newWorld(t, "ten_aa")
	store := &memStore{}
	ev := w.withCorrections(store)
	w.appendN(t, "ten_aa", 3)
	key, version := w.wrongAnchor(t, store, "ten_aa", 2, "a")
	w.correctionAs(t, store, "ten_aa", key, version, "core-trust", nil)
	if _, err := w.v.Run(ctx(t)); err != nil {
		t.Fatal(err)
	}
	if ev.count() != 0 {
		t.Fatalf("the Record was asked about a correction that does not verify (%d times)", ev.count())
	}
}

// DEC-2026-11-01 D5, INV-11: the revoked-key rule is judged against the time the verifier reads the correction, never against a time inside the signed document, which the signer writes. A
// revoked, compromised key can sign a correction that says it was made before the compromise; it must not verify.
func TestARevokedKeyCannotBackdateACorrection(t *testing.T) {
	for name, c := range map[string]struct {
		compromisedSince string
		correctedAt      string
		voids            bool
	}{
		"dated before the compromise, read after it":            {"2026-11-03 01:00:00+00", "2026-11-03T00:30:00Z", false},
		"dated long before the compromise, read after it":       {"2026-11-03 01:00:00+00", "2020-01-01T00:00:00Z", false},
		"dated after the compromise, read after it":             {"2026-11-03 01:00:00+00", "2026-11-03T01:30:00Z", false},
		"compromised only after the verifier reads it":          {"2026-11-03 03:00:00+00", "2026-11-03T02:00:00Z", true},
		"compromised only after it is read, whatever it states": {"2026-11-03 03:00:00+00", "2026-11-03T09:00:00Z", true},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t, "ten_aa")
			store := &memStore{}
			w.withCorrections(store)
			w.appendN(t, "ten_aa", 3)
			key, version := w.wrongAnchor(t, store, "ten_aa", 2, "a")
			w.correctionWith(t, store, "ten_aa", key, version, "core-record", func(d *anchor.Correction) { d.CorrectedAt = c.correctedAt }, nil)
			if _, err := w.admin.Exec(ctx(t), `SELECT key_revoke('core-record.ed25519.1', $1::timestamptz)`, c.compromisedSince); err != nil {
				t.Fatal(err)
			}
			rep, err := w.v.Run(ctx(t)) // the verifier's clock reads 2026-11-03T02:00:00Z
			if err != nil {
				t.Fatal(err)
			}
			if got := rep.Results[0].Anchor.Findings == 0; got != c.voids {
				t.Fatalf("anchor report %+v: voided %v, want %v", rep.Results[0].Anchor, got, c.voids)
			}
		})
	}
}
