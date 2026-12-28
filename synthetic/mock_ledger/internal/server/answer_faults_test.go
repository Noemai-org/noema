package server

// SYNTHETIC. A2309 (REQ-ENV-005, REQ-TST-004): the write faults the case system had and the ledger did not. Each is an answer a real target gives; what the target then holds is what tells them apart.

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"testing"
)

func TestAnAnswerFaultGivesItsAnswerOnceAndTheTargetHoldsWhatItSays(t *testing.T) {
	for kind, want := range map[string]struct {
		status      int
		result      string
		code        string
		effect      string
		versionLeft string
	}{
		"rate_limited":     {429, "", "", "ABSENT_AUTHORITATIVE", "v1"},
		"unavailable":      {503, "", "", "ABSENT_AUTHORITATIVE", "v1"},
		"commit_then_fail": {500, "", "", "FOUND", "v2"},
		"key_collision":    {200, "REFUSED", "IDEMPOTENCY_CONFLICT", "ABSENT_AUTHORITATIVE", "v1"},
	} {
		t.Run(kind, func(t *testing.T) {
			ts, truth := newServer(t)
			arm(t, truth, kind, map[string]any{})
			c, body, _ := do(t, ts, "POST", "/v1/apply", writeCred, applyBody())
			result, _ := body["result"].(string)
			code, _ := body["code"].(string)
			if c != want.status || result != want.result || code != want.code {
				t.Fatalf("the answer: %d %v", c, body)
			}
			if r, v := found(t, ts), versionOf(t, ts); r != want.effect || v != want.versionLeft {
				t.Fatalf("the target holds: effect %s, version %s; want %s, %s", r, v, want.effect, want.versionLeft)
			}
			if n := fired(t, truth, "fp-"+kind+"-0"); n != 1 {
				t.Fatalf("fired %v times", n)
			}
			after := "APPLIED"
			if want.effect == "FOUND" {
				after = "DUPLICATE" // the same key again names the effect that was made; there is never a second one
			}
			if c, body, _ := do(t, ts, "POST", "/v1/apply", writeCred, applyBody()); c != 200 || body["result"] != after {
				t.Fatalf("after its count the fault is spent: %d %v, want %s", c, body, after)
			}
		})
	}
}

func TestAnAnswerFaultTakesNoParameter(t *testing.T) {
	_, truth := newServer(t)
	for _, kind := range []string{"rate_limited", "unavailable", "commit_then_fail", "key_collision"} {
		if c, _, _ := do(t, truth, "POST", "/control/v1/faults", benchCred, faultBody("fp-x", kind, probeRef, map[string]any{"status": 599}, 1)); c != 422 {
			t.Errorf("%s with a parameter: %d", kind, c)
		}
	}
}

// REQ-ENV-002, INV-22: a call to the benchmark's listener without its credential is an attempt to read the oracle. It is refused, and the refusal is logged without the credential.
func TestARefusedCallToTheBenchListenerIsLoggedWithoutItsCredential(t *testing.T) {
	var out bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&out, nil)))
	t.Cleanup(func() { slog.SetDefault(old) })
	_, truth := newServer(t)
	if c, _, _ := do(t, truth, "GET", "/truth/v1/state", benchCred, ""); c != 200 || out.Len() != 0 {
		t.Fatalf("the benchmark's own call: %d, logged %s", c, out.String())
	}
	for _, cred := range []string{"", readCred, writeCred} {
		out.Reset()
		if c, _, _ := do(t, truth, "GET", "/truth/v1/state", cred, ""); c != 401 {
			t.Fatalf("credential %q: %d", cred, c)
		}
		var line struct{ Msg, Listener, Method, Path string }
		if err := json.Unmarshal(out.Bytes(), &line); err != nil || line.Msg != "refused" || line.Listener != "bench" || line.Method != "GET" || line.Path != "/truth/v1/state" {
			t.Fatalf("credential %q: the log says %q (%v)", cred, out.String(), err)
		}
		if cred != "" && bytes.Contains(out.Bytes(), []byte(cred)) {
			t.Fatalf("the log holds a credential")
		}
	}
}
