package sourceread_test

// EVD-07 slice 1 (A1766, A1800; design note in status/EVD-07.md, noema#1606): the value-type invariants of the generic evidence port. REQ-CTX-001, REQ-CTX-002, REQ-CTX-004, REQ-CTX-008;
// INV-12 (a scope names a tenant and a principal), INV-19 (an answer that breaks a reader rule is MALFORMED, so UNKNOWN; an empty Answer is never a reading), AGENT-09 (what the target
// says is data, checked in the core and never trusted). All data is SYNTHETIC.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/sourceread"
)

const subject = "acme.thing:T1"

var (
	hash = "sha256:" + strings.Repeat("ab", 32)
	prov = sourceread.Provenance{RawHash: hash, DataSource: "stand-in", Synthetic: true}
	at   = time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC) // SYNTHETIC
)

func request(fills ...string) sourceread.Request {
	return sourceread.Request{Target: sourceread.Target{Source: "src.one", ResourceKind: "acme.thing"}, SubjectRef: subject, Fills: fills}
}

func obs(source string) sourceread.Observation {
	return sourceread.Observation{Source: source, RecordRef: subject, EffectiveAt: at, Final: true, Complete: true, Payload: json.RawMessage(`{"state":"DONE"}`)}
}

func answer(o ...sourceread.Observation) sourceread.Answer {
	return sourceread.Answer{Provenance: prov, Observations: o}
}

// failure says the error is the port's ReadError with the given failure.
func failure(err error, want sourceread.ReadFailure) bool {
	re := sourceread.ErrorOf(err)
	return re != nil && re.Failure == want
}

func TestAnAnswerThatFillsEverySourceOnceForTheSubjectHolds(t *testing.T) { // A1250: one read, two observations
	if err := sourceread.Check(request("src.one"), answer(obs("src.one"))); err != nil {
		t.Errorf("one fill: %v", err)
	}
	if err := sourceread.Check(request("src.one", "src.two"), answer(obs("src.two"), obs("src.one"))); err != nil {
		t.Errorf("two fills in another order: %v", err)
	}
	// Final and Complete are the connector's own judgement and the status function's to read (A1800 answer 5): the port holds the answer either way.
	o := obs("src.one")
	o.Final, o.Complete = false, false
	if err := sourceread.Check(request("src.one"), answer(o)); err != nil {
		t.Errorf("a non-final, incomplete observation is still a well-formed answer: %v", err)
	}
}

func TestAnAnswerThatBreaksAReaderRuleIsMalformedAsAWhole(t *testing.T) { // INV-19; A1800 answer 6
	two := request("src.one", "src.two")
	other := obs("src.two")
	other.RecordRef = "acme.thing:T2"
	whole := obs("src.two")
	whole.RecordRef = "T1"
	cases := map[string]struct {
		req sourceread.Request
		ans sourceread.Answer
	}{
		"an empty answer":                        {two, answer()},
		"an empty answer to one fill":            {request("src.one"), sourceread.Answer{}},
		"a missing fill":                         {two, answer(obs("src.one"))},
		"an extra source":                        {two, answer(obs("src.one"), obs("src.two"), obs("src.three"))},
		"a source not asked for":                 {two, answer(obs("src.one"), obs("src.three"))},
		"a repeated source (a correction row)":   {two, answer(obs("src.one"), obs("src.one"))},
		"a repeated source and a missing one":    {two, answer(obs("src.one"), obs("src.one"), obs("src.two"))},
		"a record of another subject":            {two, answer(obs("src.one"), other)},
		"a record ref that is not the whole ref": {two, answer(obs("src.one"), whole)},
		"no payload":                             {two, answer(obs("src.one"), withPayload(obs("src.two"), ""))},
		"a payload that is an array":             {two, answer(obs("src.one"), withPayload(obs("src.two"), `[{"a":1}]`))},
		"a payload that is null":                 {two, answer(obs("src.one"), withPayload(obs("src.two"), `null`))},
		"a payload that is a string":             {two, answer(obs("src.one"), withPayload(obs("src.two"), `"{}"`))},
		"two objects in one payload":             {two, answer(obs("src.one"), withPayload(obs("src.two"), `{"a":1}{"b":2}`))},
		"malformed bytes":                        {two, answer(obs("src.one"), withPayload(obs("src.two"), `{"a":`))},
	}
	for name, c := range cases {
		err := sourceread.Check(c.req, c.ans)
		if !failure(err, sourceread.FailureMalformed) {
			t.Errorf("%s: Check = %v, want MALFORMED", name, err)
			continue
		}
		if re := sourceread.ErrorOf(err); re.RawHash != c.ans.Provenance.RawHash {
			t.Errorf("%s: the hash of the bytes that arrived must be kept, and none invented; got %q", name, re.RawHash)
		}
	}
	// An object with leading white space is still one object.
	if err := sourceread.Check(request("src.one"), answer(withPayload(obs("src.one"), " \n{\"a\":1}\n"))); err != nil {
		t.Errorf("an object with white space: %v", err)
	}
}

// withPayload sets the payload; an empty text means no payload at all.
func withPayload(o sourceread.Observation, p string) sourceread.Observation {
	o.Payload = nil
	if p != "" {
		o.Payload = json.RawMessage(p)
	}
	return o
}

func TestAProvenanceThatCannotBackAnItemIsMalformed(t *testing.T) { // AGENT-25: the connector layer's rule on main, carried over
	cases := map[string]sourceread.Provenance{
		"no hash":                {DataSource: "stand-in", Synthetic: true},
		"a hash without sha256":  {RawHash: strings.Repeat("ab", 32), DataSource: "stand-in", Synthetic: true},
		"an upper-case hash":     {RawHash: "sha256:" + strings.Repeat("AB", 32), DataSource: "stand-in", Synthetic: true},
		"a short hash":           {RawHash: "sha256:abc", DataSource: "stand-in", Synthetic: true},
		"no data source":         {RawHash: hash, Synthetic: true},
		"not labelled synthetic": {RawHash: hash, DataSource: "stand-in"},
	}
	for name, p := range cases {
		if err := sourceread.Check(request("src.one"), sourceread.Answer{Provenance: p, Observations: []sourceread.Observation{obs("src.one")}}); !failure(err, sourceread.FailureMalformed) {
			t.Errorf("%s: Check = %v, want MALFORMED", name, err)
		}
	}
}

func TestARequestTheCoreShouldNeverHaveBuiltIsInvalid(t *testing.T) {
	cases := map[string]sourceread.Request{
		"no fills":                  request(),
		"an empty fill":             request("src.one", ""),
		"a repeated fill":           request("src.one", "src.one"),
		"no source":                 {Target: sourceread.Target{ResourceKind: "acme.thing"}, SubjectRef: subject, Fills: []string{"src.one"}},
		"no resource kind":          {Target: sourceread.Target{Source: "src.one"}, SubjectRef: subject, Fills: []string{"src.one"}},
		"a kind with a colon":       {Target: sourceread.Target{Source: "src.one", ResourceKind: "acme:thing"}, SubjectRef: "acme:thing:T1", Fills: []string{"src.one"}},
		"a bare id":                 {Target: sourceread.Target{Source: "src.one", ResourceKind: "acme.thing"}, SubjectRef: "T1", Fills: []string{"src.one"}},
		"a subject of another kind": {Target: sourceread.Target{Source: "src.one", ResourceKind: "acme.thing"}, SubjectRef: "acme.other:T1", Fills: []string{"src.one"}},
		"an empty id":               {Target: sourceread.Target{Source: "src.one", ResourceKind: "acme.thing"}, SubjectRef: "acme.thing:", Fills: []string{"src.one"}},
		"an id with a colon":        {Target: sourceread.Target{Source: "src.one", ResourceKind: "acme.thing"}, SubjectRef: "acme.thing:T1:x", Fills: []string{"src.one"}},
	}
	for name, r := range cases {
		if err := r.Validate(); !failure(err, sourceread.FailureInvalid) {
			t.Errorf("%s: Validate = %v, want INVALID", name, err)
		}
		if err := sourceread.Check(r, answer(obs("src.one"))); !failure(err, sourceread.FailureInvalid) {
			t.Errorf("%s: Check = %v, want INVALID before any answer is read", name, err)
		}
	}
	if err := request("src.one", "src.two").Validate(); err != nil {
		t.Errorf("a valid request: %v", err)
	}
}

func TestAScopeNamesATenantAndAPrincipal(t *testing.T) { // INV-12
	for name, s := range map[string]sourceread.Scope{"empty": {}, "no principal": {TenantID: "ten_aa"}, "no tenant": {PrincipalID: "usr_ab"}} {
		if err := s.Validate(); !failure(err, sourceread.FailureInvalid) {
			t.Errorf("%s: Validate = %v, want INVALID", name, err)
		}
	}
	if err := (sourceread.Scope{TenantID: "ten_aa", PrincipalID: "usr_ab"}).Validate(); err != nil {
		t.Errorf("a full scope: %v", err)
	}
}

func TestTheFailureSetIsClosed(t *testing.T) {
	want := []sourceread.ReadFailure{"UNAVAILABLE", "TIMEOUT", "RATE_LIMITED", "NOT_FOUND", "INVALID", "UNAUTHORIZED", "MALFORMED"}
	got := sourceread.Failures()
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("Failures = %v, want %v", got, want)
	}
	for _, f := range got {
		if !f.Known() {
			t.Errorf("%s is not Known", f)
		}
	}
	for _, f := range []sourceread.ReadFailure{"", "OK", "unavailable", "UNKNOWN", "SOMETHING_NEW", "TIMEOUT "} {
		if f.Known() {
			t.Errorf("%q is Known; the set is closed", f)
		}
	}
	// The list is a copy: changing it changes nothing.
	got[0] = "OK"
	if !sourceread.FailureUnavailable.Known() || sourceread.ReadFailure("OK").Known() {
		t.Error("the closed set can be changed through Failures")
	}
}

func TestErrorOfFindsThePortsErrorAndNothingElse(t *testing.T) {
	re := &sourceread.ReadError{Failure: sourceread.FailureTimeout, RawCode: "T"}
	for name, e := range map[string]error{"bare": re, "wrapped": fmt.Errorf("x: %w", re), "joined": errors.Join(errors.New("x"), re)} {
		if got := sourceread.ErrorOf(e); got != re {
			t.Errorf("%s: ErrorOf = %v", name, got)
		}
	}
	var typedNil *sourceread.ReadError
	for name, e := range map[string]error{"nil": nil, "plain": errors.New("boom"), "deadline": context.DeadlineExceeded, "typed nil": typedNil, "wrapped typed nil": fmt.Errorf("x: %w", error(typedNil))} {
		if got := sourceread.ErrorOf(e); got != nil {
			t.Errorf("%s: ErrorOf = %v, want nil", name, got)
		}
	}
}

// A Reader whose failure is an empty Answer is caught: Check never lets an empty Answer through as a reading, whatever the request (fault cases: timeout, rate-limited, malformed bytes,
// not found, each as the port's error with no answer).
func TestAReadErrorIsNeverAnEmptyAnswer(t *testing.T) {
	var r sourceread.Reader = faultReader{}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	scope := sourceread.Scope{TenantID: "ten_aa", PrincipalID: "usr_ab"}
	for _, f := range []sourceread.ReadFailure{sourceread.FailureTimeout, sourceread.FailureRateLimited, sourceread.FailureMalformed, sourceread.FailureNotFound} {
		req := request("src.one")
		req.Target.Source = string(f)
		ans, err := r.Read(ctx, scope, req)
		if !failure(err, f) || len(ans.Observations) != 0 {
			t.Errorf("%s: answer %+v, err %v", f, ans, err)
		}
		if cerr := sourceread.Check(request("src.one"), ans); !failure(cerr, sourceread.FailureMalformed) {
			t.Errorf("%s: the empty answer of a failed read passes Check: %v", f, cerr)
		}
	}
}

type faultReader struct{}

func (faultReader) Read(_ context.Context, _ sourceread.Scope, req sourceread.Request) (sourceread.Answer, error) {
	return sourceread.Answer{}, &sourceread.ReadError{Failure: sourceread.ReadFailure(req.Target.Source), RawCode: "FAULT"}
}
