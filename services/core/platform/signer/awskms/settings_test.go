package awskms

// SEC-24 (A2146, A2015, A2132; REQ-SEC-005, REQ-AUD-006; INV-29; SoT §47.4; AGENT-16): every setting of the AWS KMS backend is required and has no default: the region, the endpoint (https), the deadlines,
// the attempts, the backoff, the message limit, the credential age and window, the deletion window, the credential file of each power's principal and of the rotation principal, and the provider
// key of each key version. One provider key per key version; one provider identity per power. SYNTHETIC test values, none a proposal; every reference is a placeholder.

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

const goodSettings = `{"schema_version":"1.0","label":"SYNTHETIC","region":"eu-west-1","endpoint":"https://kms.example.invalid",
 "call_timeout_ms":40,"attempts":3,"backoff_ms":1,"max_message_bytes":4096,"credential_max_age_s":900,"deletion_window_days":7,
 "rotation_credentials":"/run/synthetic/rotation.json",
 "identities":{"trust":"/run/synthetic/trust.json","core-execution":"/run/synthetic/core-execution.json"},
 "keys":{"trust.ed25519.1":"<ref-trust-1>","trust.ed25519.2":"<ref-trust-2>","core-execution.ed25519.1":"<ref-exec-1>"}}`

func TestSettingsLoadFromAnExplicitDocument(t *testing.T) {
	s, err := LoadSettings([]byte(goodSettings))
	if err != nil {
		t.Fatal(err)
	}
	if s.Region != "eu-west-1" || s.Endpoint != "https://kms.example.invalid" || s.Managed.CallTimeout != 40*time.Millisecond || s.Managed.Attempts != 3 || s.DeletionWindowDays != 7 ||
		s.Managed.MaxMessageBytes != 4096 || s.Managed.CredentialMaxAge != 15*time.Minute || s.RotationCredentials != "/run/synthetic/rotation.json" || len(s.Keys) != 3 || len(s.Identities) != 2 {
		t.Fatalf("loaded %+v", s)
	}
	if id, ref := s.Newest("trust"); id != "trust.ed25519.2" || ref != "<ref-trust-2>" {
		t.Fatalf("the newest key of trust is %s %s", id, ref)
	}
	if id, _ := s.Newest("nobody"); id != "" {
		t.Fatal("a key of an identity that is not configured")
	}
}

func TestEveryMemberOfTheSettingsIsRequiredAndHasNoDefault(t *testing.T) {
	var members map[string]json.RawMessage
	if err := json.Unmarshal([]byte(goodSettings), &members); err != nil {
		t.Fatal(err)
	}
	for m := range members {
		without := map[string]json.RawMessage{}
		for k, v := range members {
			if k != m {
				without[k] = v
			}
		}
		doc, _ := json.Marshal(without)
		if _, err := LoadSettings(doc); err == nil {
			t.Errorf("settings with no %s were accepted: there must be no default", m)
		}
	}
}

func TestTheSettingsRefuseWhatIsUnusable(t *testing.T) {
	mut := func(from, to string) string { return strings.Replace(goodSettings, from, to, 1) }
	for name, doc := range map[string]string{
		"http endpoint":                         mut(`https://kms.example.invalid`, `http://kms.example.invalid`),
		"endpoint with userinfo":                mut(`https://kms.example.invalid`, `https://u:p@kms.example.invalid`),
		"endpoint with a path":                  mut(`https://kms.example.invalid`, `https://kms.example.invalid/x`),
		"endpoint with a query":                 mut(`https://kms.example.invalid`, `https://kms.example.invalid/?a=b`),
		"no endpoint host":                      mut(`https://kms.example.invalid`, `https://`),
		"bad region":                            mut(`eu-west-1`, `EU west`),
		"zero timeout":                          mut(`"call_timeout_ms":40`, `"call_timeout_ms":0`),
		"zero attempts":                         mut(`"attempts":3`, `"attempts":0`),
		"zero backoff":                          mut(`"backoff_ms":1`, `"backoff_ms":0`),
		"zero message limit":                    mut(`"max_message_bytes":4096`, `"max_message_bytes":0`),
		"zero credential age":                   mut(`"credential_max_age_s":900`, `"credential_max_age_s":0`),
		"zero deletion window":                  mut(`"deletion_window_days":7`, `"deletion_window_days":0`),
		"empty label":                           mut(`"SYNTHETIC"`, `""`),
		"unknown member":                        mut(`"region"`, `"extra":1,"region"`),
		"trailing data":                         goodSettings + `x`,
		"no identities":                         mut(`"identities":{"trust":"/run/synthetic/trust.json","core-execution":"/run/synthetic/core-execution.json"}`, `"identities":{}`),
		"no keys":                               mut(`"keys":{"trust.ed25519.1":"<ref-trust-1>","trust.ed25519.2":"<ref-trust-2>","core-execution.ed25519.1":"<ref-exec-1>"}`, `"keys":{}`),
		"key of an unknown power":               mut(`"core-execution.ed25519.1":"<ref-exec-1>"`, `"core-evidence.ed25519.1":"<ref-exec-1>"`),
		"key id of the wrong form":              mut(`"trust.ed25519.1"`, `"trust.hmac.1"`),
		"key id with version 0":                 mut(`"trust.ed25519.1"`, `"trust.ed25519.0"`),
		"one provider key for two key versions": mut(`"<ref-trust-2>"`, `"<ref-trust-1>"`),
		"an alias as a provider key":            mut(`"<ref-trust-2>"`, `"alias/noema-trust"`),
		"an alias ARN as a provider key":        mut(`"<ref-trust-2>"`, `"arn:aws:kms:eu-west-1:SYNTHETIC-ACCOUNT:alias/x"`),
		"an empty provider key":                 mut(`"<ref-trust-2>"`, `""`),
		"one credential file for two powers":    mut(`/run/synthetic/core-execution.json`, `/run/synthetic/trust.json`),
		"the rotation file is a power's file":   mut(`/run/synthetic/rotation.json`, `/run/synthetic/trust.json`),
		"a relative credential path":            mut(`/run/synthetic/trust.json`, `trust.json`),
		"the rotation power as a signing power": mut(`"core-execution":"/run/synthetic/core-execution.json"`, `"rotation":"/run/synthetic/core-execution.json"`),
	} {
		if _, err := LoadSettings([]byte(doc)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// A2015: one provider identity per power. A key version's signer takes the credential file of its own power and no other.
func TestEachPowerSignsWithItsOwnCredentialFile(t *testing.T) {
	s, err := LoadSettings([]byte(goodSettings))
	if err != nil {
		t.Fatal(err)
	}
	for keyID, want := range map[string]string{"trust.ed25519.1": "/run/synthetic/trust.json", "trust.ed25519.2": "/run/synthetic/trust.json", "core-execution.ed25519.1": "/run/synthetic/core-execution.json"} {
		got, ok := s.CredentialFile(keyID)
		if !ok || got != want {
			t.Errorf("%s: credential file %q %v, want %q", keyID, got, ok, want)
		}
	}
	if _, ok := s.CredentialFile("core-outcome.ed25519.1"); ok {
		t.Error("a credential file for a key that is not configured")
	}
	if _, ok := s.CredentialFile("rotation.ed25519.1"); ok {
		t.Error("the rotation principal was given as a signing identity")
	}
}
