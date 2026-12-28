package chain_test

// A1680 (BEN-39 P1d; REQ-AUD-006; INV-10, INV-11; DEC-2026-11-01 D6, D13): record-event.v6, the new record major, is signed under its own label,
// "noema/record-event/v6\n", and the database's own check (record_event_verify) holds it to that label: a v6 row signed under the existing tag is refused, and
// a v3, v4 or v5 row is checked under the existing tag "noema/record-event/v1\n" byte for byte as before (the signed-as-another-version matrix of
// cross_version_db_test.go is unchanged). Real PostgreSQL; SYNTHETIC keys and data (AGENT-25).

import (
	"crypto/ed25519"
	"encoding/hex"
	"fmt"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

const v6RecordEventLabel = "noema/record-event/v6\n"

// insertUnder stores one event at version, its body, signed bytes and column all carrying version, signed under label.
func (w *signedWorld) insertUnder(t *testing.T, tenant, emitter, version, label, keyID string) error {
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
	ev := chain.Event{TenantID: tenant, CorrelationID: "corr_abc123", WrittenBy: emitter, Actor: emitter, EventType: "GRANT_SPENT", ObjectRef: "grt_lbl0001", SchemaVersion: version}
	payloadHash, _, err := chain.PayloadHash(nil)
	if err != nil {
		t.Fatal(err)
	}
	eventID := fmt.Sprintf("recev_lbl%03d", seq+1)
	body := chain.Body(ev, eventID, seq+1, prev, payloadHash, forgedAt)
	hash, err := chain.Hash(prev, body)
	if err != nil {
		t.Fatal(err)
	}
	jcs, err := crypto.CanonicalJSON(body)
	if err != nil {
		t.Fatal(err)
	}
	sig := hex.EncodeToString(ed25519.Sign(w.keys[keyID], append([]byte(label), jcs...)))
	_, err = tx.Exec(ctx(t), `SELECT record_insert_t($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13::jsonb, NULL, $14, $15, $16)`,
		eventID, seq+1, prev, hash, emitter, ev.EventType, ev.ObjectRef, payloadHash, ev.CorrelationID, forgedAt, version, emitter, string(jcs), keyID, sig, jcs)
	if err == nil {
		err = tx.Commit(ctx(t))
	}
	return err
}

func TestTheDatabaseHoldsAV6EventToTheV6Label(t *testing.T) {
	cases := []struct {
		name, version, label string
		stored               bool
	}{
		{"a v6 event under the v6 label", "6.0", v6RecordEventLabel, true},
		{"a later v6 minor under the v6 label", "6.1", v6RecordEventLabel, true},
		{"a v6 event under the existing tag", "6.0", recordEventTag, false},
		{"a v3 event under the existing tag (unchanged)", "3.0", recordEventTag, true},
		{"a v4 event under the existing tag (unchanged)", "4.6", recordEventTag, true},
		{"a v5 event under the existing tag (unchanged)", "5.0", recordEventTag, true},
		{"a v3 event under the v6 label", "3.0", v6RecordEventLabel, false},
		{"a v4 event under the v6 label", "4.0", v6RecordEventLabel, false},
		{"a v5 event under the v6 label", "5.0", v6RecordEventLabel, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newSignedWorld(t, "ten_lb")
			id := w.register(t, "core-execution", 1)
			err := w.insertUnder(t, "ten_lb", "core-execution", c.version, c.label, id)
			if c.stored {
				if err != nil {
					t.Fatalf("refused: %v", err)
				}
				return
			}
			wantNS001(t, err, c.name)
		})
	}
}

// The appender's signers (recordsig, the same rule as execution/signing) sign a v6 event under the v6 label: the row is stored, the chain verifies, and the stored
// signature verifies over the v6 label and not over the existing tag, while the v3 row beside it keeps the existing tag.
func TestAnAppendedV6EventCarriesTheV6LabelAndTheChainVerifies(t *testing.T) {
	w := newWorld(t, "ten_lc")
	w.append(t, event("ten_lc", 1))
	ev := event("ten_lc", 2)
	ev.SchemaVersion = chain.SchemaVersionV6
	w.append(t, ev)
	if n, err := chain.Verify(ctx(t), w.admin, "ten_lc"); err != nil || n != 2 {
		t.Fatalf("Verify = %d, %v; want 2 events", n, err)
	}
	rows, err := w.admin.Query(ctx(t), `SELECT e.schema_version, e.sig_value, e.signed_jcs, k.public_key FROM record_event e JOIN signing_key k ON k.key_id = e.sig_key_id
		WHERE e.tenant_id = 'ten_lc' ORDER BY e.seq`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var version, sigHex string
		var signed, pub []byte
		if err := rows.Scan(&version, &sigHex, &signed, &pub); err != nil {
			t.Fatal(err)
		}
		sig, _ := hex.DecodeString(sigHex)
		own, other := recordEventTag, v6RecordEventLabel
		if version == chain.SchemaVersionV6 {
			own, other = other, own
		}
		if !ed25519.Verify(pub, append([]byte(own), signed...), sig) || ed25519.Verify(pub, append([]byte(other), signed...), sig) {
			t.Errorf("%s: the stored signature is not made under its own label %q only", version, own)
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
}
