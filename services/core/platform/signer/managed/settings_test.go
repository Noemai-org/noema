package managed

// SEC-24 step 4 (A2015; REQ-OPS-003, AGENT-16; SoT §47.4): every deadline, retry and tolerance of the managed signer is a required setting with no default. A missing member, a zero, an unknown member or
// trailing data refuses the document, and so the core does not start with a managed signer. The values below are SYNTHETIC test values, not proposals.

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

const goodSettings = `{"schema_version":"1.0","label":"SYNTHETIC","call_timeout_ms":40,"attempts":3,"backoff_ms":1,"max_message_bytes":4096,"credential_max_age_s":900}`

func TestSettingsLoadFromAnExplicitDocument(t *testing.T) {
	s, err := LoadSettings([]byte(goodSettings))
	if err != nil {
		t.Fatal(err)
	}
	if s.CallTimeout != 40*time.Millisecond || s.Attempts != 3 || s.Backoff != time.Millisecond || s.MaxMessageBytes != 4096 || s.CredentialMaxAge != 15*time.Minute {
		t.Fatalf("loaded %+v", s)
	}
}

func TestEverySettingIsRequiredAndHasNoDefault(t *testing.T) {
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
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("a document without %s made the loader panic", m)
				}
			}()
			if _, err := LoadSettings(doc); err == nil {
				t.Errorf("a document without %s was accepted", m)
			}
		}()
	}
	for _, m := range []string{"call_timeout_ms", "attempts", "backoff_ms", "max_message_bytes", "credential_max_age_s"} {
		for _, bad := range []string{"0", "-1"} {
			doc := goodSettings
			i := strings.Index(doc, `"`+m+`":`)
			j := i + len(m) + 3
			k := j
			for k < len(doc) && doc[k] != ',' && doc[k] != '}' {
				k++
			}
			doc = doc[:j] + bad + doc[k:]
			if _, err := LoadSettings([]byte(doc)); err == nil {
				t.Errorf("%s=%s was accepted", m, bad)
			}
		}
	}
}

func TestSettingsRefuseUnknownMembersTrailingDataAndAnEmptyLabel(t *testing.T) {
	for name, doc := range map[string]string{
		"unknown member": strings.Replace(goodSettings, `"attempts":3`, `"attempts":3,"default_deadline_ms":5`, 1),
		"trailing data":  goodSettings + ` {}`,
		"empty label":    strings.Replace(goodSettings, `"label":"SYNTHETIC"`, `"label":""`, 1),
		"empty":          ``,
		"not json":       `x`,
	} {
		if _, err := LoadSettings([]byte(doc)); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}
