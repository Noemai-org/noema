package main

// ING-01 release 2, A2214: Noema's public address is a required setting of a deployment with Mode 2, with no default. Without it, or with an address that is
// not one origin written one way, Mode 2 is refused and the core does not start. SYNTHETIC addresses (AGENT-25).

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
)

func TestING01ModeTwoWithoutAValidPublicAddressIsRefused(t *testing.T) {
	settings := filepath.Join(t.TempDir(), "settings.json") // a VALID SYNTHETIC settings document (AGENT-25)
	if err := os.WriteFile(settings, []byte(`{"schema_version":"1.0","label":"SYNTHETIC","agent_token_lifetime_max_s":240,"proposal_signature_freshness_window_s":40,`+
		`"proposal_signature_skew_s":10,"key_file_size_cap_bytes":65536,"max_keys":7,"max_delegations":9,"max_delegation_depth":1,"replay_retention_s":61}`), 0o600); err != nil {
		t.Fatal(err)
	}
	clk := clock.NewManual(apiEpoch)
	build := func(addr *string) error {
		e := envMap{EnvAgentIngressSettings: settings, EnvAgentKeyListDir: t.TempDir()}
		if addr != nil {
			e[EnvPublicAddress] = *addr
		}
		in, _, err := buildAgentIngress(context.Background(), Env{Getenv: e.get, ReadFile: os.ReadFile}, clk, ids.New(clk, nil), nil)
		if in != nil {
			t.Fatalf("composed %+v", in)
		}
		return err
	}
	for name, addr := range map[string]*string{
		"missing":       nil,
		"empty":         ptr(""),
		"with a path":   ptr("https://noema.synthetic.example/v1"),
		"uppercase":     ptr("https://Noema.synthetic.example"),
		"no scheme":     ptr("noema.synthetic.example"),
		"its own port":  ptr("https://noema.synthetic.example:443"),
		"with a slash":  ptr("https://noema.synthetic.example/"),
		"another kind":  ptr("ftp://noema.synthetic.example"),
		"with userinfo": ptr("https://u@noema.synthetic.example"),
	} {
		if err := build(addr); err == nil || !strings.Contains(err.Error(), EnvPublicAddress) {
			t.Errorf("%s: %v; want a refusal naming %s", name, err, EnvPublicAddress)
		}
	}
	// A valid address passes this check: the composition then stops at the next missing setting, which is not the address.
	if err := build(ptr("https://noema.synthetic.example")); err == nil || strings.Contains(err.Error(), EnvPublicAddress) {
		t.Fatalf("a valid address: %v; want the next setting's refusal", err)
	}
}
