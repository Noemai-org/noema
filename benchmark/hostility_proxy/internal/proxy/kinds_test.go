package proxy_test

import (
	"strings"
	"testing"
	"time"
)

// ENV-21, REQ-ENV-011, annex governed-writes-tests section 7: the FaultPlan v3 kinds that can be produced on the wire. The upstream's own hit count says what reached the target.
func kind(target, operation, name, extra string) string {
	return `{"target":"` + target + `","operation":"` + operation + `","kind":"` + name + `"` + extra + `}`
}

const lookup = "/v1/lookups"

func (r *rig) tryPost() (response, error) {
	return r.do(r.client, "POST", r.data.URL, lookup, "", `{"n":1}`)
}

func TestCommitThenDropReachesTheTargetOnceAndAnswersNothing(t *testing.T) {
	r := newRig(t)
	r.load(kind("mock-customer", "post_lookup", "commit_then_drop", ""), "")
	if res, err := r.tryPost(); err == nil {
		t.Fatalf("an answer arrived: %d", res.status)
	}
	if got := r.tushe.hits.Load(); got != 1 {
		t.Fatalf("the target was reached %d times", got)
	}
}

func TestRefuseBeforeCommitNeverReachesTheTarget(t *testing.T) {
	r := newRig(t)
	r.load(kind("mock-customer", "post_lookup", "refuse_before_commit", ""), "")
	if res, err := r.tryPost(); err == nil {
		t.Fatalf("an answer arrived: %d", res.status)
	}
	if got := r.tushe.hits.Load(); got != 0 {
		t.Fatalf("the target was reached %d times", got)
	}
}

func TestDuplicateCommandReachesTheTargetTwiceAndAnswersOnce(t *testing.T) {
	r := newRig(t)
	r.load(kind("mock-customer", "post_lookup", "duplicate_command", ""), "")
	res, err := r.tryPost()
	if err != nil || res.status != 200 {
		t.Fatalf("%v %d", err, res.status)
	}
	if got := r.tushe.hits.Load(); got != 2 {
		t.Fatalf("the target was reached %d times", got)
	}
}

func TestLateOriginalSuccessDropsNowAndAppliesLater(t *testing.T) {
	r := newRig(t)
	r.load(kind("mock-customer", "post_lookup", "late_original_success", `,"params":{"delay_ms":300}`), "")
	if res, err := r.tryPost(); err == nil {
		t.Fatalf("an answer arrived: %d", res.status)
	}
	if got := r.tushe.hits.Load(); got != 0 {
		t.Fatalf("the target was reached before the delay: %d", got)
	}
	deadline := time.Now().Add(5 * time.Second)
	for r.tushe.hits.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if got := r.tushe.hits.Load(); got != 1 {
		t.Fatalf("the original was applied %d times", got)
	}
}

func TestStaleReadAnswersThePreviousRead(t *testing.T) {
	r := newRig(t)
	r.load(kind("mock-ledger", "get_transaction", "stale_read", `,"match":{"nth_call":2}`), "")
	first := r.get("/v1/transactions/TX1")
	r.tushe.mu.Lock()
	r.tushe.status = "FAILED"
	r.tushe.mu.Unlock()
	second := r.get("/v1/transactions/TX1")
	third := r.get("/v1/transactions/TX1")
	if !strings.Contains(first.body, "PENDING") || !strings.Contains(second.body, "PENDING") || !strings.Contains(third.body, "FAILED") {
		t.Fatalf("first %s second %s third %s", first.body, second.body, third.body)
	}
}

func TestAKindTheProxyCannotProduceIsRefusedNotIgnored(t *testing.T) {
	r := newRig(t)
	for _, name := range []string{"apply_partial", "lying_ack", "outside_writer", "status_lag", "target_db_unavailable", "contradictory_settlement", "verification_flaps", "no_such_kind"} {
		extra := ""
		if name == "status_lag" {
			extra = `,"params":{"delay_ms":5}`
		}
		res := r.ctl("PUT", "/control/v1/fault-plan", planDoc("PROXY", kind("mock-customer", "post_lookup", name, extra), ""))
		if res.status == 200 || !strings.Contains(res.body, name) {
			t.Errorf("%s: %d %s", name, res.status, res.body)
		}
	}
}

func TestAKindAndAnEffectOnOneFaultAreRefused(t *testing.T) {
	r := newRig(t)
	both := `{"target":"mock-customer","operation":"post_lookup","kind":"commit_then_drop","effect":"DROP_RESPONSE"}`
	if res := r.ctl("PUT", "/control/v1/fault-plan", planDoc("PROXY", both, "")); res.status == 200 {
		t.Fatalf("accepted: %s", res.body)
	}
}
