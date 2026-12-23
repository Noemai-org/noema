package agentkeys_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/edge/agentkeys"
	"github.com/Noemai-org/noema/services/core/edge/session"
)

// synthetic is a SYNTHETIC settings document (AGENT-25). Its numbers are test values chosen to satisfy A1518's invariants; they are not the Founders'
// values, which live only in DEC-2026-12-19-rulings-a1518-a1521 and the deployment configuration.
const synthetic = `{"schema_version":"1.0","label":"SYNTHETIC","agent_token_lifetime_max_s":240,"proposal_signature_freshness_window_s":40,` +
	`"proposal_signature_skew_s":10,"key_file_size_cap_bytes":65536,"max_keys":7,"max_delegations":9,"max_delegation_depth":1,"replay_retention_s":61}`

func with(member, value string) string {
	i := strings.Index(synthetic, `"`+member+`":`)
	if i < 0 {
		panic(member)
	}
	j := i + len(member) + 3
	k := j
	for k < len(synthetic) && synthetic[k] != ',' && synthetic[k] != '}' {
		k++
	}
	return synthetic[:j] + value + synthetic[k:]
}

func without(member string) string {
	i := strings.Index(synthetic, `"`+member+`":`)
	k := i
	for synthetic[k] != ',' && synthetic[k] != '}' {
		k++
	}
	if synthetic[k] == ',' {
		return synthetic[:i] + synthetic[k+1:]
	}
	return strings.TrimSuffix(synthetic[:i], ",") + synthetic[k:]
}

// A1518: every value is supplied and there is no default; the loader reads exactly the document.
func TestSettingsLoadEveryValue(t *testing.T) {
	s, err := agentkeys.LoadSettings(strings.NewReader(synthetic))
	if err != nil {
		t.Fatal(err)
	}
	want := agentkeys.Settings{TokenLifetimeMax: 240 * time.Second, FreshnessWindow: 40 * time.Second, SignatureSkew: 10 * time.Second,
		FileSizeCap: 65536, MaxKeys: 7, MaxDelegations: 9, MaxDelegationDepth: 1, ReplayRetention: 61 * time.Second}
	if s != want {
		t.Fatalf("got %+v, want %+v", s, want)
	}
}

// A1518 loader invariants (a) to (d): the loader refuses to start on any failure, and every refusal is one typed error.
func TestSettingsRefuseEveryBrokenInvariant(t *testing.T) {
	cases := map[string]string{
		"(a) a missing value":                        without("replay_retention_s"),
		"(a) a zero value":                           with("max_keys", "0"),
		"(a) a negative value":                       with("proposal_signature_skew_s", "-1"),
		"(a) a non-integer":                          with("max_delegations", "9.5"),
		"(a) a string for a number":                  with("key_file_size_cap_bytes", `"65536"`),
		"(b) skew not below the window":              with("proposal_signature_skew_s", "40"),
		"(b) window not below the token lifetime":    with("proposal_signature_freshness_window_s", "240"),
		"(b) token lifetime not below the human cap": with("agent_token_lifetime_max_s", "900"),
		"(c) retention equal to window plus 2 skew":  with("replay_retention_s", "60"),
		"(c) retention of window plus one skew":      with("replay_retention_s", "50"),
		"(d) a delegation depth of 2":                with("max_delegation_depth", "2"),
		"an unknown member":                          strings.Replace(synthetic, `"max_keys":7`, `"max_keys":7,"default_skew_s":1`, 1),
		"a repeated member":                          strings.Replace(synthetic, `"max_keys":7`, `"max_keys":7,"max_keys":8`, 1),
		"trailing data":                              synthetic + "{}",
		"another schema version":                     strings.Replace(synthetic, `"1.0"`, `"2.0"`, 1),
		"an unknown label":                           strings.Replace(synthetic, `"SYNTHETIC"`, `"DEFAULT"`, 1),
	}
	for name, doc := range cases {
		_, err := agentkeys.LoadSettings(strings.NewReader(doc))
		var se *agentkeys.SettingsError
		if !errors.As(err, &se) {
			t.Errorf("%s: err %v, want a *SettingsError", name, err)
		}
	}
}

// A1518 (b): the agent token's ceiling is the human ceiling of ruling A1, and the agent lifetime stays below it.
func TestTheHumanCeilingIsTheSessionCeiling(t *testing.T) {
	if agentkeys.HumanCeiling != session.CeilingLifetime {
		t.Fatalf("HumanCeiling %v, session.CeilingLifetime %v", agentkeys.HumanCeiling, session.CeilingLifetime)
	}
}
