package db_test

// Migration 0071 (A1337; REQ-TRU-009, REQ-TRU-015, REQ-TRU-017; INV-25; SoT 38.3 "an approval that does not match its packet hash"): the approval packet's hash is the ninth bound value of a
// confirmation request. A request with no packet hash keeps the eight-value binding byte for byte; a request with one is bound to the nine values, the packet hash first; the database refuses a
// binding of the wrong form, a packet that is not the one the request names, and an ACCEPT of a request whose stored packet is another. All data is SYNTHETIC.

import (
	"crypto/sha256"
	"encoding/hex"
	"testing"
	"time"
)

const apNineInsert = `INSERT INTO confirmation_request (tenant_id, confirmation_request_id, correlation_id, intent_id, intent_version, principal_id, intent_hash, capability_id, target_ref,
	params_hash, evidence_set_hash, plan_hash, policy_version, binding_hash, requirement, requester_id, expires_at, supersedes_request_id, approval_packet_hash)
	VALUES ($1, $2, 'cor_1', 'int_1', 1, $3, $4, $5, $6, $7, $8, $9, $10, $11, 'SELF', 'prn_1', now() + make_interval(secs => 900), NULL, $12)`

func apNineHash(b cfBound, packet string) string {
	s := `{"approval_packet_hash":"` + packet + `","capability_id":"` + b.CapabilityID + `","evidence_set_hash":"` + b.EvidenceSetHash + `","intent_hash":"` + b.IntentHash + `","params_hash":"` + b.ParamsHash +
		`","plan_hash":"` + b.PlanHash + `","policy_version":"` + b.PolicyVersion + `","principal_id":"` + b.PrincipalID + `","target_ref":"` + b.TargetRef + `"}`
	sum := sha256.Sum256([]byte(s))
	return "sha256:" + hex.EncodeToString(sum[:])
}

func apHex(seed string) string {
	sum := sha256.Sum256([]byte(seed))
	return "sha256:" + hex.EncodeToString(sum[:])
}

func (w *cfWorld) nine(id string, b cfBound, binding, packet string) error {
	c, cancel := cfCtx()
	defer cancel()
	_, err := w.trustA.Exec(c, apNineInsert, "ten_a", id, b.PrincipalID, b.IntentHash, b.CapabilityID, b.TargetRef, b.ParamsHash, b.EvidenceSetHash, b.PlanHash, b.PolicyVersion, binding, packet)
	return err
}

func TestARequestBoundToAPacketHashNeedsTheNineValueBinding(t *testing.T) {
	w := newCfWorld(t)
	b := cfBinding("tgt_n1")
	p := apHex("packet one")
	wantState(t, w.nine("cfr_n1", b, cfHash(b), p), "23") // the eight-value hash does not cover the packet hash
	wantState(t, w.nine("cfr_n1", b, apNineHash(b, apHex("another packet")), p), "23")
	if err := w.nine("cfr_n1", b, apNineHash(b, p), p); err != nil {
		t.Fatalf("the nine-value binding was refused: %v", err)
	}
}

func TestARequestWithNoPacketHashKeepsTheEightValueBinding(t *testing.T) {
	w := newCfWorld(t)
	b := cfBinding("tgt_n2")
	if err := w.request(t, w.trustA, "ten_a", "cfr_n2", "", b, "SELF", cfOpen); err != nil {
		t.Fatalf("the eight-value binding was refused: %v", err)
	}
	wantState(t, w.nine("cfr_n3", cfBinding("tgt_n3"), apNineHash(cfBinding("tgt_n3"), apHex("x")), apHex("y")), "23")
}

func apSoon(t *testing.T, w *cfWorld) time.Time {
	t.Helper()
	var exp time.Time
	if err := w.admin.QueryRow(ctx(t), `SELECT date_trunc('second', now() + interval '60 seconds')`).Scan(&exp); err != nil {
		t.Fatal(err)
	}
	return exp
}

func TestAPacketThatIsNotTheOneTheRequestNamesIsRefused(t *testing.T) {
	w := newCfWorld(t)
	b := cfBinding("tgt_n4")
	const id = "cfr_n4"
	text, _ := apJSON(t, apDoc("ten_a", id, b, apSoon(t, w)))
	sum := sha256.Sum256([]byte(text))
	hash := "sha256:" + hex.EncodeToString(sum[:])
	other := apHex("another packet")
	if err := w.nine(id, b, apNineHash(b, other), other); err != nil {
		t.Fatal(err)
	}
	wantState(t, w.packet(w.trustA, "ten_a", id, hash, text), "23")
	wantState(t, w.answerNoPacket(w.trustA, "ten_a", "cfe_n4", id, "prn_2", "ACCEPT"), "23")
}

func TestTheNamedPacketIsStoredAndTheAcceptRecordsIt(t *testing.T) {
	w := newCfWorld(t)
	b := cfBinding("tgt_n5")
	const id = "cfr_n5"
	text, hash := apJSON(t, apDoc("ten_a", id, b, apSoon(t, w)))
	if err := w.nine(id, b, apNineHash(b, hash), hash); err != nil {
		t.Fatal(err)
	}
	if err := w.packet(w.trustA, "ten_a", id, hash, text); err != nil {
		t.Fatalf("the packet the request names was refused: %v", err)
	}
	if err := w.answerNoPacket(w.trustA, "ten_a", "cfe_n5", id, "prn_2", "ACCEPT"); err != nil {
		t.Fatalf("the ACCEPT of the named packet was refused: %v", err)
	}
	var got string
	if err := w.admin.QueryRow(ctx(t), `SELECT packet_hash FROM confirmation_answer WHERE confirmation_request_id = $1`, id).Scan(&got); err != nil || got != hash {
		t.Fatalf("the answer holds %q (%v), want %q", got, err, hash)
	}
}
