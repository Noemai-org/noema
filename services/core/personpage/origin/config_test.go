package origin_test

// PGE-02 (REQ-PGE-003, REQ-SEC-003; AGENT-16, AGENT-28): the person origin has no default for any Founder value and refuses to start without one.

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/personpage/origin"
)

func full() map[string]any {
	return map[string]any{"origin": "https://me.example.test", "tenant": "ten_aa", "database_url_file": "/run/secrets/x", "listen": "127.0.0.1:0",
		"call_timeout_seconds": 5, "consent_lifetime_seconds": 600, "consent_freshness_seconds": 300, "mismatch_alert_count": 3, "request_lifetime_seconds": 120,
		"code_lifetime_seconds": 60, "assertion_max_life_seconds": 300, "skew_seconds": 30, "dpop_window_seconds": 60, "replay_cache_entries": 1000, "max_held_requests": 1000, "policy_version": "pol_test_1"}
}

func raw(t *testing.T, m map[string]any) []byte {
	t.Helper()
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestAFullFileParses(t *testing.T) {
	c, err := origin.Parse(raw(t, full()))
	if err != nil || c.Origin != "https://me.example.test" || origin.Seconds(c.CallTimeoutSeconds).Seconds() != 5 {
		t.Fatalf("%+v %v", c, err)
	}
}

func TestItRefusesToStartWithoutAnyOneField(t *testing.T) {
	for name := range full() {
		m := full()
		delete(m, name)
		if _, err := origin.Parse(raw(t, m)); !errors.Is(err, origin.ErrNotConfigured) || !strings.Contains(err.Error(), name) {
			t.Errorf("without %s: %v", name, err)
		}
	}
	if _, err := origin.Parse(nil); err == nil {
		t.Error("an empty file parsed")
	}
}

func TestAZeroOrNegativeValueIsRefusedLikeAMissingOne(t *testing.T) {
	for name, v := range full() {
		if _, ok := v.(float64); !ok {
			if _, isInt := v.(int); !isInt {
				continue
			}
		}
		for _, bad := range []int{0, -1} {
			m := full()
			m[name] = bad
			if _, err := origin.Parse(raw(t, m)); !errors.Is(err, origin.ErrNotConfigured) {
				t.Errorf("%s=%d: %v", name, bad, err)
			}
		}
	}
}

func TestAnUnknownFieldATrailingDocumentAndABadOriginAreRefused(t *testing.T) {
	m := full()
	m["page_color"] = "red"
	if _, err := origin.Parse(raw(t, m)); err == nil {
		t.Error("an unknown field was accepted")
	}
	if _, err := origin.Parse(append(raw(t, full()), []byte(`{"x":1}`)...)); err == nil {
		t.Error("a trailing document was accepted")
	}
	for _, o := range []string{"http://me.example.test", "https://me.example.test/", "me.example.test"} {
		m := full()
		m["origin"] = o
		if _, err := origin.Parse(raw(t, m)); err == nil {
			t.Errorf("origin %q was accepted", o)
		}
	}
}

func TestTheErrorNamesTheFieldAndNeverItsValue(t *testing.T) {
	m := full()
	m["policy_version"] = ""
	m["database_url_file"] = ""
	_, err := origin.Parse(raw(t, m))
	if err == nil || !strings.Contains(err.Error(), "database_url_file, policy_version") || strings.Contains(err.Error(), "example.test") {
		t.Fatal(err)
	}
}
