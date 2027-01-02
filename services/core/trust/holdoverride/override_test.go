package holdoverride_test

// TRU-14 (R19, R33 of 2 Jan 2027, O9; REQ-TRU-010, REQ-SEC-006; INV-03, INV-07, INV-12, AGENT-08; SYNTHETIC): the override of a hold, on Trust's side. It needs the permission hold.override; the approval is
// bound to the hold, the intent hash, the policy version and the operator; the maker is never the checker; the re-authentication is recent; the Record carries the masked reason and the hash of the typed
// words, never the words. An override is a fresh Trust decision, never a bypass. After an UNKNOWN write verdict an override may run read-only verification only; a second write needs a verified
// "not applied" result and a new grant.

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/trust/holdoverride"
)

var now = time.Date(2027, 1, 2, 9, 0, 0, 0, time.UTC) // SYNTHETIC clock

var cfg = holdoverride.Config{ReAuthMaxAge: 5 * time.Minute, MaxReasonChars: 500} // SYNTHETIC test values: the Founder's numbers are injected, never a default

func good() holdoverride.Request {
	return holdoverride.Request{
		HeldEventID: "recev_H1", IntentHash: "sha256:aa", PolicyVersion: "pol_3", Operator: "opr_CHECK", Maker: "opr_MAKER",
		Permissions: []string{"hold.override"}, ReAuthAt: now.Add(-time.Minute), TypedReason: "the counterparty confirmed by phone",
		Approval: holdoverride.Approval{HeldEventID: "recev_H1", IntentHash: "sha256:aa", PolicyVersion: "pol_3", Operator: "opr_CHECK"},
	}
}

func TestNoValueIsDefaulted(t *testing.T) {
	for _, c := range []holdoverride.Config{{}, {ReAuthMaxAge: time.Minute}, {MaxReasonChars: 5}, {ReAuthMaxAge: -1, MaxReasonChars: 5}} {
		if err := c.Validate(); !errors.Is(err, holdoverride.ErrConfig) {
			t.Errorf("%+v: %v, want ErrConfig", c, err)
		}
	}
}

func TestAGoodRequestIsAuthorisedAndRecordsTheMaskedReasonAndTheHashOfTheWords(t *testing.T) {
	r := good()
	got, err := holdoverride.Authorise(cfg, r, now)
	if err != nil {
		t.Fatal(err)
	}
	if got.ReasonHash == "" || !strings.HasPrefix(got.ReasonHash, "sha256:") || got.Operator != "opr_CHECK" || got.HeldEventID != "recev_H1" {
		t.Errorf("%+v", got)
	}
	if strings.Contains(got.ReasonMasked, "counterparty") {
		t.Errorf("the typed words reached the Record form: %q", got.ReasonMasked)
	}
	again, _ := holdoverride.Authorise(cfg, r, now)
	if again.ReasonHash != got.ReasonHash {
		t.Error("the hash of the same words differs")
	}
	r.TypedReason = "another reason"
	other, _ := holdoverride.Authorise(cfg, r, now)
	if other.ReasonHash == got.ReasonHash {
		t.Error("different words share a hash")
	}
}

func TestEachBindingAndRuleRefusesWhenBroken(t *testing.T) {
	cases := map[string]struct {
		mut  func(*holdoverride.Request)
		want error
	}{
		"no permission":                {func(r *holdoverride.Request) { r.Permissions = []string{"operator.stop"} }, holdoverride.ErrNotPermitted},
		"approval of another hold":     {func(r *holdoverride.Request) { r.Approval.HeldEventID = "recev_H2" }, holdoverride.ErrApprovalNotBound},
		"approval of another intent":   {func(r *holdoverride.Request) { r.Approval.IntentHash = "sha256:bb" }, holdoverride.ErrApprovalNotBound},
		"approval of another policy":   {func(r *holdoverride.Request) { r.Approval.PolicyVersion = "pol_4" }, holdoverride.ErrApprovalNotBound},
		"approval of another operator": {func(r *holdoverride.Request) { r.Approval.Operator = "opr_OTHER" }, holdoverride.ErrApprovalNotBound},
		"maker is the checker":         {func(r *holdoverride.Request) { r.Maker = r.Operator }, holdoverride.ErrMakerIsChecker},
		"no maker":                     {func(r *holdoverride.Request) { r.Maker = "" }, holdoverride.ErrMakerIsChecker},
		"stale re-authentication":      {func(r *holdoverride.Request) { r.ReAuthAt = now.Add(-6 * time.Minute) }, holdoverride.ErrReAuthStale},
		"no re-authentication":         {func(r *holdoverride.Request) { r.ReAuthAt = time.Time{} }, holdoverride.ErrReAuthStale},
		"an empty reason":              {func(r *holdoverride.Request) { r.TypedReason = "" }, holdoverride.ErrReason},
		"a reason over the cap":        {func(r *holdoverride.Request) { r.TypedReason = strings.Repeat("x", 501) }, holdoverride.ErrReason},
	}
	for name, c := range cases {
		r := good()
		c.mut(&r)
		if _, err := holdoverride.Authorise(cfg, r, now); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", name, err, c.want)
		}
	}
	r := good()
	r.TypedReason = strings.Repeat("x", 500)
	if _, err := holdoverride.Authorise(cfg, r, now); err != nil {
		t.Errorf("a reason at the cap: %v", err)
	}
}

// R33: after an UNKNOWN write, read-only verification only, with the last grant; a second write needs a verified not-applied result and a new grant.
func TestAfterAnUnknownWriteAnOverrideMayOnlyVerifyReadOnly(t *testing.T) {
	prior := holdoverride.PriorWrite{Verdict: "UNKNOWN", GrantID: "gnt_1"}
	if got := holdoverride.Next(prior, holdoverride.Attempt{}); got != holdoverride.ReadOnlyVerification {
		t.Fatalf("got %v, want read-only verification", got)
	}
	for name, a := range map[string]holdoverride.Attempt{
		"a write with the last grant":                  {Write: true, GrantID: "gnt_1"},
		"a write with a new grant and no proof":        {Write: true, GrantID: "gnt_2"},
		"a write with proof and the last grant":        {Write: true, GrantID: "gnt_1", VerifiedNotApplied: true},
		"a write with proof and no grant":              {Write: true, VerifiedNotApplied: true},
		"proof of both is a contradiction":             {Write: true, GrantID: "gnt_2", VerifiedNotApplied: true, VerifiedApplied: true},
		"proof of applied is not proof of not applied": {Write: true, GrantID: "gnt_2", VerifiedApplied: true},
	} {
		if got := holdoverride.Next(prior, a); got != holdoverride.ReadOnlyVerification {
			t.Errorf("%s: %v, want read-only verification", name, got)
		}
	}
	if got := holdoverride.Next(prior, holdoverride.Attempt{Write: true, GrantID: "gnt_2", VerifiedNotApplied: true}); got != holdoverride.SecondWrite {
		t.Errorf("proof and a new grant: %v, want a second write", got)
	}
}

// A prior write that is not UNKNOWN leaves the hold's own rules: an override is a fresh decision, and holds no write of its own.
func TestAPriorWriteThatIsNotUnknownDoesNotForceVerification(t *testing.T) {
	for _, v := range []string{"", "NOT_APPLIED", "APPLIED"} {
		if got := holdoverride.Next(holdoverride.PriorWrite{Verdict: v, GrantID: "gnt_1"}, holdoverride.Attempt{Write: true, GrantID: "gnt_2"}); got != holdoverride.FreshDecision {
			t.Errorf("verdict %q: %v, want a fresh decision", v, got)
		}
	}
}
