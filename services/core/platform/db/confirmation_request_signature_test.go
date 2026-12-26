package db_test

// SEC-21-1b, migration 0218 (A2276; REQ-SEC-005, REQ-TRU-009, REQ-SEC-004; INV-03, INV-12; SoT §47.4, F-5): confirmation_request holds Trust's signature over the request in two columns, signature and
// sig_key_id, written with the row. The database cannot check an Ed25519 signature for this table; it checks the form, that the two are both set or both null, and (migration 0032) that the row is
// immutable, so a signature cannot be added to, moved or removed from a stored request. A row with neither column is a valid row (one written before the migration): refusing it is Trust's code. Real
// PostgreSQL and real Trust logins. All data is SYNTHETIC.

import (
	"strings"
	"testing"
)

const cfInsertSigned = `INSERT INTO confirmation_request (tenant_id, confirmation_request_id, correlation_id, intent_id, intent_version, principal_id, intent_hash, capability_id, target_ref,
	params_hash, evidence_set_hash, plan_hash, policy_version, binding_hash, requirement, requester_id, expires_at, signature, sig_key_id)
	VALUES ($1, $2, 'cor_1', 'int_1', 1, $3, $4, $5, $6, $7, $8, $9, $10, $11, 'SELF', 'prn_1', now() + interval '1 hour', $12, $13)`

func (w *cfWorld) signedRequest(t *testing.T, id, sig, kid string) error {
	t.Helper()
	b := cfBinding("res:sig:" + id)
	c, cancel := cfCtx()
	defer cancel()
	var s, k any
	if sig != "-" {
		s = sig
	}
	if kid != "-" {
		k = kid
	}
	_, err := w.trustA.Exec(c, cfInsertSigned, "ten_a", id, b.PrincipalID, b.IntentHash, b.CapabilityID, b.TargetRef, b.ParamsHash, b.EvidenceSetHash, b.PlanHash, b.PolicyVersion, cfHash(b), s, k)
	return err
}

func TestAConfirmationRequestHoldsItsSignatureInTwoColumnsThatAreBothSetOrBothNull(t *testing.T) {
	w := newCfWorld(t)
	hex128 := strings.Repeat("ab", 64)
	if err := w.signedRequest(t, "cfr_signed01", hex128, "trust.ed25519.2"); err != nil {
		t.Fatalf("a request with its signature and key: %v", err)
	}
	if err := w.signedRequest(t, "cfr_none0001", "-", "-"); err != nil {
		t.Fatalf("a request with neither column (written before the migration): %v", err)
	}
	for name, c := range map[string]struct{ sig, kid string }{
		"a signature with no key":     {hex128, "-"},
		"a key with no signature":     {"-", "trust.ed25519.2"},
		"a signature of 127 hex":      {hex128[:127], "trust.ed25519.2"},
		"a signature of 129 hex":      {hex128 + "a", "trust.ed25519.2"},
		"a signature in upper case":   {strings.ToUpper(hex128), "trust.ed25519.2"},
		"a signature that is not hex": {strings.Repeat("zz", 64), "trust.ed25519.2"},
		"an empty key":                {hex128, ""},
		"a key with a space":          {hex128, "trust ed25519"},
		"a key of 129 characters":     {hex128, strings.Repeat("k", 129)},
	} {
		if err := w.signedRequest(t, "cfr_bad"+strings.ReplaceAll(name[:6], " ", "")+"01", c.sig, c.kid); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

func TestAStoredConfirmationRequestSignatureCannotBeAddedChangedOrRemoved(t *testing.T) {
	w := newCfWorld(t)
	hex128 := strings.Repeat("cd", 64)
	if err := w.signedRequest(t, "cfr_fixed001", hex128, "trust.ed25519.2"); err != nil {
		t.Fatal(err)
	}
	if err := w.signedRequest(t, "cfr_nosig001", "-", "-"); err != nil {
		t.Fatal(err)
	}
	c, cancel := cfCtx()
	defer cancel()
	for name, q := range map[string]string{
		"changed": `UPDATE confirmation_request SET signature = '` + strings.Repeat("ef", 64) + `' WHERE confirmation_request_id = 'cfr_fixed001'`,
		"removed": `UPDATE confirmation_request SET signature = NULL, sig_key_id = NULL WHERE confirmation_request_id = 'cfr_fixed001'`,
		"added":   `UPDATE confirmation_request SET signature = '` + hex128 + `', sig_key_id = 'trust.ed25519.2' WHERE confirmation_request_id = 'cfr_nosig001'`,
	} {
		if _, err := w.trustA.Exec(c, q); err == nil {
			t.Errorf("a signature %s on a stored request was accepted", name)
		}
	}
}
