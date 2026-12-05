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

// A798: the all-providers-down answer, the PROVIDER_UNAVAILABLE envelope, carries the optional `failovers` of the turn too, read as strictly as the success answer's. They reach the caller
// on the CompileError, as data for the log; the failure class is the same with or without them. An envelope whose failovers are not the contract's is not an envelope the core trusts: it
// is read as it is for any malformed envelope (a server status is UNAVAILABLE).

func downAnswer(t *testing.T, status int, body string) error {
	t.Helper()
	c := serve(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	})
	_, err := c.Compile(deadline(t), understanding.CompileRequest{CanonicalInput: json.RawMessage(input), PackRef: "fin@1.0.0"})
	return err
}

func envelopeWith(failovers string) string {
	return `{"error":{"code":"PROVIDER_UNAVAILABLE","message":"m","retryable":true,"correlation_id":"corr_4c21f9"},"failovers":` + failovers + `}`
}

func TestTheAllDownEnvelopeCarriesTheFailoversOnTheError(t *testing.T) {
	err := downAnswer(t, 502, envelopeWith(`[{"from_provider":"alpha","to_provider":"beta","reason":"TIMEOUT"},{"from_provider":"beta","to_provider":"gamma","reason":"PROVIDER_ERROR"}]`))
	ce, ok := err.(*understanding.CompileError)
	if !ok || ce.Failure != understanding.FailureProviderUnavailable {
		t.Fatalf("err %v, want PROVIDER_UNAVAILABLE", err)
	}
	want := []understanding.Failover{{FromProvider: "alpha", ToProvider: "beta", Reason: "TIMEOUT"}, {FromProvider: "beta", ToProvider: "gamma", Reason: "PROVIDER_ERROR"}}
	if !reflect.DeepEqual(ce.Failovers, want) {
		t.Errorf("failovers %v, want %v", ce.Failovers, want)
	}
}

func TestTheAllDownEnvelopeWithNoFailoversHasNone(t *testing.T) {
	err := downAnswer(t, 502, envelope("PROVIDER_UNAVAILABLE"))
	ce, ok := err.(*understanding.CompileError)
	if !ok || ce.Failure != understanding.FailureProviderUnavailable || len(ce.Failovers) != 0 {
		t.Fatalf("err %v, want PROVIDER_UNAVAILABLE and none", err)
	}
}

func TestAnEnvelopeWhoseFailoversAreNotTheContractsIsNotTrusted(t *testing.T) {
	cases := map[string]string{
		"null":                  envelopeWith(`null`),
		"an empty list":         envelopeWith(`[]`),
		"an unknown member":     envelopeWith(`[{"from_provider":"alpha","to_provider":"beta","reason":"TIMEOUT","text":"x"}]`),
		"a reason of three":     envelopeWith(`[{"from_provider":"alpha","to_provider":"beta","reason":"UNAVAILABLE"}]`),
		"a provider with space": envelopeWith(`[{"from_provider":"al pha","to_provider":"beta","reason":"TIMEOUT"}]`),
		"not an array":          envelopeWith(`{}`),
		"too many":              envelopeWith(`[` + strings.TrimSuffix(strings.Repeat(`{"from_provider":"alpha","to_provider":"beta","reason":"TIMEOUT"},`, 33), ",") + `]`),
	}
	for name, body := range cases {
		if err := downAnswer(t, 502, body); err == nil || failure(t, err) != understanding.FailureUnavailable {
			t.Errorf("%s: %v, want UNAVAILABLE", name, err)
		}
	}
}

// A831 (the Architect, 2 Dec 2026; interim, relayed; UND-08, INV-02): the consumer enforces what the schema says (errors.v2: `failovers` only beside the code PROVIDER_UNAVAILABLE). An
// envelope of any other code that carries the member is not the contract's, so it is not trusted in part: it is read as any malformed envelope is (a client status is MALFORMED, a server
// status is UNAVAILABLE), and no failover reaches the caller.
func TestAnEnvelopeOfAnotherCodeThatCarriesFailoversIsNotTrustedInPart(t *testing.T) {
	one := `[{"from_provider":"alpha","to_provider":"beta","reason":"TIMEOUT"}]`
	body := func(code string, retryable bool) string {
		r := "false"
		if retryable {
			r = "true"
		}
		return `{"error":{"code":"` + code + `","message":"m","retryable":` + r + `,"correlation_id":"corr_4c21f9"},"failovers":` + one + `}`
	}
	cases := []struct {
		name   string
		status int
		body   string
		want   understanding.Failure
	}{
		{"INPUT_INVALID on a client status", 422, body("INPUT_INVALID", false), understanding.FailureMalformed},
		{"INPUT_INVALID on a server status", 500, body("INPUT_INVALID", false), understanding.FailureUnavailable},
		{"DEPENDENCY_UNAVAILABLE", 503, body("DEPENDENCY_UNAVAILABLE", true), understanding.FailureUnavailable},
		{"an unrelated code on a client status", 400, body("SCHEMA_INVALID", false), understanding.FailureMalformed},
	}
	for _, c := range cases {
		err := downAnswer(t, c.status, c.body)
		ce, ok := err.(*understanding.CompileError)
		if !ok || ce.Failure != c.want || len(ce.Failovers) != 0 {
			t.Errorf("%s: err %v, want %s and no failovers", c.name, err, c.want)
		}
	}
}

func TestAnEnvelopeOfAnotherCodeWithNoFailoversIsReadAsBefore(t *testing.T) {
	err := downAnswer(t, 422, envelope("INPUT_INVALID"))
	if ce, ok := err.(*understanding.CompileError); !ok || ce.Failure != understanding.FailureInputInvalid {
		t.Fatalf("err %v, want INPUT_INVALID", err)
	}
}
