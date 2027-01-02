package httpapi_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/accounts"
	"github.com/Noemai-org/noema/services/core/accounts/httpapi"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// extra is the fake with the later routes: code recovery, second-factor setup, open sign-up and a roles change.
type extra struct {
	fake
	signUps, codeTries int
	begun, confirmed   bool
	changed            accounts.RolesChange
	signUpOpen         bool
}

func (e *extra) SignUp(_ context.Context, _ string) error {
	e.signUps++
	if !e.signUpOpen {
		return accounts.ErrRefused
	}
	return nil
}
func (e *extra) CompleteRecoveryByCode(_ context.Context, _, code, pw string) error {
	e.codeTries++
	if len(pw) < 12 {
		return accounts.ErrPasswordLength
	}
	if code == "12345678" {
		return nil
	}
	return accounts.ErrRefused
}
func (e *extra) BeginSecondFactor(context.Context, string, accounts.Origin) (accounts.SecondFactorStart, error) {
	e.begun = true
	return accounts.SecondFactorStart{Secret: "SYNTHETICSECRET", URI: "otpauth://totp/x"}, nil
}
func (e *extra) ConfirmSecondFactor(_ context.Context, _ string, _ accounts.Origin, code string) error {
	if code != "123456" {
		return accounts.ErrRefused
	}
	e.confirmed = true
	return nil
}
func (e *extra) ChangeRoles(_ context.Context, c accounts.RolesChange) error {
	e.changed = c
	return nil
}

func (e *extra) OperatorToken(_ context.Context, r accounts.ExchangeRequest) (accounts.OperatorToken, error) {
	if r.Proof.ProofId != "fsp_1" {
		return accounts.OperatorToken{}, accounts.ErrRefused
	}
	return accounts.OperatorToken{Token: "a.b.c", ExpiresAt: now.Add(5 * time.Minute)}, nil
}

func extraHandler(t *testing.T, limit int) (http.Handler, *extra) {
	t.Helper()
	e := &extra{}
	c := cfg()
	c.SignUpLimiter = &deny{after: limit}
	h, err := httpapi.New(e, c)
	if err != nil {
		t.Fatal(err)
	}
	return h, e
}

func csrfHdr(csrf *http.Cookie) map[string]string {
	return map[string]string{httpapi.CSRFHeader: csrf.Value}
}

func TestRecoveryByCodeSetsThePasswordAndRefusesTheRest(t *testing.T) {
	h, e := extraHandler(t, 5)
	if w := do(t, h, "POST", "/accounts/v1/recovery/complete-code", `{"email":"a@example.invalid","code":"12345678","password":"a long synthetic password"}`, nil); w.Code != 204 {
		t.Fatalf("right code: %d %s", w.Code, w.Body)
	}
	if w := do(t, h, "POST", "/accounts/v1/recovery/complete-code", `{"email":"a@example.invalid","code":"00000000","password":"a long synthetic password"}`, nil); w.Code != 401 || strings.Contains(w.Body.String(), "code") {
		t.Fatalf("wrong code: %d %s", w.Code, w.Body)
	}
	if w := do(t, h, "POST", "/accounts/v1/recovery/complete-code", `{"email":"a@example.invalid","code":"12345678","password":"short"}`, nil); w.Code != 422 {
		t.Fatalf("short password: %d", w.Code)
	}
	if w := do(t, h, "GET", "/accounts/v1/recovery/complete-code", ``, nil); w.Code == 204 || e.codeTries != 3 {
		t.Fatalf("a GET must never consume a code: %d tries %d", w.Code, e.codeTries)
	}
	if w := do(t, h, "POST", "/accounts/v1/recovery/complete-code", `{"email":"a@example.invalid","code":"12345678","password":"a long synthetic password"}`, map[string]string{"Origin": "https://evil.example"}); w.Code != 403 || e.codeTries != 3 {
		t.Fatalf("a foreign origin reached the service: %d", w.Code)
	}
}

func TestSignUpIsLimitedPerSourceAndTheServiceDecidesTheRest(t *testing.T) {
	h, e := extraHandler(t, 2)
	for i := 0; i < 2; i++ {
		if w := do(t, h, "POST", "/accounts/v1/sign-up", `{"email":"n@example.invalid"}`, nil); w.Code != 401 {
			t.Fatalf("closed: %d", w.Code)
		}
	}
	if w := do(t, h, "POST", "/accounts/v1/sign-up", `{"email":"n@example.invalid"}`, nil); w.Code != 429 || e.signUps != 2 {
		t.Fatalf("over the limit: %d, %d calls", w.Code, e.signUps)
	}
	h2, e2 := extraHandler(t, 5)
	e2.signUpOpen = true
	if w := do(t, h2, "POST", "/accounts/v1/sign-up", `{"email":"n@example.invalid"}`, nil); w.Code != 202 {
		t.Fatalf("open: %d", w.Code)
	}
}

func TestSecondFactorSetupNeedsTheSessionAndTheCSRFHeader(t *testing.T) {
	h, e := extraHandler(t, 5)
	if w := do(t, h, "POST", "/accounts/v1/second-factor/begin", `{}`, nil); w.Code == 200 || e.begun {
		t.Fatalf("no cookie or header: %d", w.Code)
	}
	s, c := signedIn(t, h)
	if w := do(t, h, "POST", "/accounts/v1/second-factor/begin", `{}`, nil, s, c); w.Code == 200 || e.begun {
		t.Fatalf("no CSRF header: %d", w.Code)
	}
	w := do(t, h, "POST", "/accounts/v1/second-factor/begin", `{}`, csrfHdr(c), s, c)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "SYNTHETICSECRET") || !strings.Contains(w.Body.String(), "otpauth://") {
		t.Fatalf("begin: %d %s", w.Code, w.Body)
	}
	if w := do(t, h, "POST", "/accounts/v1/second-factor/confirm", `{"code":"000000"}`, csrfHdr(c), s, c); w.Code != 401 || e.confirmed {
		t.Fatalf("wrong code: %d", w.Code)
	}
	if w := do(t, h, "POST", "/accounts/v1/second-factor/confirm", `{"code":"123456"}`, csrfHdr(c), s, c); w.Code != 204 || !e.confirmed {
		t.Fatalf("right code: %d", w.Code)
	}
}

func TestRolesChangeTakesTheAccountFromNoOneButTheSession(t *testing.T) {
	h, e := extraHandler(t, 5)
	s, c := signedIn(t, h)
	body := `{"target_account_id":"acc_x","roles":["audit"],"proof":{"proof_id":"fsp_1"},"workspace_id":"ten_evil","account_id":"acc_evil"}`
	if w := do(t, h, "POST", "/accounts/v1/roles", body, csrfHdr(c), s, c); w.Code != 400 {
		t.Fatalf("a body that names a workspace or an account is malformed: %d", w.Code)
	}
	raw, _ := json.Marshal(contracts.FreshSignInProofV1{SchemaVersion: contracts.FreshSignInProofV1SchemaVersion10, ProofId: "fsp_1", AccountId: "acc_1", WorkspaceId: "ten_01JTESTWORKSPACE00000000A", SessionId: "ses_1", Origin: contracts.FreshSignInProofV1OriginConsole,
		ActionHash: "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", AuthMethods: []contracts.FreshSignInProofV1AuthMethodsItem{contracts.FreshSignInProofV1AuthMethodsItemPassword}, Source: "noema_account", SingleUse: true,
		IssuedAt: "2027-01-01T09:00:00Z", ExpiresAt: "2027-01-01T09:05:00Z", Signature: contracts.FreshSignInProofV1Signature{KeyId: "accounts.ed25519.1", Value: "00"}})
	ok := `{"target_account_id":"acc_x","roles":["audit"],"proof":` + string(raw) + `}`
	if w := do(t, h, "POST", "/accounts/v1/roles", ok, nil, s, c); w.Code == 204 {
		t.Fatal("no CSRF header")
	}
	if w := do(t, h, "POST", "/accounts/v1/roles", ok, csrfHdr(c), s, c); w.Code != 204 {
		t.Fatalf("change: %d %s", w.Code, w.Body)
	}
	if e.changed.TargetAccountID != "acc_x" || len(e.changed.Roles) != 1 || e.changed.Roles[0] != accounts.RoleAudit || e.changed.Origin != accounts.OriginConsole || e.changed.Proof.ProofId != "fsp_1" {
		t.Fatalf("what the service got: %+v", e.changed)
	}
}

// A service without the later methods mounts only the first routes: the later paths are not found.
func TestTheLaterRoutesAreAbsentWhenTheServiceLacksThem(t *testing.T) {
	c := cfg()
	c.SignUpLimiter = &deny{after: 5}
	h, _ := httpapi.New(&fake{}, c)
	for _, p := range []string{"sign-up", "roles", "second-factor/begin", "recovery/complete-code"} {
		if w := do(t, h, "POST", "/accounts/v1/"+p, `{}`, nil); w.Code != 404 && w.Code != 405 {
			t.Errorf("%s: %d", p, w.Code)
		}
	}
}

func TestOperatorTokenExchangeTakesOnlyTheProofAndNeedsTheSessionAndCSRF(t *testing.T) {
	h, _ := extraHandler(t, 5)
	s, c := signedIn(t, h)
	raw, _ := json.Marshal(contracts.FreshSignInProofV1{SchemaVersion: contracts.FreshSignInProofV1SchemaVersion10, ProofId: "fsp_1", AccountId: "acc_1", WorkspaceId: "ten_01JTESTWORKSPACE00000000A", SessionId: "ses_1", Origin: contracts.FreshSignInProofV1OriginConsole,
		ActionHash: "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", AuthMethods: []contracts.FreshSignInProofV1AuthMethodsItem{contracts.FreshSignInProofV1AuthMethodsItemPassword}, Source: "noema_account", SingleUse: true,
		IssuedAt: "2027-01-01T09:00:00Z", ExpiresAt: "2027-01-01T09:05:00Z", Signature: contracts.FreshSignInProofV1Signature{KeyId: "accounts.ed25519.1", Value: "00"}})
	body := `{"proof":` + string(raw) + `}`
	if w := do(t, h, "POST", "/accounts/v1/operator-token", body, nil, s, c); w.Code == 200 {
		t.Fatal("no CSRF header")
	}
	if w := do(t, h, "POST", "/accounts/v1/operator-token", `{"proof":`+string(raw)+`,"tenant_id":"ten_evil"}`, csrfHdr(c), s, c); w.Code != 400 {
		t.Fatalf("a tenant in the body: %d", w.Code)
	}
	w := do(t, h, "POST", "/accounts/v1/operator-token", body, csrfHdr(c), s, c)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"token":"a.b.c"`) || !strings.Contains(w.Body.String(), `"expires_at":"2027-01-01T09:05:00Z"`) {
		t.Fatalf("exchange: %d %s", w.Code, w.Body)
	}
}
