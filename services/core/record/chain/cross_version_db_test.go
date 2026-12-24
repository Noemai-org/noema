package chain_test

// REC-16 (A1089; REQ-AUD-006; INV-10, INV-11). The database's own check (migration 0019; 0072 gives major 6 its own label, A1680, and keeps the one tag for these versions) refuses an event whose
// signature was made over another schema_version than the one the body, the signed bytes and the column carry. SYNTHETIC keys and data (AGENT-25).

import (
	"crypto/ed25519"
	"encoding/hex"
	"fmt"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

// insertVersioned stores one event whose body, signed bytes and column all carry bodyVersion, signed over the bytes of the same body at signedVersion.
func (w *signedWorld) insertVersioned(t *testing.T, tenant, emitter, eventType, bodyVersion, signedVersion, keyID string) error {
	t.Helper()
	tx, err := w.writer(t, tenant, emitter).Begin(ctx(t))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx(t)) }()
	var seq int64
	var prev string
	if err := tx.QueryRow(ctx(t), `SELECT seq, hash FROM record_lock_head_t()`).Scan(&seq, &prev); err != nil {
		t.Fatalf("lock head: %v", err)
	}
	ev := chain.Event{TenantID: tenant, CorrelationID: "corr_abc123", WrittenBy: emitter, Actor: emitter, EventType: eventType, ObjectRef: "grt_ver0001"}
	payloadHash, _, err := chain.PayloadHash(nil)
	if err != nil {
		t.Fatal(err)
	}
	eventID := fmt.Sprintf("recev_ver%03d", seq+1)
	body := chain.Body(ev, eventID, seq+1, prev, payloadHash, forgedAt)
	body["schema_version"] = bodyVersion
	hash, err := chain.Hash(prev, body)
	if err != nil {
		t.Fatal(err)
	}
	jcs, err := crypto.CanonicalJSON(body)
	if err != nil {
		t.Fatal(err)
	}
	body["schema_version"] = signedVersion
	signedOver, err := crypto.CanonicalJSON(body)
	if err != nil {
		t.Fatal(err)
	}
	sig := hex.EncodeToString(ed25519.Sign(w.keys[keyID], append([]byte(recordEventTag), signedOver...)))
	_, err = tx.Exec(ctx(t), `SELECT record_insert_t($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13::jsonb, NULL, $14, $15, $16)`,
		eventID, seq+1, prev, hash, emitter, ev.EventType, ev.ObjectRef, payloadHash, ev.CorrelationID, forgedAt, bodyVersion, emitter, string(jcs), keyID, sig, jcs)
	if err == nil {
		err = tx.Commit(ctx(t))
	}
	return err
}

func TestTheDatabaseRefusesAnEventSignedAsAnotherVersion(t *testing.T) {
	cases := []struct{ name, body, signed string }{
		{"signed as v3, stored as v4", "4.0", "3.0"},
		{"signed as v4, stored as v3", "3.0", "4.0"},
		{"signed as v3, stored as v5", "5.0", "3.0"},
		{"signed as v5, stored as v3", "3.0", "5.0"},
		{"signed as 4.1, stored as 4.2", "4.2", "4.1"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newSignedWorld(t, "ten_vd")
			id := w.register(t, "core-execution", 1)
			// The control: the same event, signed over its own version, is stored. The database holds no list of versions; the chain verifier does.
			if err := w.insertVersioned(t, "ten_vd", "core-execution", "GRANT_SPENT", c.body, c.body, id); err != nil {
				t.Fatalf("control: an event signed as %s was refused: %v", c.body, err)
			}
			wantNS001(t, w.insertVersioned(t, "ten_vd", "core-execution", "GRANT_SPENT", c.body, c.signed, id), c.name)
		})
	}
}
