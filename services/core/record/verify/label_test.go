package verify_test

// A1680 (BEN-39 P1d; REQ-AUD-006; INV-10, INV-11; DEC-2026-11-01 D5, D6): the chain verifier checks the signature of a record-event.v6 event under the v6 label,
// "noema/record-event/v6\n", and every other event under the existing tag, unchanged. The v6 row is re-signed by the administrator with the triggers off (as in
// signatures_test.go) under a second key of the same emitter, once under each label: the v6 label verifies, the existing tag is a SIGNATURE break. SYNTHETIC keys.

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"testing"

	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/record/verify"
)

func TestTheVerifierChecksAV6EventUnderTheV6Label(t *testing.T) {
	for _, c := range []struct {
		label string
		ok    bool
	}{{"noema/record-event/v6\n", true}, {"noema/record-event/v1\n", false}} {
		w := newWorld(t, "ten_aa")
		w.appendN(t, "ten_aa", 2)
		tx, err := w.pools["ten_aa"].Begin(ctx(t))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.app.Append(ctx(t), tx, chain.Event{TenantID: "ten_aa", CorrelationID: "corr_abc123", WrittenBy: "core-execution", Actor: "core-execution",
			EventType: "GRANT_SPENT", ObjectRef: "grt_0003", SchemaVersion: chain.SchemaVersionV6}); err != nil {
			_ = tx.Rollback(ctx(t))
			t.Fatalf("append v6: %v", err)
		}
		if err := tx.Commit(ctx(t)); err != nil {
			t.Fatal(err)
		}
		pub, priv, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		var keyID string
		if err := w.admin.QueryRow(ctx(t), `SELECT key_register('core-execution', 2, $1)`, []byte(pub)).Scan(&keyID); err != nil {
			t.Fatal(err)
		}
		var signed []byte
		if err := w.admin.QueryRow(ctx(t), `SELECT signed_jcs FROM record_event WHERE tenant_id = 'ten_aa' AND seq = 3`).Scan(&signed); err != nil {
			t.Fatal(err)
		}
		sig := hex.EncodeToString(ed25519.Sign(priv, append([]byte(c.label), signed...)))
		w.tamper(t, `UPDATE record_event SET sig_key_id = '`+keyID+`', sig_value = '`+sig+`' WHERE tenant_id = 'ten_aa' AND seq = 3`)
		res, err := w.v.RunTenant(ctx(t), "ten_aa")
		if err != nil {
			t.Fatal(err)
		}
		switch {
		case c.ok && (res.Status != verify.StatusOK || res.Checked != 3):
			t.Errorf("a v6 event signed under %q: %+v, want OK over 3 events", c.label, res)
		case !c.ok && (res.Status != verify.StatusBreak || res.Finding == nil || res.Finding.Kind != verify.BreakSignature || res.Finding.Seq != 3):
			t.Errorf("a v6 event signed under %q: %+v, want a SIGNATURE break at seq 3", c.label, res)
		}
	}
}
