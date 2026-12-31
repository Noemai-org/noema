package confirm_test

import (
	"errors"
	"strings"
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
	return confirm.VerifiedApproval{BindingHash: h, TenantID: "ten_a", SubjectID: "usr_2", DecisionID: "dec_1", PacketHash: packetHash, AuthTime: t0.Add(time.Minute), AMR: []string{"hwk", "otp"}, JTI: "jti_0001"}
}

const packetHash = "sha256:ee"

// forApprover is what the caller knows from the authenticated session and the stored request: the approver's own tenant and identity (the session's, never the token's or the body's), the
// decision the request belongs to and the hash of the packet the approver was shown (SR's finding on #1175).
func forApprover() confirm.Expected {
	return confirm.Expected{TenantID: "ten_a", ApproverID: "usr_2", DecisionID: "dec_1", PacketHash: packetHash}
}

func makerRequest() confirm.Request {
	return confirm.Request{ID: "cr_1", Binding: binding, Requirement: "MAKER_CHECKER", RequesterID: "usr_1"}
}

func check(t *testing.T, pol confirm.EvidencePolicy, ap confirm.VerifiedApproval, now time.Time) (string, error) {
	t.Helper()
	return confirm.CheckEvidence(pol, makerRequest(), t0, forApprover(), ap, now)
}

func TestAnApprovalMatchingTheRequestAndThePolicyIsStepUp(t *testing.T) {
	got, err := check(t, policy, good(t), t0.Add(2*time.Minute))
	if err != nil || got != confirm.AssuranceStepUp {
		t.Fatalf("%q %v", got, err)
	}
}

func TestTheAssuranceWordsAreTheContractsWords(t *testing.T) {
	if confirm.AssuranceStepUp != string(contracts.EnumsV2AssuranceSTEPUP) {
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
		{"a token id with a space (the column's character set refuses it)", func(a *confirm.VerifiedApproval) { a.JTI = "jti 1" }, t0.Add(2 * time.Minute), confirm.ErrEvidenceJTI},
		{"a token id of 129 characters (the column's limit is 128)", func(a *confirm.VerifiedApproval) { a.JTI = strings.Repeat("a", 129) }, t0.Add(2 * time.Minute), confirm.ErrEvidenceJTI},
		{"a token of another person (right action, fresh factors)", func(a *confirm.VerifiedApproval) { a.SubjectID = "usr_9" }, t0.Add(2 * time.Minute), confirm.ErrEvidenceSubject},
		{"a token of the requester, presented by the approver", func(a *confirm.VerifiedApproval) { a.SubjectID = "usr_1" }, t0.Add(2 * time.Minute), confirm.ErrEvidenceSubject},
		{"a token of the same person in another tenant", func(a *confirm.VerifiedApproval) { a.TenantID = "ten_b" }, t0.Add(2 * time.Minute), confirm.ErrEvidenceSubject},
		{"a token with no subject", func(a *confirm.VerifiedApproval) { a.SubjectID = "" }, t0.Add(2 * time.Minute), confirm.ErrEvidenceSubject},
		{"a token with no tenant", func(a *confirm.VerifiedApproval) { a.TenantID = "" }, t0.Add(2 * time.Minute), confirm.ErrEvidenceSubject},
		{"a subject in another letter case", func(a *confirm.VerifiedApproval) { a.SubjectID = "USR_2" }, t0.Add(2 * time.Minute), confirm.ErrEvidenceSubject},
		{"a token for another decision", func(a *confirm.VerifiedApproval) { a.DecisionID = "dec_2" }, t0.Add(2 * time.Minute), confirm.ErrEvidenceDecision},
		{"a token with no decision", func(a *confirm.VerifiedApproval) { a.DecisionID = "" }, t0.Add(2 * time.Minute), confirm.ErrEvidenceDecision},
		{"a token for another packet", func(a *confirm.VerifiedApproval) { a.PacketHash = "sha256:ff" }, t0.Add(2 * time.Minute), confirm.ErrEvidencePacket},
		{"a token with no packet hash", func(a *confirm.VerifiedApproval) { a.PacketHash = "" }, t0.Add(2 * time.Minute), confirm.ErrEvidencePacket},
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

// INV-25, INV-12 (SR finding on #1175): the approver is the session's identity and the token must be that person's, in that tenant; the requester never approves their own request, whoever's
// token it is, unless the request's requirement is SELF (a customer confirming their own act), where only the requester qualifies.
func TestSelfApprovalIsRefusedAndASelfRequirementTakesOnlyTheRequester(t *testing.T) {
	selfSession := forApprover()
	selfSession.ApproverID = "usr_1"
	selfToken := good(t)
	selfToken.SubjectID = "usr_1"
	if got, err := confirm.CheckEvidence(policy, makerRequest(), t0, selfSession, selfToken, t0.Add(2*time.Minute)); !errors.Is(err, confirm.ErrEvidenceSelf) || got != "" {
		t.Fatalf("the requester approving their own maker-checker request: %q, %v", got, err)
	}
	unrecorded := makerRequest()
	unrecorded.RequesterID = ""
	if got, err := confirm.CheckEvidence(policy, unrecorded, t0, forApprover(), good(t), t0.Add(2*time.Minute)); !errors.Is(err, confirm.ErrEvidenceSelf) || got != "" {
		t.Fatalf("a request whose requester was not recorded cannot be shown not to be self-approved: %q, %v", got, err)
	}
	selfReq := makerRequest()
	selfReq.Requirement = "SELF"
	if got, err := confirm.CheckEvidence(policy, selfReq, t0, selfSession, selfToken, t0.Add(2*time.Minute)); err != nil || got != confirm.AssuranceStepUp {
		t.Fatalf("a SELF requirement takes the requester's own token: %q, %v", got, err)
	}
	if got, err := confirm.CheckEvidence(policy, selfReq, t0, forApprover(), good(t), t0.Add(2*time.Minute)); !errors.Is(err, confirm.ErrEvidenceSubject) || got != "" {
		t.Fatalf("a SELF requirement refuses anyone but the requester: %q, %v", got, err)
	}
}

func TestTheSessionIdentityIsNeededAndIsTheOnlySourceOfTheApprover(t *testing.T) {
	cases := map[string]func(*confirm.Expected){
		"no approver":   func(e *confirm.Expected) { e.ApproverID = "" },
		"no tenant":     func(e *confirm.Expected) { e.TenantID = "" },
		"no decision":   func(e *confirm.Expected) { e.DecisionID = "" },
		"no packet":     func(e *confirm.Expected) { e.PacketHash = "" },
		"another party": func(e *confirm.Expected) { e.ApproverID = "usr_3" },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			e := forApprover()
			mutate(&e)
			got, err := confirm.CheckEvidence(policy, makerRequest(), t0, e, good(t), t0.Add(2*time.Minute))
			if !errors.Is(err, confirm.ErrEvidence) || got != "" {
				t.Fatalf("got %q, %v", got, err)
			}
		})
	}
}

// An empty value on both sides is not a match: a session with no identity, a request with no decision or no packet hash, never approves, even when the token is as empty (fail closed).
func TestEmptyOnBothSidesIsNotAMatch(t *testing.T) {
	cases := map[string]func(*confirm.Expected, *confirm.VerifiedApproval){
		"no session tenant":   func(e *confirm.Expected, a *confirm.VerifiedApproval) { e.TenantID, a.TenantID = "", "" },
		"no session approver": func(e *confirm.Expected, a *confirm.VerifiedApproval) { e.ApproverID, a.SubjectID = "", "" },
		"no decision":         func(e *confirm.Expected, a *confirm.VerifiedApproval) { e.DecisionID, a.DecisionID = "", "" },
		"no packet hash":      func(e *confirm.Expected, a *confirm.VerifiedApproval) { e.PacketHash, a.PacketHash = "", "" },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			e, a := forApprover(), good(t)
			mutate(&e, &a)
			got, err := confirm.CheckEvidence(policy, makerRequest(), t0, e, a, t0.Add(2*time.Minute))
			if !errors.Is(err, confirm.ErrEvidence) || got != "" {
				t.Fatalf("got %q, %v", got, err)
			}
		})
	}
}
