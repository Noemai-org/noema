package db_test

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/testpg"
)

// SR on noema#1902, non-blocking 4: the hand mutant `USING (true)` on the nonce table's read policy was not caught. On a database the non-superuser migration login migrated (the
// table's owner, under FORCE ROW LEVEL SECURITY), that login is not the edge's emitter login, so the policies admit it no row: it reads none and writes none. With a policy that admits
// every row, the owner would read every tenant's pairs. REQ-SEC-004; INV-12. Every value is SYNTHETIC.
func TestTheTableOwnerSeesAndWritesNoNonceRowThroughThePolicies(t *testing.T) {
	admin, mig, dsn := nonSuperMigrated(t)
	qualTenants(t, admin, "ten_a", "ten_b")
	for _, tenant := range []string{"ten_a", "ten_b"} {
		login := testpg.EmitterLogin(t, admin, dsn, tenant, "core-edge")
		var ok bool
		if err := login.QueryRow(ctx(t), `SELECT agent_request_nonce_claim_t($1, $2, $3)`, nonceKey, nonceA, nonceUntil()).Scan(&ok); err != nil || !ok {
			t.Fatalf("the first claim for %s = %v, %v; want true", tenant, ok, err)
		}
	}
	var rows int
	if err := mig.QueryRow(ctx(t), `SELECT count(*) FROM public.agent_request_nonce`).Scan(&rows); err != nil {
		t.Fatalf("the owner's read: %v", err)
	}
	if rows != 0 {
		t.Errorf("the table's owner read %d nonce rows through the policies; it is not the edge login and must see none", rows)
	}
	if _, err := mig.Exec(ctx(t), `INSERT INTO public.agent_request_nonce (tenant_id, key_id, nonce, held_until) VALUES ('ten_a', 'k', 'n', now())`); err == nil {
		t.Error("the table's owner wrote a nonce row directly; only the claim function, as the edge login, may")
	}
}
