package agentkeys_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"testing"

	"github.com/Noemai-org/noema/services/core/edge/agentkeys"
)

// P2 reads each tenant's file once, at start (the reload is P4). A tenant whose file is wrong is INVALID, never absent: every request of that
// tenant is refused with the reason, and the other tenants are unaffected (OD-P-228 point 4).
func TestTheStaticSourceHoldsOneStatePerTenant(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, tenant+".json"), bytesOf(t, good(t)), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "ten_SYNTH02.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	src, err := agentkeys.LoadStatic(dir, []string{tenant, "ten_SYNTH02", "ten_SYNTH03"}, bounds)
	if err != nil {
		t.Fatal(err)
	}
	var ks agentkeys.KeySource = src
	ctx := context.Background()
	l, err := ks.Current(ctx, tenant)
	if err != nil || l.Tenant() != tenant {
		t.Fatalf("valid tenant: %v %v", l, err)
	}
	var ie *agentkeys.InvalidError
	if _, err := ks.Current(ctx, "ten_SYNTH02"); !errors.As(err, &ie) || ie.Reason != agentkeys.ReasonUnparsable {
		t.Fatalf("broken file: %v", err)
	}
	if _, err := ks.Current(ctx, "ten_SYNTH03"); !errors.As(err, &ie) || ie.Reason != agentkeys.ReasonMissing {
		t.Fatalf("absent file: %v", err)
	}
	if _, err := ks.Current(ctx, "ten_SYNTH04"); !errors.Is(err, agentkeys.ErrUnknownTenant) {
		t.Fatalf("unserved tenant: %v", err)
	}
	if _, err := agentkeys.LoadStatic(dir, nil, bounds); err == nil {
		t.Fatal("no tenants accepted")
	}
	if _, err := agentkeys.LoadStatic(dir, []string{"../ten_SYNTH01"}, bounds); err == nil {
		t.Fatal("a tenant that is a path accepted")
	}
}

// The reasons are the contract's AgentKeyListInvalidReason, one for one.
func TestTheReasonsAreTheContracts(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "contracts", "schemas", "record-event.v6.json"))
	if err != nil {
		t.Fatal(err)
	}
	var s struct {
		Defs map[string]struct {
			Enum []string `json:"enum"`
		} `json:"$defs"`
	}
	if err := json.Unmarshal(raw, &s); err != nil {
		t.Fatal(err)
	}
	want := s.Defs["AgentKeyListInvalidReason"].Enum
	var got []string
	for _, r := range agentkeys.Reasons() {
		got = append(got, string(r))
	}
	sort.Strings(want)
	sort.Strings(got)
	if len(want) == 0 || len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
}
