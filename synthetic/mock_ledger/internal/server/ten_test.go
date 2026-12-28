package server

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

// Noema's own checks of a write target, TEN-03 and TEN-04 (PERD §34.5 [REC], plan task ENV-14), on the POC's write target. Moved here from the retired case system (EXE-16, A2307 to A2310). SYNTHETIC.
// Each prints one TEN_RESULT line, which a workflow greps with pass=true (A274). The ledger's faults are armed one by one and take no seed, so both lines say none.

func tenResult(t *testing.T, id, seed string) {
	t.Helper()
	t.Logf("TEN_RESULT id=%s seed=%s pass=%t", id, seed, !t.Failed())
}

// state is what the target holds, as the benchmark's truth view tells it.
func state(t *testing.T, truth *httptest.Server) map[string]any {
	t.Helper()
	c, b, _ := do(t, truth, "GET", "/truth/v1/state", benchCred, "")
	if c != 200 || b["records"] == nil {
		t.Fatalf("truth: %d %v", c, b)
	}
	return map[string]any{"records": b["records"], "effects": b["effects"]}
}

// TEN-03 (REQ-ENV-008, INV-27): every read of a record carries a version token, and a write that names a stale one is refused and changes nothing at all.
func TestTEN03EveryReadCarriesATokenAndAStaleWriteChangesNothing(t *testing.T) {
	defer tenResult(t, "TEN-03", "none")
	ts, truth := newServer(t)
	for _, id := range []string{"ENT-1001", "ENT-1002", "ENT-1003"} {
		if c, b, _ := do(t, ts, "GET", "/v1/records/fin.transaction:"+id+"?tenant_id="+tenant, readCred, ""); c != 200 || b["version_token"] != "v1" {
			t.Errorf("%s: %d, version token %v", id, c, b["version_token"])
		}
	}
	before := state(t, truth)
	stale := strings.Replace(applyBody(), `"expected_version":"v1"`, `"expected_version":"v9"`, 1)
	if c, b, _ := do(t, ts, "POST", "/v1/apply", writeCred, stale); c != 200 || b["result"] != "VERSION_CONFLICT" || b["current_version"] != "v1" {
		t.Fatalf("a stale expected version must be refused: %d %v", c, b)
	}
	if after := state(t, truth); !reflect.DeepEqual(before, after) {
		t.Fatalf("a refused stale write changed the state: %v -> %v", before, after)
	}
	if c, b, _ := do(t, ts, "POST", "/v1/apply", writeCred, applyBody()); c != 200 || b["result"] != "APPLIED" || versionOf(t, ts) != "v2" {
		t.Fatalf("a landed write carries a new token: %d %v", c, b)
	}
}

// TEN-04 (REQ-ENV-008, REQ-ENV-004, INV-07, EC-E02): a write committed with its answer lost is found by its idempotency key, through both lost-answer faults, and the same steps give the same state.
func TestTEN04ACommittedWriteWithALostAnswerIsFoundByKey(t *testing.T) {
	defer tenResult(t, "TEN-04", "none")
	for _, kind := range []string{"commit_then_drop", "commit_then_fail"} {
		t.Run(kind, func(t *testing.T) {
			var states [2]map[string]any
			for run := range states {
				ts, truth := newServer(t)
				arm(t, truth, kind, map[string]any{})
				req, _ := http.NewRequest("POST", ts.URL+"/v1/apply", strings.NewReader(applyBody()))
				req.Header.Set("Authorization", "Bearer "+writeCred)
				if resp, err := http.DefaultClient.Do(req); err == nil {
					_ = resp.Body.Close() // nothing is read from it: only its status matters
					if resp.StatusCode < 500 {
						t.Fatalf("the answer must be lost: %d", resp.StatusCode)
					}
				}
				c, b, _ := do(t, ts, "GET", effectPath(probeRef), readCred, "")
				if c != 200 || b["result"] != "FOUND" {
					t.Fatalf("the effect must be found by its key: %d %v", c, b)
				}
				first := refOf(b["effect"])
				if c, b, _ = do(t, ts, "POST", "/v1/apply", writeCred, applyBody()); c != 200 || b["result"] != "DUPLICATE" || refOf(b["existing"]) != first || first == "" {
					t.Fatalf("the same key gives the committed effect again: %d %v", c, b)
				}
				states[run] = state(t, truth)
				if n := len(states[run]["effects"].([]any)); n != 1 {
					t.Fatalf("%d effects, want exactly one", n)
				}
			}
			if !reflect.DeepEqual(states[0], states[1]) {
				t.Fatalf("the same steps must give the same state: %v vs %v", states[0], states[1])
			}
		})
	}
}
