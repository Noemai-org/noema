package db_test

// CON-12 slice 3, migration 0053: the approval packet stored beside its confirmation request (REQ-TRU-015, REQ-AUD-001, REQ-SEC-004; SoT 43.2a; INV-11, INV-25). These tests connect as real
// Trust logins under forced row security, against a real PostgreSQL; the signing extension (pgsodium) of the test server is the CI one, so they run in CI. All data is SYNTHETIC.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// apDoc is a minimal packet document with the members the database compares: it is the request's own bound values, as the contract's `hashes`, `eligibility`, `policy` and `action` members.
func apDoc(tenant, request string, b cfBound, expires time.Time) map[string]any {
	return map[string]any{
		"schema_version": "1.0", "tenant_id": tenant, "confirmation_request_id": request, "decision_id": "dec_9F1", "correlation_id": "corr_1",
		"action":      map[string]any{"capability_id": b.CapabilityID, "summary": "Correct a refund", "target": "refund ending 2144"},
		"eligibility": map[string]any{"reason_code": "fin.reason.x", "evidence_set_hash": b.EvidenceSetHash},
		"policy":      map[string]any{"policy_version": b.PolicyVersion},
		"hashes":      map[string]any{"intent_hash": b.IntentHash, "params_hash": b.ParamsHash, "plan_hash": b.PlanHash, "evidence_set_hash": b.EvidenceSetHash},
		"expires_at":  expires.UTC().Format("2006-01-02T15:04:05Z"),
	}
}

func apJSON(t *testing.T, doc map[string]any) (text, hash string) {
	t.Helper()
	raw, err := json.Marshal(doc) // keys sorted, no white space: the database hashes the stored text and does not canonicalise
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(raw)
	return string(raw), "sha256:" + hex.EncodeToString(sum[:])
}

const apInsert = `INSERT INTO approval_packet (tenant_id, confirmation_request_id, packet_hash, packet_json) VALUES ($1, $2, $3, $4)`

func (w *cfWorld) packet(pool *pgxpool.Pool, tenant, request, hash, text string) error {
	c, cancel := cfCtx()
	defer cancel()
	_, err := pool.Exec(c, apInsert, tenant, request, hash, text)
	return err
}

// apOpen opens a request for ten_a and returns its stored expiry, so a packet can name a deadline that is not later.
func apOpen(t *testing.T, w *cfWorld, id string) (cfBound, time.Time) {
	t.Helper()
	b := cfBinding("tgt_" + id)
	if err := w.request(t, w.trustA, "ten_a", id, "", b, "SELF", cfOpen); err != nil {
		t.Fatal(err)
	}
	var exp time.Time
	if err := w.admin.QueryRow(ctx(t), `SELECT date_trunc('second', expires_at) FROM confirmation_request WHERE tenant_id = 'ten_a' AND confirmation_request_id = $1`, id).Scan(&exp); err != nil {
		t.Fatal(err)
	}
	return b, exp
}

// REQ-TRU-015: Trust stores a packet whose hash is the SHA-256 of the stored text, for a request of its own tenant, and reads it back.
func TestATrustLoginStoresAndReadsThePacketOfItsRequest(t *testing.T) {
	w := newCfWorld(t)
	b, exp := apOpen(t, w, "cfr_a1")
	text, hash := apJSON(t, apDoc("ten_a", "cfr_a1", b, exp))
	if err := w.packet(w.trustA, "ten_a", "cfr_a1", hash, text); err != nil {
		t.Fatal(err)
	}
	var got string
	if err := w.trustA.QueryRow(ctx(t), `SELECT packet_hash FROM approval_packet WHERE confirmation_request_id = 'cfr_a1'`).Scan(&got); err != nil || got != hash {
		t.Fatalf("read back %q, %v", got, err)
	}
}

// REQ-TRU-015, INV-25: a hash that is not the SHA-256 of the stored text is refused, so the approver is never shown a packet that differs from the one hashed.
func TestAPacketWhoseHashIsNotTheHashOfItsTextIsRefused(t *testing.T) {
	w := newCfWorld(t)
	b, exp := apOpen(t, w, "cfr_a1")
	text, hash := apJSON(t, apDoc("ten_a", "cfr_a1", b, exp))
	wrong := "sha256:" + strings.Repeat("0", 64)
	if hash == wrong {
		t.Fatal("test setup")
	}
	wantState(t, w.packet(w.trustA, "ten_a", "cfr_a1", wrong, text), "23")
	wantState(t, w.packet(w.trustA, "ten_a", "cfr_a1", hash, text+" "), "23") // the text changed, the hash did not
	if n := countRows(t, w.admin, "approval_packet"); n != 0 {
		t.Fatalf("%d rows after two refusals", n)
	}
}

// REQ-TRU-015, INV-25: the packet's own hashes, policy version, capability and tenant must be the request's bound values; any difference is refused.
func TestAPacketThatDisagreesWithItsRequestIsRefused(t *testing.T) {
	w := newCfWorld(t)
	b, exp := apOpen(t, w, "cfr_a1")
	cases := map[string]func(map[string]any){
		"intent hash":     func(d map[string]any) { d["hashes"].(map[string]any)["intent_hash"] = "sha256:other" },
		"params hash":     func(d map[string]any) { d["hashes"].(map[string]any)["params_hash"] = "sha256:other" },
		"plan hash":       func(d map[string]any) { d["hashes"].(map[string]any)["plan_hash"] = "sha256:other" },
		"evidence hash":   func(d map[string]any) { d["hashes"].(map[string]any)["evidence_set_hash"] = "sha256:other" },
		"eligibility set": func(d map[string]any) { d["eligibility"].(map[string]any)["evidence_set_hash"] = "sha256:other" },
		"policy version":  func(d map[string]any) { d["policy"].(map[string]any)["policy_version"] = "pol_v9" },
		"capability":      func(d map[string]any) { d["action"].(map[string]any)["capability_id"] = "cap.other" },
		"tenant":          func(d map[string]any) { d["tenant_id"] = "ten_b" },
		"request":         func(d map[string]any) { d["confirmation_request_id"] = "cfr_zz" },
		"later deadline":  func(d map[string]any) { d["expires_at"] = exp.Add(time.Second).UTC().Format("2006-01-02T15:04:05Z") },
	}
	for name, mutate := range cases {
		doc := apDoc("ten_a", "cfr_a1", b, exp)
		mutate(doc)
		text, hash := apJSON(t, doc)
		if err := w.packet(w.trustA, "ten_a", "cfr_a1", hash, text); err == nil {
			t.Errorf("%s: accepted", name)
		} else {
			wantState(t, err, "23")
		}
	}
	if n := countRows(t, w.admin, "approval_packet"); n != 0 {
		t.Fatalf("%d rows after the refusals", n)
	}
}

// REQ-TRU-015: text that is not a JSON object, a packet for no request, and a second packet for one request are refused.
func TestAPacketNeedsAnObjectARequestAndIsUnique(t *testing.T) {
	w := newCfWorld(t)
	b, exp := apOpen(t, w, "cfr_a1")
	for _, bad := range []string{"[]", `"x"`, "not json", "null"} {
		sum := sha256.Sum256([]byte(bad))
		if err := w.packet(w.trustA, "ten_a", "cfr_a1", "sha256:"+hex.EncodeToString(sum[:]), bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	text, hash := apJSON(t, apDoc("ten_a", "cfr_none", b, exp))
	wantState(t, w.packet(w.trustA, "ten_a", "cfr_none", hash, text), "23")
	text, hash = apJSON(t, apDoc("ten_a", "cfr_a1", b, exp))
	if err := w.packet(w.trustA, "ten_a", "cfr_a1", hash, text); err != nil {
		t.Fatal(err)
	}
	wantState(t, w.packet(w.trustA, "ten_a", "cfr_a1", hash, text), "23505")
}

// REQ-SEC-004, INV-11: one tenant's login neither writes nor reads another tenant's packet; no other power holds a privilege.
func TestPacketsAreIsolatedByTenantAndForTrustOnly(t *testing.T) {
	w := newCfWorld(t)
	b, exp := apOpen(t, w, "cfr_a1")
	text, hash := apJSON(t, apDoc("ten_a", "cfr_a1", b, exp))
	wantRefused(t, w.packet(w.trustB, "ten_a", "cfr_a1", hash, text)) // another tenant's login writes for ten_a
	if err := w.packet(w.trustA, "ten_a", "cfr_a1", hash, text); err != nil {
		t.Fatal(err)
	}
	if n := countRows(t, w.trustB, "approval_packet"); n != 0 {
		t.Fatalf("ten_b reads %d of ten_a's packets", n)
	}
	wantRefused(t, w.packet(w.execA, "ten_a", "cfr_a1", hash, text))
	if _, err := w.execA.Exec(ctx(t), `SELECT 1 FROM approval_packet`); err == nil {
		t.Fatal("Execution reads the packet table")
	}
	var enabled, forced bool
	if err := w.admin.QueryRow(ctx(t), `SELECT relrowsecurity, relforcerowsecurity FROM pg_class WHERE oid = 'public.approval_packet'::regclass`).Scan(&enabled, &forced); err != nil || !enabled || !forced {
		t.Fatalf("row security enabled=%v forced=%v: %v", enabled, forced, err)
	}
}

// REQ-AUD-001: a stored packet is never edited, deleted or truncated, by any role.
func TestAPacketIsInsertOnly(t *testing.T) {
	w := newCfWorld(t)
	b, exp := apOpen(t, w, "cfr_a1")
	text, hash := apJSON(t, apDoc("ten_a", "cfr_a1", b, exp))
	if err := w.packet(w.trustA, "ten_a", "cfr_a1", hash, text); err != nil {
		t.Fatal(err)
	}
	for _, pool := range []*pgxpool.Pool{w.trustA, w.admin} {
		for _, stmt := range []string{`UPDATE approval_packet SET packet_json = '{}'`, `DELETE FROM approval_packet`, `TRUNCATE approval_packet`} {
			if _, err := pool.Exec(ctx(t), stmt); err == nil {
				t.Errorf("%s was allowed", stmt)
			}
		}
	}
	if n := countRows(t, w.admin, "approval_packet"); n != 1 {
		t.Fatalf("%d rows, want 1", n)
	}
}

// REQ-TRU-015, INV-25 (SR finding on 0053): `expires_at` is a signed member the database checks, never one it may skip. A packet with no deadline, a null, a number, an empty or malformed
// string is refused as an integrity violation (class 23); the later-deadline comparison alone passed a missing member, because a comparison with NULL is not true.
func TestAPacketWithoutAValidDeadlineIsRefused(t *testing.T) {
	w := newCfWorld(t)
	b, exp := apOpen(t, w, "cfr_a1")
	cases := map[string]func(map[string]any){
		"no deadline":     func(d map[string]any) { delete(d, "expires_at") },
		"null":            func(d map[string]any) { d["expires_at"] = nil },
		"a number":        func(d map[string]any) { d["expires_at"] = 1767225600 },
		"empty":           func(d map[string]any) { d["expires_at"] = "" },
		"not a timestamp": func(d map[string]any) { d["expires_at"] = "tomorrow" },
		"no zone":         func(d map[string]any) { d["expires_at"] = exp.UTC().Format("2006-01-02T15:04:05") },
	}
	for name, mutate := range cases {
		doc := apDoc("ten_a", "cfr_a1", b, exp)
		mutate(doc)
		text, hash := apJSON(t, doc)
		if err := w.packet(w.trustA, "ten_a", "cfr_a1", hash, text); err == nil {
			t.Errorf("%s: accepted", name)
		} else {
			wantState(t, err, "23")
		}
	}
	if n := countRows(t, w.admin, "approval_packet"); n != 0 {
		t.Fatalf("%d rows after the refusals", n)
	}
}
