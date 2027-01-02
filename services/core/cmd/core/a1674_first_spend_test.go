package main

// BEN-39 P6, SR's condition on noema#1584 (A1674; A1509 as amended, S4): after a tenant is seeded from its Record at start, its list is loaded once, so the
// first E8 spend reads the VALID list and is not refused for want of a check that never ran (the spend's DelegationStatus appends nothing and loads nothing).
// SYNTHETIC data only (AGENT-25).

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"os"
	"path/filepath"
	"testing"

	"github.com/Noemai-org/noema/services/core/edge/agentkeys"
)

func TestTheFirstSpendAfterTheSeedReadsTheValidList(t *testing.T) {
	dir := t.TempDir()
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(&k.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	doc, _ := json.Marshal(map[string]any{"schema_version": "1.0", "tenant_id": "ten_aa", "generation": 1,
		"keys": []map[string]any{{"kid": "agk_SYNTH01", "agent_id": "agt_SYNTH01", "alg": "ES256", "public_key_pem": string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}))}},
		"delegations": []map[string]any{{"delegation_id": "dlg_SYNTH01", "principal_id": "usr_SYNTH01", "kid": "agk_SYNTH01", "capabilities": []any{"work.cap.move_item"},
			"expires_at": "2026-12-31T00:00:00Z"}}})
	if err := os.WriteFile(filepath.Join(dir, "ten_aa.json"), doc, 0o600); err != nil {
		t.Fatal(err)
	}
	r, err := agentkeys.NewReloader(dir, []string{"ten_aa"}, agentkeys.Bounds{FileSizeCap: 4096, MaxKeys: 2, MaxDelegations: 2}, mountNoChanges{})
	if err != nil {
		t.Fatal(err)
	}
	keys := seedAgentKeys(context.Background(), r, []string{"ten_aa"}, func(context.Context, string) error { return nil })
	// No request has come in: the spend is the first reader of the list.
	if valid, authorized := keys.DelegationStatus(context.Background(), "ten_aa", "dlg_SYNTH01", "usr_SYNTH01", "work.cap.move_item", apiEpoch); !valid || !authorized {
		t.Fatalf("the first spend after the seed read valid=%v authorized=%v; want the tenant's VALID list", valid, authorized)
	}
}
