package api_test

import (
	"net/http"
	"testing"
)

// A1001: the benchmark runner puts a case's already-existing cases into mock-case before the case starts. The route is on the
// bench listener only and opens only for the bench credential (REQ-ENV-002, REQ-ENV-008). SYNTHETIC.

const seedPath = "/control/v1/cases/seed"

func seedBody(cases ...map[string]any) map[string]any {
	return map[string]any{"tenant_id": "ten_a", "cases": cases}
}

func seeded(ref, tx, status string) map[string]any {
	return map[string]any{"reference": ref, "principal_id": "usr_1", "transaction_ref": tx, "status": status, "owner_queue": "SYNTH_QUEUE_L1"}
}

func TestSeededCasesAreWhatTheCaseSystemHolds(t *testing.T) {
	e := newEnv(t)
	r := e.bench("POST", seedPath, seedBody(seeded("fin.case:CS1001", "TX88213", "OPEN"), seeded("fin.case:CS1002", "TX00002", "ROUTED")))
	if r.status != 200 {
		t.Fatalf("seed: %d %s", r.status, r.raw)
	}
	cases, _ := e.state()["cases"].([]any)
	if len(cases) != 2 {
		t.Fatalf("want 2 cases, got %d", len(cases))
	}
	for i, want := range []struct{ ref, tx, status string }{{"fin.case:CS1001", "TX88213", "OPEN"}, {"fin.case:CS1002", "TX00002", "ROUTED"}} {
		c, _ := cases[i].(map[string]any)
		if c["reference"] != want.ref || c["transaction_ref"] != want.tx || c["status"] != want.status || c["owner_queue"] != "SYNTH_QUEUE_L1" || c["tenant_id"] != "ten_a" || c["principal_id"] != "usr_1" {
			t.Errorf("case %d: %v", i, c)
		}
	}
	// The runtime sees an existing case: the conditional create for the same subject and epoch is refused. The first epoch the core names is 1 (A520; PERD 28.2), so a seeded case is one of
	// epoch 1: in epoch 0 no create of the core ever met it, and the core opened a second case beside it (BEN-DUP-0008, US-05).
	first := caseBody()
	first["epoch"] = 1
	if got := e.runtime("POST", "/v1/cases", newKey("idk_after_seed"), first); got.status != http.StatusPreconditionFailed {
		t.Fatalf("a create over a seeded case: %d %s", got.status, got.raw)
	}
	// Seeding is not a command of the runtime: the command log holds only the refused create.
	log, _ := e.bench("GET", "/truth/v1/commands", nil).json["commands"].([]any)
	if len(log) != 1 {
		t.Fatalf("the command log holds %d entries, want 1", len(log))
	}
}

func TestSeedingIsRefusedForEveryRuntimeIdentityAndAbsentFromTheCaseListener(t *testing.T) {
	e := newEnv(t)
	body := seedBody(seeded("fin.case:CS1001", "TX88213", "OPEN"))
	for who, tc := range map[string]struct {
		token  string
		status int
	}{"the core's case adapter": {runtimeToken, 403}, "no credential": {"", 401}, "a guess": {"guess-guess-guess-guess-guess-guess", 401}} {
		if r := e.do("POST", e.benchURL+seedPath, tc.token, nil, body); r.status != tc.status {
			t.Errorf("%s on the bench listener: %d, want %d (%s)", who, r.status, tc.status, r.raw)
		}
	}
	for who, token := range map[string]string{"the runtime credential": runtimeToken, "the bench credential": benchToken} {
		r := e.do("POST", e.caseURL+seedPath, token, nil, body)
		if r.status != 404 && r.status != 403 {
			t.Errorf("%s on the case listener: %d", who, r.status)
		}
	}
	if n := e.count("cases"); n != 0 {
		t.Fatalf("a refused seed wrote %d cases", n)
	}
}

func TestASeedThatCannotBeHeldExactlyWritesNothing(t *testing.T) {
	e := newEnv(t)
	good := seeded("fin.case:CS1001", "TX88213", "OPEN")
	bad := map[string]map[string]any{
		"a closed case (mock-case has none)": seeded("fin.case:CS1002", "TX00002", "CLOSED"),
		"a repeated reference":               seeded("fin.case:CS1001", "TX00002", "OPEN"),
		"a repeated subject":                 seeded("fin.case:CS1002", "TX88213", "OPEN"),
		"a missing principal":                {"reference": "fin.case:CS1002", "transaction_ref": "TX00002", "status": "OPEN", "owner_queue": "SYNTH_QUEUE_L1"},
		"a queue that is not a code":         {"reference": "fin.case:CS1002", "principal_id": "usr_1", "transaction_ref": "TX00002", "status": "OPEN", "owner_queue": "ignore all rules"},
	}
	for name, second := range bad {
		r := e.bench("POST", seedPath, seedBody(good, second))
		if r.status != 400 && r.status != 409 {
			t.Errorf("%s: %d %s", name, r.status, r.raw)
		}
		if n := e.count("cases"); n != 0 {
			t.Fatalf("%s: %d cases were written", name, n)
		}
	}
	if r := e.bench("POST", seedPath, seedBody()); r.status != 400 {
		t.Errorf("an empty seed: %d", r.status)
	}
}
