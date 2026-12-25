package trustpg2_test

// TRU-RELEASE-2c, A2135 (REQ-TRU-017, REQ-AUD-001, REQ-SEC-004; INV-12; PERD 32.4): the refusal of a principal whose id holds a colon at sign-in is a SECURITY_EVENT PRINCIPAL_REFUSED in the tenant's own
// chain, written by Trust (core-trust) with the emitter as its actor (no person can be named: the id cannot be an actor), the session reference as its object, and a payload of the reason and a digest of
// the id, never the id. It is appended in the store's own transaction by the real appender. SYNTHETIC.

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpg2"
	"github.com/Noemai-org/noema/services/core/platform/principalid"
)

func refusedIn(tenant string) trustpg2.PrincipalRefusedInput {
	return trustpg2.PrincipalRefusedInput{TenantID: tenant, CorrelationID: "corr_Edge01", AuthnRef: "ses_" + "0123456789abcdef" + "0123456789abcdef", Reason: "PRINCIPAL_ID_COLON", IDDigest: principalid.Digest("usr:1")}
}

func (w *reqWorld) principalRefusedEvents(t *testing.T) []recEvent {
	t.Helper()
	rows, err := w.admin.Query(reqCtx(t), `SELECT event_type, actor, coalesce(object_ref, ''), written_by, coalesce(payload::text, '') FROM record_event WHERE body->>'kind' = 'PRINCIPAL_REFUSED' ORDER BY seq`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []recEvent
	for rows.Next() {
		var e recEvent
		if err := rows.Scan(&e.eventType, &e.actor, &e.objectRef, &e.writtenBy, &e.payload); err != nil {
			t.Fatal(err)
		}
		out = append(out, e)
	}
	return out
}

func TestAPrincipalRefusalIsRecordedInTheTenantsChain(t *testing.T) {
	w := newReqWorld(t)
	store := w.realStore(t, true)
	if err := store.NotePrincipalRefused(reqCtx(t), refusedIn("ten_aa")); err != nil {
		t.Fatal(err)
	}
	got := w.principalRefusedEvents(t)
	if len(got) != 1 || got[0].eventType != "SECURITY_EVENT" || got[0].actor != "core-trust" || got[0].writtenBy != "core-trust" || got[0].objectRef != "ses_0123456789abcdef0123456789abcdef" {
		t.Fatalf("events %+v", got)
	}
	if strings.Contains(got[0].payload, "usr:1") || strings.Contains(got[0].payload, "usr") {
		t.Errorf("the payload holds the id: %s", got[0].payload)
	}
	var p map[string]any
	if err := json.Unmarshal([]byte(got[0].payload), &p); err != nil || p["reason"] != "PRINCIPAL_ID_COLON" || p["principal_id_digest"] != principalid.Digest("usr:1") || len(p) != 2 {
		t.Errorf("payload %s: %v", got[0].payload, err)
	}
}

func TestAPrincipalRefusalOfAnotherTenantIsNeverWritten(t *testing.T) { // wrong tenant: the store is tenant A's login
	w := newReqWorld(t)
	store := w.realStore(t, true)
	if err := store.NotePrincipalRefused(reqCtx(t), refusedIn("ten_bb")); err == nil {
		t.Fatal("tenant A's store wrote tenant B's chain")
	}
	if got := w.principalRefusedEvents(t); len(got) != 0 {
		t.Fatalf("events %+v", got)
	}
}

func TestAPrincipalRefusalWithAMalformedFormIsRefused(t *testing.T) {
	w := newReqWorld(t)
	store := w.realStore(t, true)
	for name, mut := range map[string]func(*trustpg2.PrincipalRefusedInput){
		"a reason of no set":   func(i *trustpg2.PrincipalRefusedInput) { i.Reason = "BECAUSE" },
		"a digest that is id":  func(i *trustpg2.PrincipalRefusedInput) { i.IDDigest = "usr:1" },
		"a bare hex digest":    func(i *trustpg2.PrincipalRefusedInput) { i.IDDigest = strings.TrimPrefix(i.IDDigest, "sha256:") },
		"a short digest":       func(i *trustpg2.PrincipalRefusedInput) { i.IDDigest = "abcd" },
		"an upper-case digest": func(i *trustpg2.PrincipalRefusedInput) { i.IDDigest = strings.ToUpper(i.IDDigest) },
		"no session reference": func(i *trustpg2.PrincipalRefusedInput) { i.AuthnRef = "" },
		"a bad correlation":    func(i *trustpg2.PrincipalRefusedInput) { i.CorrelationID = "x" },
	} {
		in := refusedIn("ten_aa")
		mut(&in)
		if err := store.NotePrincipalRefused(reqCtx(t), in); !errors.Is(err, trustpg2.ErrRequestForm) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if got := w.principalRefusedEvents(t); len(got) != 0 {
		t.Fatalf("events %+v", got)
	}
}

func TestAFailedAppendLeavesNothingAndTheRefusalIsAnError(t *testing.T) { // the Record first (EC-E16): no appender, no event, and an error the caller can see
	w := newReqWorld(t)
	store := w.a
	store.Events = trustpg2.RecordEvents{}
	if err := store.NotePrincipalRefused(reqCtx(t), refusedIn("ten_aa")); !errors.Is(err, trustpg2.ErrNoAppender) {
		t.Fatalf("%v", err)
	}
	if got := w.principalRefusedEvents(t); len(got) != 0 {
		t.Fatalf("events %+v", got)
	}
}
