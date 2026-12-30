package opsclient_test

// UI-08, the console's decision on a held action reaches the ops process (REQ-TRU-017, REQ-SEC-001; INV-03, INV-12, INV-17; AGENT-08; A2305, A2381; O9 of docs#485): one POST, the person's own token for that
// exact decision, the four members the route takes and no tenant, person or flag; the answer is read against a closed set and anything else is unavailable. It never retries. SYNTHETIC.

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/console/opsclient"
)

var heldVer = "h" + strings.Repeat("a", 64)

func heldReq(decision, reason, observed string) opsclient.HeldRequest {
	return opsclient.HeldRequest{Ref: "inv_01A", Version: heldVer, Decision: decision, Reason: reason, Observed: observed}
}

const heldDecided = `{"held":"decided","hold_ref":"hld_01A","decision":"REFUSE","event_id":"evt_01ABC","decided_at":"2026-12-25T10:00:01.5Z","fresh_decision":false}`

func TestADecisionIsOnePostWithTheFourMembersAndTheTokenOfTheDecision(t *testing.T) {
	w := newWorld(t)
	w.f.body = heldDecided
	a, err := w.client.HeldDecide(t.Context(), "aaa.bbb.ccc", heldReq("REFUSE", "the branch confirms it", ""))
	if err != nil || !a.Decided || a.Decision != "REFUSE" || a.FreshDecision || a.DecidedAt.Format(time.RFC3339Nano) != "2026-12-25T10:00:01.5Z" {
		t.Fatalf("%+v %v", a, err)
	}
	c := w.f.got()
	if len(c) != 1 || c[0].method != "POST" || c[0].path != "/v1/ops/tenants/"+tenant+"/actions/inv_01A/hold-decision" || c[0].auth != "Bearer aaa.bbb.ccc" || c[0].ctype != "application/json" {
		t.Fatalf("%+v", c)
	}
	var body map[string]any
	if err := json.Unmarshal([]byte(c[0].body), &body); err != nil || len(body) != 4 || body["hold_version"] != heldVer || body["decision"] != "REFUSE" || body["reason"] != "the branch confirms it" || body["observed"] != nil {
		t.Errorf("the body is %s", c[0].body)
	}
	for _, k := range []string{"tenant_id", "tenant", "operator", "person", "allowed"} {
		if strings.Contains(c[0].body, k) {
			t.Errorf("the body names %s", k)
		}
	}
}

func TestARecheckSendsNoWordsAndARecordedOutcomeSendsWhatTheOperatorSaw(t *testing.T) {
	w := newWorld(t)
	w.f.body = strings.Replace(heldDecided, `"REFUSE"`, `"RECHECK"`, 1)
	if _, err := w.client.HeldDecide(t.Context(), "aaa.bbb.ccc", heldReq("RECHECK", "", "")); err != nil {
		t.Fatal(err)
	}
	w.f.body = strings.Replace(heldDecided, `"REFUSE"`, `"RECORD_OUTCOME"`, 1)
	if _, err := w.client.HeldDecide(t.Context(), "aaa.bbb.ccc", heldReq("RECORD_OUTCOME", "the statement shows it", "HAPPENED")); err != nil {
		t.Fatal(err)
	}
	c := w.f.got()
	if len(c) != 2 || !strings.Contains(c[0].body, `"reason":null`) || !strings.Contains(c[0].body, `"observed":null`) || !strings.Contains(c[1].body, `"observed":"HAPPENED"`) {
		t.Errorf("%+v", c)
	}
}

func TestAnOverrideIsAnApprovalAndTheAnswerSaysAFreshDecisionFollows(t *testing.T) { // INV-03, INV-17: nothing is sent by it
	w := newWorld(t)
	w.f.body = strings.Replace(strings.Replace(heldDecided, `"REFUSE"`, `"OVERRIDE"`, 1), `"fresh_decision":false`, `"fresh_decision":true`, 1)
	a, err := w.client.HeldDecide(t.Context(), "aaa.bbb.ccc", heldReq("OVERRIDE", "the person is verified", ""))
	if err != nil || !a.Decided || !a.FreshDecision {
		t.Fatalf("%+v %v", a, err)
	}
}

func TestEachAnswerOfTheHoldRouteIsOneClosedCodeAndAnythingElseIsUnavailable(t *testing.T) {
	for name, c := range map[string]struct {
		status int
		body   string
		code   string
		fault  bool
	}{
		"not permitted":         {403, `{"error":"refused","code":"NOT_PERMITTED","reason":"x"}`, "NOT_PERMITTED", false},
		"step up":               {403, `{"error":"refused","code":"STEP_UP_REQUIRED","reason":"x"}`, "STEP_UP_REQUIRED", false},
		"another decision":      {403, `{"error":"refused","code":"TOKEN_NOT_FOR_REQUEST","reason":"x"}`, "TOKEN_NOT_FOR_REQUEST", false},
		"replayed":              {409, `{"error":"refused","code":"TOKEN_REPLAYED","reason":"x"}`, "TOKEN_REPLAYED", false},
		"stale":                 {409, `{"error":"refused","code":"STATE_CHANGED","reason":"x"}`, "STATE_CHANGED", false},
		"expired":               {409, `{"error":"refused","code":"HOLD_EXPIRED","reason":"x"}`, "HOLD_EXPIRED", false},
		"decided":               {409, `{"error":"refused","code":"ALREADY_DECIDED","reason":"x"}`, "ALREADY_DECIDED", false},
		"not allowed":           {409, `{"error":"refused","code":"NOT_ALLOWED","reason":"x"}`, "NOT_ALLOWED", false},
		"words":                 {422, `{"error":"refused","code":"REASON_REFUSED","reason":"x"}`, "REASON_REFUSED", false},
		"not found":             {404, `{"error":"not_found"}`, "NOT_HELD", false},
		"token refused":         {401, `{"error":"not_authenticated"}`, "NOT_PERMITTED", false},
		"a fault":               {500, `{"error":"internal"}`, "", true},
		"an unknown code":       {409, `{"error":"refused","code":"SOMETHING","reason":"x"}`, "", true},
		"a held code on a 403":  {403, `{"error":"refused","code":"STATE_CHANGED","reason":"x"}`, "", true},
		"a token code on a 422": {422, `{"error":"refused","code":"TOKEN_REPLAYED","reason":"x"}`, "TOKEN_REPLAYED", false},
		"a code on a 404":       {404, `{"error":"refused","code":"NOT_PERMITTED"}`, "", true},
		"a refusal on a 200":    {200, `{"error":"refused","code":"NOT_PERMITTED","reason":"x"}`, "", true},
		"success, extra member": {200, strings.Replace(heldDecided, `}`, `,"x":1}`, 1), "", true},
		"success, not decided":  {200, strings.Replace(heldDecided, `"decided"`, `"queued"`, 1), "", true},
		"success, no event":     {200, strings.Replace(heldDecided, `"event_id":"evt_01ABC",`, ``, 1), "", true},
		"success, no hold":      {200, strings.Replace(heldDecided, `hld_01A`, `inv_01A`, 1), "", true}, // the answer names the hold (hld_), not the action
		"success, bad hold":     {200, strings.Replace(heldDecided, `hld_01A`, `hld_01A/../x`, 1), "", true},
		"success, another kind": {200, strings.Replace(heldDecided, `"REFUSE"`, `"OVERRIDE"`, 1), "", true},
		"success, a bad time":   {200, strings.Replace(heldDecided, `2026-12-25T10:00:01.5Z`, `yesterday`, 1), "", true},
	} {
		w := newWorld(t)
		w.f.status, w.f.body = c.status, c.body
		a, err := w.client.HeldDecide(t.Context(), "aaa.bbb.ccc", heldReq("REFUSE", "words", ""))
		if c.fault {
			if err == nil {
				t.Errorf("%s: %+v", name, a)
			}
			continue
		}
		if err != nil || a.Decided || a.RefusedCode != c.code {
			t.Errorf("%s: %+v %v, want %s", name, a, err, c.code)
		}
	}
}

func TestADecisionThatIsNotOneIsNeverSent(t *testing.T) { // AGENT-08, AGENT-13
	w := newWorld(t)
	for name, c := range map[string]struct {
		tok string
		r   opsclient.HeldRequest
	}{
		"a token that is no token":  {"x", heldReq("REFUSE", "w", "")},
		"a ref that is a path":      {"aaa.bbb.ccc", opsclient.HeldRequest{Ref: "inv_01A/../x", Version: heldVer, Decision: "REFUSE", Reason: "w"}},
		"a version that is no hold": {"aaa.bbb.ccc", opsclient.HeldRequest{Ref: "inv_01A", Version: "v1", Decision: "REFUSE", Reason: "w"}},
		"a decision that is none":   {"aaa.bbb.ccc", heldReq("APPROVE", "w", "")},
		"words on a recheck":        {"aaa.bbb.ccc", heldReq("RECHECK", "w", "")},
		"no words on a refusal":     {"aaa.bbb.ccc", heldReq("REFUSE", "", "")},
		"a saw on a refusal":        {"aaa.bbb.ccc", heldReq("REFUSE", "w", "HAPPENED")},
		"a record with no saw":      {"aaa.bbb.ccc", heldReq("RECORD_OUTCOME", "w", "")},
		"a saw that is no word":     {"aaa.bbb.ccc", heldReq("RECORD_OUTCOME", "w", "MAYBE")},
	} {
		if _, err := w.client.HeldDecide(t.Context(), c.tok, c.r); err == nil {
			t.Errorf("%s: sent", name)
		}
	}
	if len(w.f.got()) != 0 {
		t.Error("the ops process was called for input that is not valid")
	}
}

func TestADecisionWhoseAnswerIsLostIsNeverSentAgain(t *testing.T) { // AGENT-08
	w := newWorld(t)
	w.f.status, w.f.body = 502, `bad gateway`
	if _, err := w.client.HeldDecide(t.Context(), "aaa.bbb.ccc", heldReq("REFUSE", "w", "")); err == nil {
		t.Fatal("a 502 was an answer")
	}
	if n := len(w.f.got()); n != 1 {
		t.Errorf("%d calls for one decision", n)
	}
}
