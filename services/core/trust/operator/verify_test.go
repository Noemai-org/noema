package operator_test

// TRU-22 (REQ-TRU-017, REQ-SEC-001; INV-12, INV-25; SoT v1.18 §39, BD-17; docs/design/operator-role.md sections 3 and 4): the operator token. It is its own ES256 token with the audience `operator`; a
// session token, an approval token and an agent credential are all refused as one. The core reads the operator, the tenant, the permissions, the strength of the login, the action the token is for and
// the once-only id from the verified token and from nothing else. Keys and tokens are SYNTHETIC, made in the test. The expected action hash is computed here by hand, from the RFC 8785 text, so the
// pin does not depend on the code under test.

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math/big"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/trust/modes"
	"github.com/Noemai-org/noema/services/core/trust/operator"
)

const (
	issuer   = "x-operator-idp" // SYNTHETIC
	kid      = "k1"
	lifetime = 10 * time.Minute
	skew     = 30 * time.Second
	tenant   = "ten_aa"
	capID    = "tst.cap.example_write"
)

var epoch = time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC)

// policy is a SYNTHETIC test policy. The real values are the Founders' (AGENT-16); none is in the package.
var policy = operator.Policy{MaxAge: 5 * time.Minute, AllowedAMR: []string{"pwd", "hwk", "otp"}, PossessionAMR: []string{"hwk"}}

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

func newKey(t testing.TB) *ecdsa.PrivateKey {
	t.Helper()
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func lowS(s *big.Int) *big.Int {
	n := elliptic.P256().Params().N
	if s.Cmp(new(big.Int).Rsh(n, 1)) > 0 {
		return new(big.Int).Sub(n, s)
	}
	return s
}

func mint(t testing.TB, key *ecdsa.PrivateKey, header, claims map[string]any) string {
	t.Helper()
	hb, _ := json.Marshal(header)
	cb, _ := json.Marshal(claims)
	signing := b64(hb) + "." + b64(cb)
	sum := sha256.Sum256([]byte(signing))
	r, s, err := ecdsa.Sign(rand.Reader, key, sum[:])
	if err != nil {
		t.Fatal(err)
	}
	sig := make([]byte, 64)
	r.FillBytes(sig[:32])
	lowS(s).FillBytes(sig[32:])
	return signing + "." + b64(sig)
}

func goodHeader() map[string]any { return map[string]any{"alg": "ES256", "kid": kid, "typ": "JWT"} }

// request is the SYNTHETIC change the tokens are for: raise a capability that has no setting to ASSISTED.
func request() contracts.ModeChangeRequestV1 {
	return contracts.ModeChangeRequestV1{SchemaVersion: contracts.ModeChangeRequestV1SchemaVersion10, CapabilityId: capID, Segment: "", ExpectedVersion: 0, ReadEnabled: true, WriteMode: "ASSISTED"}
}

// handHash is the action hash worked out by hand: the SHA-256 of the RFC 8785 text of the tenant and the request's members, keys in order, no space.
func handHash(text string) string {
	sum := sha256.Sum256([]byte(text))
	return "sha256:" + hex.EncodeToString(sum[:])
}

const requestText = `{"capability_id":"tst.cap.example_write","expected_version":0,"read_enabled":true,"schema_version":"1.0","segment":"","tenant_id":"ten_aa","write_mode":"ASSISTED"}`

func goodClaims(t testing.TB) map[string]any {
	t.Helper()
	h, err := operator.ActionHash(tenant, request())
	if err != nil {
		t.Fatal(err)
	}
	return map[string]any{
		"iss": issuer, "aud": "operator", "sub": "op_synthetic_1", "tenant_id": tenant, "jti": "jti_0001",
		"iat": epoch.Unix(), "exp": epoch.Add(lifetime).Unix(), "auth_time": epoch.Add(-time.Minute).Unix(), "amr": []string{"pwd", "hwk"},
		"permissions": []string{"mode.change"}, "action_hash": h,
	}
}

func verifierWith(t testing.TB, key *ecdsa.PrivateKey, mutate func(*operator.Config)) *operator.Verifier {
	t.Helper()
	cfg := operator.Config{Keys: map[string]*ecdsa.PublicKey{kid: &key.PublicKey}, Issuer: issuer, MaxLifetime: lifetime, Skew: skew, Policy: policy, Clock: clock.NewManual(epoch)}
	if mutate != nil {
		mutate(&cfg)
	}
	v, err := operator.NewVerifier(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func verifier(t testing.TB, key *ecdsa.PrivateKey) *operator.Verifier {
	return verifierWith(t, key, nil)
}

func TestTheActionHashIsTheSHA256OfTheRFC8785TextOfTheTenantAndTheRequest(t *testing.T) { // REQ-TRU-017, INV-12
	got, err := operator.ActionHash(tenant, request())
	if err != nil {
		t.Fatal(err)
	}
	if want := handHash(requestText); got != want {
		t.Fatalf("hash %s, want %s", got, want)
	}
	nb, na := contracts.CommonV2Timestamp("2026-12-23T00:00:00Z"), contracts.CommonV2Timestamp("2026-12-24T00:00:00Z")
	r := request()
	r.NotBefore, r.NotAfter = &nb, &na
	got, err = operator.ActionHash(tenant, r)
	if err != nil {
		t.Fatal(err)
	}
	want := handHash(`{"capability_id":"tst.cap.example_write","expected_version":0,"not_after":"2026-12-24T00:00:00Z","not_before":"2026-12-23T00:00:00Z","read_enabled":true,"schema_version":"1.0","segment":"","tenant_id":"ten_aa","write_mode":"ASSISTED"}`)
	if got != want {
		t.Fatalf("hash with a window %s, want %s", got, want)
	}
}

func TestEveryMemberOfTheActionChangesTheHash(t *testing.T) { // REQ-TRU-017: a token for one change is refused for another
	base, _ := operator.ActionHash(tenant, request())
	seen := map[string]string{base: "base"}
	nb, na := contracts.CommonV2Timestamp("2026-12-23T00:00:00Z"), contracts.CommonV2Timestamp("2026-12-24T00:00:00Z")
	for name, f := range map[string]func(*contracts.ModeChangeRequestV1){
		"capability": func(r *contracts.ModeChangeRequestV1) { r.CapabilityId = "tst.cap.other_write" },
		"segment":    func(r *contracts.ModeChangeRequestV1) { r.Segment = "gold" },
		"version":    func(r *contracts.ModeChangeRequestV1) { r.ExpectedVersion = 1 },
		"read":       func(r *contracts.ModeChangeRequestV1) { r.ReadEnabled = false; r.WriteMode = "OFF" },
		"write":      func(r *contracts.ModeChangeRequestV1) { r.WriteMode = "GOVERNED" },
		"not_before": func(r *contracts.ModeChangeRequestV1) { r.NotBefore = &nb },
		"not_after":  func(r *contracts.ModeChangeRequestV1) { r.NotAfter = &na },
	} {
		r := request()
		f(&r)
		h, err := operator.ActionHash(tenant, r)
		if err != nil {
			t.Fatal(name, err)
		}
		if prev, dup := seen[h]; dup {
			t.Errorf("%s has the hash of %s", name, prev)
		}
		seen[h] = name
	}
	if other, _ := operator.ActionHash("ten_bb", request()); other == base {
		t.Error("the tenant is not in the hash")
	}
}

func TestAGoodTokenGivesTheVerifiedOperatorAndNothingElseDoes(t *testing.T) { // REQ-TRU-017, INV-12
	key := newKey(t)
	got, err := verifier(t, key).Verify(mint(t, key, goodHeader(), goodClaims(t)), tenant, request())
	if err != nil {
		t.Fatal(err)
	}
	want := modes.Operator{PrincipalID: "operator:op_synthetic_1", TenantID: tenant, Permissions: []string{"mode.change"}, Assurance: modes.AssuranceStepUp}
	if got.Operator.PrincipalID != want.PrincipalID || got.Operator.TenantID != want.TenantID || got.Operator.Assurance != want.Assurance || len(got.Operator.Permissions) != 1 || got.Operator.Permissions[0] != "mode.change" {
		t.Fatalf("operator %+v, want %+v", got.Operator, want)
	}
	if got.Operator.TokenID != "jti_0001" {
		t.Fatalf("the once-only id is %q", got.Operator.TokenID)
	}
}

func TestTheStrengthOfTheLoginIsJudgedByThePolicyAndOtherwiseIsSessionStrength(t *testing.T) { // REQ-TRU-017, INV-25; design note section 4
	key := newKey(t)
	for name, c := range map[string]struct {
		mutate func(map[string]any)
		policy *operator.Policy
		want   modes.Assurance
	}{
		"fresh with a possession factor":    {func(c map[string]any) {}, nil, modes.AssuranceStepUp},
		"exactly as old as the policy says": {func(c map[string]any) { c["auth_time"] = epoch.Add(-policy.MaxAge).Unix() }, nil, modes.AssuranceStepUp},
		"one second too old":                {func(c map[string]any) { c["auth_time"] = epoch.Add(-policy.MaxAge - time.Second).Unix() }, nil, modes.AssuranceSession},
		"a login in the future":             {func(c map[string]any) { c["auth_time"] = epoch.Add(time.Second).Unix() }, nil, modes.AssuranceSession},
		"no possession factor":              {func(c map[string]any) { c["amr"] = []string{"pwd", "otp"} }, nil, modes.AssuranceSession},
		"a factor the policy does not list": {func(c map[string]any) { c["amr"] = []string{"hwk", "sms"} }, nil, modes.AssuranceSession},
		"a factor with another spelling":    {func(c map[string]any) { c["amr"] = []string{"HWK"} }, nil, modes.AssuranceSession},
		"no policy at all":                  {func(c map[string]any) {}, &operator.Policy{}, modes.AssuranceSession},
	} {
		cl := goodClaims(t)
		c.mutate(cl)
		v := verifier(t, key)
		if c.policy != nil {
			v = verifierWith(t, key, func(cfg *operator.Config) { cfg.Policy = *c.policy })
		}
		got, err := v.Verify(mint(t, key, goodHeader(), cl), tenant, request())
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if got.Operator.Assurance != c.want {
			t.Errorf("%s: assurance %s, want %s", name, got.Operator.Assurance, c.want)
		}
	}
}

func TestATokenOfAnotherKindIsNotAnOperatorToken(t *testing.T) { // REQ-TRU-017, INV-12, INV-25: own audience
	key := newKey(t)
	for _, aud := range []string{"approver", string(session.RoleEndUser), string(session.RoleOps), string(session.RoleAudit), "agent", "core", "Operator", "operator ", ""} {
		cl := goodClaims(t)
		cl["aud"] = aud
		if _, err := verifier(t, key).Verify(mint(t, key, goodHeader(), cl), tenant, request()); !errors.Is(err, operator.ErrInvalid) {
			t.Errorf("audience %q: err %v", aud, err)
		}
	}
	// the claims of a session token (a roles list, no permissions, no action) are not enough
	cl := goodClaims(t)
	delete(cl, "action_hash")
	cl["roles"] = []string{"ops"}
	if _, err := verifier(t, key).Verify(mint(t, key, goodHeader(), cl), tenant, request()); !errors.Is(err, operator.ErrInvalid) {
		t.Errorf("a session-shaped token: err %v", err)
	}
}

func TestEveryTokenTheCoreWillNotAcceptIsOneError(t *testing.T) { // REQ-TRU-017, INV-12: a caller learns nothing about which check failed
	key, other := newKey(t), newKey(t)
	cases := map[string]func() string{
		"signed by another key": func() string { return mint(t, other, goodHeader(), goodClaims(t)) },
		"unknown kid":           func() string { h := goodHeader(); h["kid"] = "k9"; return mint(t, key, h, goodClaims(t)) },
		"alg none":              func() string { h := goodHeader(); h["alg"] = "none"; return mint(t, key, h, goodClaims(t)) },
		"alg HS256":             func() string { h := goodHeader(); h["alg"] = "HS256"; return mint(t, key, h, goodClaims(t)) },
		"a header that names its key": func() string {
			h := goodHeader()
			h["jwk"] = map[string]any{"kty": "EC"}
			return mint(t, key, h, goodClaims(t))
		},
		"a critical header": func() string { h := goodHeader(); h["crit"] = []string{"exp"}; return mint(t, key, h, goodClaims(t)) },
		"another issuer":    func() string { c := goodClaims(t); c["iss"] = "x-other"; return mint(t, key, goodHeader(), c) },
		"expired": func() string {
			c := goodClaims(t)
			c["exp"] = epoch.Add(-skew - time.Second).Unix()
			c["iat"] = epoch.Add(-lifetime).Unix()
			return mint(t, key, goodHeader(), c)
		},
		"issued in the future": func() string {
			c := goodClaims(t)
			c["iat"] = epoch.Add(skew + time.Second).Unix()
			c["exp"] = epoch.Add(skew + time.Second + lifetime).Unix()
			return mint(t, key, goodHeader(), c)
		},
		"a lifetime above the maximum": func() string {
			c := goodClaims(t)
			c["exp"] = epoch.Add(lifetime + time.Second).Unix()
			return mint(t, key, goodHeader(), c)
		},
		"no expiry":            func() string { c := goodClaims(t); delete(c, "exp"); return mint(t, key, goodHeader(), c) },
		"no issue time":        func() string { c := goodClaims(t); delete(c, "iat"); return mint(t, key, goodHeader(), c) },
		"no login time":        func() string { c := goodClaims(t); delete(c, "auth_time"); return mint(t, key, goodHeader(), c) },
		"a login time of zero": func() string { c := goodClaims(t); c["auth_time"] = 0; return mint(t, key, goodHeader(), c) },
		"a login after the token": func() string {
			c := goodClaims(t)
			c["auth_time"] = epoch.Add(time.Hour).Unix()
			return mint(t, key, goodHeader(), c)
		},
		"no factors": func() string { c := goodClaims(t); delete(c, "amr"); return mint(t, key, goodHeader(), c) },
		"an empty factor": func() string {
			c := goodClaims(t)
			c["amr"] = []string{"pwd", ""}
			return mint(t, key, goodHeader(), c)
		},
		"no once-only id":             func() string { c := goodClaims(t); delete(c, "jti"); return mint(t, key, goodHeader(), c) },
		"an empty once-only id":       func() string { c := goodClaims(t); c["jti"] = ""; return mint(t, key, goodHeader(), c) },
		"a once-only id with a space": func() string { c := goodClaims(t); c["jti"] = "a b"; return mint(t, key, goodHeader(), c) },
		"a once-only id too long": func() string {
			c := goodClaims(t)
			c["jti"] = strings.Repeat("a", 129)
			return mint(t, key, goodHeader(), c)
		},
		"no subject": func() string { c := goodClaims(t); delete(c, "sub"); return mint(t, key, goodHeader(), c) },
		"a subject that is not an operator name": func() string {
			c := goodClaims(t)
			c["sub"] = "operator:x y"
			return mint(t, key, goodHeader(), c)
		},
		"a subject that spells another kind": func() string { c := goodClaims(t); c["sub"] = "operator:op1"; return mint(t, key, goodHeader(), c) },
		"a subject too long": func() string {
			c := goodClaims(t)
			c["sub"] = strings.Repeat("a", 65)
			return mint(t, key, goodHeader(), c)
		},
		"no tenant":                  func() string { c := goodClaims(t); delete(c, "tenant_id"); return mint(t, key, goodHeader(), c) },
		"a tenant that is not an ID": func() string { c := goodClaims(t); c["tenant_id"] = "aa"; return mint(t, key, goodHeader(), c) },
		"no action":                  func() string { c := goodClaims(t); delete(c, "action_hash"); return mint(t, key, goodHeader(), c) },
		"an action that is not a hash": func() string {
			c := goodClaims(t)
			c["action_hash"] = "sha256:zz"
			return mint(t, key, goodHeader(), c)
		},
		"an empty permission": func() string {
			c := goodClaims(t)
			c["permissions"] = []string{"mode.change", ""}
			return mint(t, key, goodHeader(), c)
		},
		"a repeated permission": func() string {
			c := goodClaims(t)
			c["permissions"] = []string{"mode.change", "mode.change"}
			return mint(t, key, goodHeader(), c)
		},
		"a permission that is not a list": func() string {
			c := goodClaims(t)
			c["permissions"] = "mode.change"
			return mint(t, key, goodHeader(), c)
		},
		"not three parts": func() string { return "a.b" },
		"empty":           func() string { return "" },
		"four parts":      func() string { return mint(t, key, goodHeader(), goodClaims(t)) + ".x" },
	}
	for name, f := range cases {
		if _, err := verifier(t, key).Verify(f(), tenant, request()); !errors.Is(err, operator.ErrInvalid) {
			t.Errorf("%s: err %v, want ErrInvalid", name, err)
		}
	}
}

func TestATokenThatClaimsAnotherTenantWithTheHashOfThisOneIsNotForThisRequest(t *testing.T) { // REQ-SEC-004, INV-12: the tenant of the change is the token's, so it must be the route's
	key := newKey(t)
	cl := goodClaims(t) // action_hash is for tenant ten_aa
	cl["tenant_id"] = "ten_bb"
	if _, err := verifier(t, key).Verify(mint(t, key, goodHeader(), cl), tenant, request()); !errors.Is(err, operator.ErrNotForThisRequest) {
		t.Fatalf("%v", err)
	}
}

func TestAHighSpellingOfAChangedTokenIsRefused(t *testing.T) { // INV-12; A2138 (4): either spelling of a valid signature is accepted (provider_highs_test.go), a changed token is refused under both
	key := newKey(t)
	tok := mint(t, key, goodHeader(), goodClaims(t))
	parts := strings.Split(tok, ".")
	sig, _ := base64.RawURLEncoding.DecodeString(parts[2])
	n := elliptic.P256().Params().N
	s := new(big.Int).SetBytes(sig[32:])
	high := new(big.Int).Sub(n, s)
	hs := make([]byte, 32)
	high.FillBytes(hs)
	cb, _ := base64.RawURLEncoding.DecodeString(parts[1])
	changed := strings.Replace(string(cb), "mode.change", "mode.chang_", 1)
	forged := parts[0] + "." + b64([]byte(changed)) + "." + b64(append(append([]byte{}, sig[:32]...), hs...))
	if _, err := verifier(t, key).Verify(forged, tenant, request()); !errors.Is(err, operator.ErrInvalid) {
		t.Fatalf("a changed token under the high-S twin of a signature was accepted: %v", err)
	}
}

func TestChangingAnyCharacterOfAValidTokenRefusesIt(t *testing.T) { // INV-12
	key := newKey(t)
	tok := mint(t, key, goodHeader(), goodClaims(t))
	v := verifier(t, key)
	for i := 0; i < len(tok); i++ {
		if tok[i] == '.' {
			continue
		}
		b := []byte(tok)
		b[i] = 'A'
		if b[i] == tok[i] {
			b[i] = 'B'
		}
		if _, err := v.Verify(string(b), tenant, request()); err == nil {
			t.Fatalf("position %d: a changed token was accepted", i)
		}
	}
}

func TestAValidTokenForAnotherTenantOrAnotherActionIsNotForThisRequest(t *testing.T) { // REQ-TRU-017, INV-12, REQ-SEC-004
	key := newKey(t)
	v := verifier(t, key)
	tok := mint(t, key, goodHeader(), goodClaims(t))
	if _, err := v.Verify(tok, "ten_bb", request()); !errors.Is(err, operator.ErrNotForThisRequest) {
		t.Errorf("another tenant: %v", err)
	}
	other := request()
	other.WriteMode = "GOVERNED"
	if _, err := v.Verify(tok, tenant, other); !errors.Is(err, operator.ErrNotForThisRequest) {
		t.Errorf("another action: %v", err)
	}
	other = request()
	other.CapabilityId = "tst.cap.other_write"
	if _, err := v.Verify(tok, tenant, other); !errors.Is(err, operator.ErrNotForThisRequest) {
		t.Errorf("another capability: %v", err)
	}
	// a token that is not valid at all is ErrInvalid, never ErrNotForThisRequest: the second error is only for an authentic token
	if _, err := v.Verify(tok+"x", "ten_bb", request()); !errors.Is(err, operator.ErrInvalid) || errors.Is(err, operator.ErrNotForThisRequest) {
		t.Errorf("a bad token for another tenant: %v", err)
	}
}

func TestATokenWithoutThePermissionIsStillAVerifiedOperatorThatDecideRefuses(t *testing.T) { // REQ-TRU-017: the core checks the list; it infers nothing from a name
	key := newKey(t)
	for name, perms := range map[string][]string{"none": nil, "another": {"mode.read"}, "look-alike": {"mode.change "}, "upper": {"MODE.CHANGE"}} {
		cl := goodClaims(t)
		if perms == nil {
			delete(cl, "permissions")
		} else {
			cl["permissions"] = perms
		}
		got, err := verifier(t, key).Verify(mint(t, key, goodHeader(), cl), tenant, request())
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		for _, p := range got.Operator.Permissions {
			if p == modes.PermissionModeChange {
				t.Errorf("%s: carries the permission", name)
			}
		}
	}
}

func TestAVerifierRefusesToBeBuiltWithoutWhatItNeeds(t *testing.T) { // AGENT-16: no default
	key := newKey(t)
	good := operator.Config{Keys: map[string]*ecdsa.PublicKey{kid: &key.PublicKey}, Issuer: issuer, MaxLifetime: lifetime, Skew: skew, Policy: policy, Clock: clock.NewManual(epoch)}
	p384, _ := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	for name, f := range map[string]func(*operator.Config){
		"no keys":                        func(c *operator.Config) { c.Keys = nil },
		"a nil key":                      func(c *operator.Config) { c.Keys = map[string]*ecdsa.PublicKey{kid: nil} },
		"an empty kid":                   func(c *operator.Config) { c.Keys = map[string]*ecdsa.PublicKey{"": &key.PublicKey} },
		"a key that is not P-256":        func(c *operator.Config) { c.Keys = map[string]*ecdsa.PublicKey{kid: &p384.PublicKey} },
		"no issuer":                      func(c *operator.Config) { c.Issuer = "" },
		"no lifetime":                    func(c *operator.Config) { c.MaxLifetime = 0 },
		"a negative skew":                func(c *operator.Config) { c.Skew = -time.Second },
		"a skew as long as the lifetime": func(c *operator.Config) { c.Skew = c.MaxLifetime },
		"no clock":                       func(c *operator.Config) { c.Clock = nil },
		"a policy with no age":           func(c *operator.Config) { c.Policy.MaxAge = 0 },
		"a policy with no factors":       func(c *operator.Config) { c.Policy.AllowedAMR = nil },
		"a policy with no possession":    func(c *operator.Config) { c.Policy.PossessionAMR = nil },
		"a possession factor not allowed": func(c *operator.Config) {
			c.Policy.PossessionAMR = []string{"fido"}
		},
		"an empty allowed factor": func(c *operator.Config) { c.Policy.AllowedAMR = []string{"pwd", ""} },
	} {
		c := good
		c.Policy = operator.Policy{MaxAge: policy.MaxAge, AllowedAMR: append([]string(nil), policy.AllowedAMR...), PossessionAMR: append([]string(nil), policy.PossessionAMR...)}
		f(&c)
		if _, err := operator.NewVerifier(c); err == nil {
			t.Errorf("%s: built", name)
		}
	}
	zero := good
	zero.Policy = operator.Policy{}
	if _, err := operator.NewVerifier(zero); err != nil {
		t.Errorf("no policy at all is allowed (it refuses every raise): %v", err)
	}
}
