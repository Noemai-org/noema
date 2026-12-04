package confirm_test

import (
	"errors"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/trust/confirm"
)

// TRU-15 (N2; OD-P-150, A828.4, A832; REQ-TRU-009, INV-25, INV-12, AGENT-16; SYNTHETIC): approval evidence is judged only from a token Trust itself verified, and only against the pack's
// policy, which has no default in code. These are the N13 cases that belong to the evidence check: an agent that self-approves through an open session has no verified approver token at all
// (the verifier refuses it before this function is reached), so they are the cases of a token that exists but is wrong for this request.

var (
	t0      = time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC)
	binding = confirm.BindingInput{PrincipalID: "usr_1", IntentHash: "sha256:aa", CapabilityID: "cap.reverse", TargetRef: "tx_1", ParamsHash: "sha256:bb", EvidenceSetHash: "sha256:cc", PlanHash: "sha256:dd", PolicyVersion: "p@1.0"}
	policy  = confirm.EvidencePolicy{MaxAge: 5 * time.Minute, AllowedAMR: []string{"hwk", "otp"}, PossessionAMR: []string{"hwk"}}
)

func good(t *testing.T) confirm.VerifiedApproval {
	t.Helper()
	h, err := confirm.BindingHash(binding)
	if err != nil {
		t.Fatal(err)
	}
	return confirm.VerifiedApproval{BindingHash: h, AuthTime: t0.Add(time.Minute), AMR: []string{"hwk", "otp"}, JTI: "jti_0001"}
}

func check(t *testing.T, pol confirm.EvidencePolicy, ap confirm.VerifiedApproval, now time.Time) (string, error) {
	t.Helper()
	return confirm.CheckEvidence(pol, confirm.Request{ID: "cr_1", Binding: binding}, t0, ap, now)
}

func TestAnApprovalMatchingTheRequestAndThePolicyIsStepUp(t *testing.T) {
	got, err := check(t, policy, good(t), t0.Add(2*time.Minute))
	if err != nil || got != confirm.AssuranceStepUp {
		t.Fatalf("%q %v", got, err)
	}
}

func TestTheAssuranceWordsAreTheContractsWords(t *testing.T) {
	if confirm.AssuranceStepUp != string(contracts.EnumsV1AssuranceSTEPUP) {
		t.Fatalf("%q", confirm.AssuranceStepUp)
	}
}

func TestEveryWrongApprovalIsRefusedWithItsCause(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*confirm.VerifiedApproval)
		now    time.Time
		want   error
	}{
		{"a token for another action (the binding hash differs)", func(a *confirm.VerifiedApproval) { a.BindingHash = "sha256:other" }, t0.Add(2 * time.Minute), confirm.ErrEvidenceBinding},
		{"no binding hash in the token", func(a *confirm.VerifiedApproval) { a.BindingHash = "" }, t0.Add(2 * time.Minute), confirm.ErrEvidenceBinding},
		{"a login from before the request", func(a *confirm.VerifiedApproval) { a.AuthTime = t0.Add(-time.Second) }, t0.Add(2 * time.Minute), confirm.ErrEvidenceBeforeRequest},
		{"a login at the very moment of the request", func(a *confirm.VerifiedApproval) { a.AuthTime = t0 }, t0.Add(2 * time.Minute), confirm.ErrEvidenceBeforeRequest},
		{"a login older than the pack's maximum age", func(a *confirm.VerifiedApproval) {}, t0.Add(time.Minute + 5*time.Minute + time.Nanosecond), confirm.ErrEvidenceStale},
		{"a login in the future", func(a *confirm.VerifiedApproval) { a.AuthTime = t0.Add(time.Hour) }, t0.Add(2 * time.Minute), confirm.ErrEvidenceStale},
		{"no login time", func(a *confirm.VerifiedApproval) { a.AuthTime = time.Time{} }, t0.Add(2 * time.Minute), confirm.ErrEvidenceBeforeRequest},
		{"a factor not on the pack's list", func(a *confirm.VerifiedApproval) { a.AMR = []string{"hwk", "pwd"} }, t0.Add(2 * time.Minute), confirm.ErrEvidenceFactor},
		{"no possession factor", func(a *confirm.VerifiedApproval) { a.AMR = []string{"otp"} }, t0.Add(2 * time.Minute), confirm.ErrEvidenceFactor},
		{"no factor at all", func(a *confirm.VerifiedApproval) { a.AMR = nil }, t0.Add(2 * time.Minute), confirm.ErrEvidenceFactor},
		{"a factor in another case", func(a *confirm.VerifiedApproval) { a.AMR = []string{"HWK"} }, t0.Add(2 * time.Minute), confirm.ErrEvidenceFactor},
		{"no token id", func(a *confirm.VerifiedApproval) { a.JTI = "" }, t0.Add(2 * time.Minute), confirm.ErrEvidenceJTI},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ap := good(t)
			c.mutate(&ap)
			got, err := check(t, policy, ap, c.now)
			if !errors.Is(err, c.want) || got != "" {
				t.Fatalf("got %q, %v; want %v", got, err, c.want)
			}
			if !errors.Is(err, confirm.ErrEvidence) {
				t.Fatalf("every cause is an evidence failure (NOT_AUTHORIZED, A828.2): %v", err)
			}
		})
	}
}

func TestTheMaximumAgeIsInclusive(t *testing.T) {
	if _, err := check(t, policy, good(t), t0.Add(time.Minute+5*time.Minute)); err != nil {
		t.Fatalf("a login exactly at the maximum age is allowed: %v", err)
	}
}

func TestAPolicyWithAnyDefaultMissingRefusesEverything(t *testing.T) {
	bad := map[string]confirm.EvidencePolicy{
		"no maximum age":         {AllowedAMR: []string{"hwk"}, PossessionAMR: []string{"hwk"}},
		"a negative age":         {MaxAge: -time.Second, AllowedAMR: []string{"hwk"}, PossessionAMR: []string{"hwk"}},
		"no allow-list":          {MaxAge: time.Minute, PossessionAMR: []string{"hwk"}},
		"no possession factors":  {MaxAge: time.Minute, AllowedAMR: []string{"hwk"}},
		"possession not allowed": {MaxAge: time.Minute, AllowedAMR: []string{"otp"}, PossessionAMR: []string{"hwk"}},
		"an empty factor name":   {MaxAge: time.Minute, AllowedAMR: []string{"hwk", ""}, PossessionAMR: []string{"hwk"}},
		"the zero policy":        {},
	}
	for name, p := range bad {
		t.Run(name, func(t *testing.T) {
			got, err := check(t, p, good(t), t0.Add(2*time.Minute))
			if !errors.Is(err, confirm.ErrEvidencePolicy) || got != "" {
				t.Fatalf("got %q, %v", got, err)
			}
		})
	}
}

func TestACallerCannotChangeTheResultAfterwards(t *testing.T) {
	ap := good(t)
	amr := ap.AMR
	if _, err := check(t, policy, ap, t0.Add(2*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if len(amr) != 2 || amr[0] != "hwk" {
		t.Fatalf("the check must not change its inputs: %v", amr)
	}
}
