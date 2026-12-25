package handoffs_test

// EXE-18 (A1870, A1873, A1877, A1889; US-06, INV-07, INV-12, INV-37, INV-38, AGENT-13, AGENT-16): the kinds of this build pass the core's own table, unchanged, and each reads a closed
// configuration. Tested against a simulator. SYNTHETIC.

import (
	"encoding/json"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/adapters/handoffs"
	"github.com/Noemai-org/noema/services/core/execution/handoffconn/handofftest"
	"github.com/Noemai-org/noema/services/core/platform/clock"
)

var faces = map[string]string{"slack": "chat", "webhook": "hook"}

func TestEveryKindPassesTheSameTable(t *testing.T) {
	if got, want := slices.Sorted(maps.Keys(handoffs.Builders())), slices.Sorted(maps.Keys(faces)); !slices.Equal(got, want) {
		t.Fatalf("the kinds are %v and the table runs over %v", got, want)
	}
	for kind, face := range faces {
		t.Run(kind, func(t *testing.T) {
			handofftest.Run(t, func(t *testing.T) handofftest.Target { return startTarget(t, kind, face) })
		})
	}
}

// configured is a configuration that needs no simulator to be built.
func configured(t *testing.T, kind string) map[string]any {
	t.Helper()
	dir := t.TempDir()
	file := func(n string) string {
		p := filepath.Join(dir, n)
		if err := os.WriteFile(p, []byte("SYNTHETIC-"+n+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	c := map[string]any{"base_url": "http://127.0.0.1:9", "host": "127.0.0.1:9", "synthetic": true, "timeout_ms": 1000, "max_answer_bytes": 1000}
	if kind == "webhook" {
		maps.Copy(c, map[string]any{"system": "desk", "account": "one", "signing_secret_file": file("a"), "receipt_secret_file": file("b"), "status_token_file": file("c"),
			"absence": map[string]any{"replay_window_seconds": 300, "status_lag_seconds": 0, "sole_sender": true}})
	} else {
		maps.Copy(c, map[string]any{"team": "TSYNTHETIC", "channel": "CSYNTHETIC", "bot_id": "BSYNTHPOST", "bot_user": "USYNTHPOST", "post_token_file": file("a"), "read_token_file": file("b"),
			"page_limit": 10, "max_pages": 2, "lookback_seconds": 60})
	}
	return c
}

// deployed is a configuration of a target that is not a simulator. Building it opens no connection.
func deployed(t *testing.T, kind string) map[string]any {
	c := configured(t, kind)
	c["base_url"], c["host"], c["synthetic"] = "https://desk.example.invalid", "desk.example.invalid", false
	return c
}

func build(t *testing.T, kind string, raw []byte) error {
	t.Helper()
	c, err := handoffs.Builders()[kind](raw, "ten_synthetic01", clock.NewManual(start))
	if err != nil && (c != nil || !errors.Is(err, handoffs.ErrConfig) || err.Error() != handoffs.ErrConfig.Error()) {
		t.Errorf("a refusal of %s gave %v and %q", kind, c, err)
	}
	if err == nil && c == nil {
		t.Errorf("%s gave neither a connector nor an error", kind)
	}
	return err
}

func encoded(t *testing.T, v any) []byte {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestEachMemberIsRequiredAndOfItsOwnType(t *testing.T) {
	for kind := range faces {
		whole := deployed(t, kind)
		if err := build(t, kind, encoded(t, whole)); err != nil {
			t.Fatalf("%s: %v", kind, err)
		}
		for name := range whole {
			for what, change := range map[string]func(map[string]any){
				"missing":          func(m map[string]any) { delete(m, name) },
				"null":             func(m map[string]any) { m[name] = nil },
				"a list":           func(m map[string]any) { m[name] = []string{} },
				"in capitals":      func(m map[string]any) { m[strings.ToUpper(name)] = m[name]; delete(m, name) },
				"in capitals too":  func(m map[string]any) { m[strings.ToUpper(name)] = m[name] },
				"empty or nothing": func(m map[string]any) { m[name] = map[bool]any{true: 0, false: ""}[isNumber(m[name])] },
			} {
				c := maps.Clone(whole)
				change(c)
				if build(t, kind, encoded(t, c)) == nil {
					t.Errorf("%s: %s %s was accepted", kind, name, what)
				}
			}
		}
	}
}

func isNumber(v any) bool { _, ok := v.(int); return ok }

func TestAConfigurationThatIsNotExactlyRightIsRefused(t *testing.T) {
	for kind := range faces {
		whole := string(encoded(t, configured(t, kind)))
		for name, raw := range map[string]string{"nothing": "", "null": "null", "a list": "[]", "a repeated member": strings.Replace(whole, "{", `{"host":"127.0.0.1:9",`, 1), "data after it": whole + "{}",
			"cut short": whole[:len(whole)-1], "an unknown member": strings.Replace(whole, "{", `{"note":"SYNTHETIC-value",`, 1)} {
			if build(t, kind, []byte(raw)) == nil {
				t.Errorf("%s: %s was accepted", kind, name)
			}
		}
		for name, value := range map[string]any{"max_answer_bytes": -1, "synthetic": false, "host": "example.invalid"} {
			c := configured(t, kind)
			c[name] = value
			if build(t, kind, encoded(t, c)) == nil {
				t.Errorf("%s: %s = %v was accepted", kind, name, value)
			}
		}
	}
	// Numbers that would wrap to a small positive duration.
	for _, bad := range []struct {
		kind, name string
		value      int64
	}{{"slack", "timeout_ms", 18446744073710}, {"slack", "timeout_ms", -18446744073709}, {"webhook", "timeout_ms", 18446744073710}, {"webhook", "timeout_ms", -18446744073709},
		{"slack", "lookback_seconds", 18446744074}, {"slack", "lookback_seconds", -18446744073}} {
		c := configured(t, bad.kind)
		c[bad.name] = bad.value
		if build(t, bad.kind, encoded(t, c)) == nil {
			t.Errorf("%s: %s = %d was accepted", bad.kind, bad.name, bad.value)
		}
	}
}

func TestACredentialIsAFileThatHoldsSomething(t *testing.T) {
	for kind := range faces {
		for name := range configured(t, kind) {
			if !strings.HasSuffix(name, "_file") {
				continue
			}
			empty := filepath.Join(t.TempDir(), "SYNTHETIC-empty")
			if err := os.WriteFile(empty, []byte(" \n"), 0o600); err != nil {
				t.Fatal(err)
			}
			for _, path := range []string{empty, "/SYNTHETIC-nowhere", "SYNTHETIC-the-credential-itself"} {
				c := configured(t, kind)
				c[name] = path
				if build(t, kind, encoded(t, c)) == nil {
					t.Errorf("%s: %s = %s was accepted", kind, name, path)
				}
			}
		}
	}
}

func TestAnAbsenceIsDeclaredWholeOrNotAtAll(t *testing.T) {
	for name, c := range map[string]struct {
		absence string
		ok      bool
	}{"nothing declared": {`false`, true}, "all three": {`{"replay_window_seconds":300,"status_lag_seconds":5,"sole_sender":true}`, true}, "true": {`true`, false}, "an empty one": {`{}`, false},
		"no sole sender": {`{"replay_window_seconds":300,"status_lag_seconds":5}`, false}, "another sender": {`{"replay_window_seconds":300,"status_lag_seconds":5,"sole_sender":false}`, false},
		"one more": {`{"replay_window_seconds":300,"status_lag_seconds":5,"sole_sender":true,"note":1}`, false}, "no window": {`{"replay_window_seconds":0,"status_lag_seconds":5,"sole_sender":true}`, false},
		"a negative lag":    {`{"replay_window_seconds":300,"status_lag_seconds":-5,"sole_sender":true}`, false},
		"a window past any": {`{"replay_window_seconds":1152921504606846976,"status_lag_seconds":5,"sole_sender":true}`, false},
		"a lag past any":    {`{"replay_window_seconds":300,"status_lag_seconds":1152921504606846976,"sole_sender":true}`, false}} {
		cfg := configured(t, "webhook")
		cfg["absence"] = json.RawMessage(c.absence)
		if err := build(t, "webhook", encoded(t, cfg)); (err == nil) != c.ok {
			t.Errorf("%s: %v", name, err)
		}
	}
	horizon := func(absence string) int64 {
		cfg := configured(t, "webhook")
		cfg["absence"] = json.RawMessage(absence)
		c, err := handoffs.Builders()["webhook"](encoded(t, cfg), "ten_synthetic01", clock.NewManual(start))
		if err != nil {
			t.Fatal(err)
		}
		d, err := c.Describe(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		return d.InFlightHorizonSeconds
	}
	const five, six = `{"replay_window_seconds":300,"status_lag_seconds":5,"sole_sender":true}`, `{"replay_window_seconds":360,"status_lag_seconds":5,"sole_sender":true}`
	if none := horizon("false"); horizon(five) >= horizon(six) || horizon(six) >= none {
		t.Errorf("the horizons are %d, %d and, with nothing declared, %d", horizon(five), horizon(six), none)
	}
}
