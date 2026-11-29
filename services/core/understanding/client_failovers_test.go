package understanding_test

// UND-08 (A790; REQ-INT-002, PUS-04; INV-02, INV-29, AGENT-09): the compile answer may carry an optional `failovers` member: a list of `{from_provider, to_provider, reason}` of the turn, ids and
// codes only. The core reads it as strictly as the rest of the answer; any other member, a null, a wrong shape, a reason outside the Record's three or more than 32 entries makes the whole answer
// MALFORMED, because an answer that is not the contract's is not trusted in part. The failovers decide nothing. All data is SYNTHETIC.

import (
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/understanding"
)

const answerBase = `"intent_object":{"a":1},"canonical_input":{"b":2}`

func answerOf(t *testing.T, body string) (understanding.Compiled, error) {
	t.Helper()
	c := serve(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(body)) })
	return c.Compile(deadline(t), understanding.CompileRequest{CanonicalInput: json.RawMessage(input), PackRef: "fin@1.0.0"})
}

func TestTheFailoversOfTheTurnAreReadInOrder(t *testing.T) {
	out, err := answerOf(t, `{`+answerBase+`,"failovers":[{"from_provider":"alpha","to_provider":"beta","reason":"TIMEOUT"},{"from_provider":"beta","to_provider":"gamma","reason":"REFUSED_REPLY"},{"from_provider":"gamma","to_provider":"alpha","reason":"PROVIDER_ERROR"}]}`)
	want := []understanding.Failover{{"alpha", "beta", "TIMEOUT"}, {"beta", "gamma", "REFUSED_REPLY"}, {"gamma", "alpha", "PROVIDER_ERROR"}}
	if err != nil || !reflect.DeepEqual(out.Failovers, want) || string(out.IntentObject) != `{"a":1}` || string(out.CanonicalInput) != `{"b":2}` {
		t.Fatalf("out %+v err %v, want failovers %v and both objects as before", out, err, want)
	}
}

func TestAnAnswerWithNoFailoversMemberHasNone(t *testing.T) {
	out, err := answerOf(t, `{`+answerBase+`}`)
	if err != nil || len(out.Failovers) != 0 {
		t.Fatalf("out %+v err %v", out, err)
	}
}

func TestAnAnswerWhoseFailoversAreNotTheContractsIsMalformed(t *testing.T) {
	one := func(m string) string { return `{` + answerBase + `,"failovers":[` + m + `]}` }
	many := strings.TrimSuffix(strings.Repeat(`{"from_provider":"alpha","to_provider":"beta","reason":"TIMEOUT"},`, 33), ",")
	cases := map[string]string{
		"null":                         `{` + answerBase + `,"failovers":null}`,
		"not an array":                 `{` + answerBase + `,"failovers":{}}`,
		"an entry that is a string":    one(`"alpha"`),
		"an unknown member":            one(`{"from_provider":"alpha","to_provider":"beta","reason":"TIMEOUT","text":"x"}`),
		"a missing member":             one(`{"from_provider":"alpha","to_provider":"beta"}`),
		"a reason outside the three":   one(`{"from_provider":"alpha","to_provider":"beta","reason":"UNAVAILABLE"}`),
		"a lower-case reason":          one(`{"from_provider":"alpha","to_provider":"beta","reason":"timeout"}`),
		"an empty provider":            one(`{"from_provider":"","to_provider":"beta","reason":"TIMEOUT"}`),
		"a provider with a space":      one(`{"from_provider":"al pha","to_provider":"beta","reason":"TIMEOUT"}`),
		"a provider too long":          one(`{"from_provider":"` + strings.Repeat("a", 65) + `","to_provider":"beta","reason":"TIMEOUT"}`),
		"an empty next provider":       one(`{"from_provider":"alpha","to_provider":"","reason":"TIMEOUT"}`),
		"a next provider with a space": one(`{"from_provider":"alpha","to_provider":"be ta","reason":"TIMEOUT"}`),
		"four members":                 `{` + answerBase + `,"failovers":[],"extra":[]}`,
		"a repeated member":            one(`{"from_provider":"alpha","from_provider":"alpha","to_provider":"beta","reason":"TIMEOUT"}`),
		"too many entries":             `{` + answerBase + `,"failovers":[` + many + `]}`,
		"another third member":         `{` + answerBase + `,"extra":[]}`,
		"failovers twice":              `{` + answerBase + `,"failovers":[],"failovers":[]}`,
	}
	for name, body := range cases {
		if _, err := answerOf(t, body); err == nil || failure(t, err) != understanding.FailureMalformed {
			t.Errorf("%s: %v, want MALFORMED", name, err)
		}
	}
}

func TestThirtyTwoFailoversAreTheMostAnAnswerMayCarry(t *testing.T) {
	entries := strings.TrimSuffix(strings.Repeat(`{"from_provider":"alpha","to_provider":"beta","reason":"TIMEOUT"},`, 32), ",")
	out, err := answerOf(t, `{`+answerBase+`,"failovers":[`+entries+`]}`)
	if err != nil || len(out.Failovers) != 32 {
		t.Fatalf("%d failovers, err %v", len(out.Failovers), err)
	}
}
