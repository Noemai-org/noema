package main

// A1773 (A1756; TRU-15's claim list, A1531; REQ-TRU-009; INV-12, INV-25): the bench issuer binds an approval token to one decision. Given the decision's id, the approval packet's hash and the confirmation
// request's binding hash, it mints those three claims and a fresh once-only `jti` for every token, and the approval verifier of trust/approval (TRU-15) accepts the result. Nothing calls that verifier
// yet, so no behaviour of the core changes. Keys, tokens and hashes here are SYNTHETIC.

import (
	"crypto/ecdsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/trust/approval"
)

const (
	synthDecision = "dec_01ARZ3NDEKTSV4RRFFQ69G5FAV" // SYNTHETIC: dec_ and a 26-character ULID (PERD 32.3)
	synthBinding  = "sha256:0000000000000000000000000000000000000000000000000000000000000001"
	synthPacket   = "sha256:0000000000000000000000000000000000000000000000000000000000000002"
)

func decisionArgs(extra ...string) []string {
	base := []string{"-aud", "approver", "-role", "approver", "-auth-ago", "90s", "-amr", "pwd", "-amr", "hwk",
		"-decision-id", synthDecision, "-packet-hash", synthPacket, "-binding-hash", synthBinding}
	return append(base, extra...)
}

func approvalVerifier(t *testing.T, dir string, clk clock.Clock) *approval.Verifier {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, "public.pem"))
	if err != nil {
		t.Fatal(err)
	}
	pub, err := session.ParsePublicKeyPEM(b)
	if err != nil {
		t.Fatal(err)
	}
	v, err := approval.NewVerifier(approval.Config{Keys: map[string]*ecdsa.PublicKey{"idp-k1": pub}, Issuer: session.Issuer, MaxLifetime: 15 * time.Minute, Skew: 30 * time.Second, Clock: clk})
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestTheApprovalTokenCarriesTheDecisionTheBindingTheMintedJtiAndTheVerifierAcceptsIt(t *testing.T) { // REQ-TRU-009, INV-25, A1531
	dir := newKeyDir(t)
	clk := clock.NewManual(epoch)
	tok, err := mintToken(t, dir, clk, decisionArgs()...)
	if err != nil {
		t.Fatal(err)
	}
	c := claimsOf(t, tok)
	if c["decision_id"] != synthDecision || c["packet_hash"] != synthPacket || c["binding_hash"] != synthBinding {
		t.Fatalf("claims %v", c)
	}
	if jti, _ := c["jti"].(string); !regexp.MustCompile(`\Ajti_[0-9A-HJKMNP-TV-Z]{26}\z`).MatchString(jti) {
		t.Fatalf("jti %v", c["jti"])
	}
	ap, err := approvalVerifier(t, dir, clk).Verify(tok)
	if err != nil {
		t.Fatalf("the approval verifier refused the issuer's token: %v", err)
	}
	if ap.SubjectID != "usr_cust1" || ap.TenantID != "tnt_a" || ap.DecisionID != synthDecision || ap.PacketHash != synthPacket || ap.BindingHash != synthBinding || ap.JTI != c["jti"] ||
		!ap.AuthTime.Equal(epoch.Add(-90*time.Second)) || len(ap.AMR) != 2 {
		t.Fatalf("%+v", ap)
	}
}

func TestEveryApprovalTokenGetsItsOwnJtiEvenForTheSameDecision(t *testing.T) { // INV-25 (single use is per token), A832
	dir := newKeyDir(t)
	clk := clock.NewManual(epoch)
	seen := map[string]bool{}
	for i := 0; i < 20; i++ {
		tok, err := mintToken(t, dir, clk, decisionArgs()...)
		if err != nil {
			t.Fatal(err)
		}
		jti, _ := claimsOf(t, tok)["jti"].(string)
		if jti == "" || seen[jti] {
			t.Fatalf("jti %q repeated or empty at token %d", jti, i)
		}
		seen[jti] = true
	}
}

func TestTheDecisionFlagsComeTogetherAndOnlyOnAnApprovalToken(t *testing.T) { // AGENT-15, INV-12
	dir := newKeyDir(t)
	clk := clock.NewManual(epoch)
	approver := []string{"-aud", "approver", "-role", "approver", "-auth-ago", "90s", "-amr", "pwd"}
	for name, extra := range map[string][]string{
		"a decision id alone":                     append(append([]string{}, approver...), "-decision-id", synthDecision),
		"a packet hash alone":                     append(append([]string{}, approver...), "-packet-hash", synthPacket),
		"a binding hash alone":                    append(append([]string{}, approver...), "-binding-hash", synthBinding),
		"no binding hash":                         append(append([]string{}, approver...), "-decision-id", synthDecision, "-packet-hash", synthPacket),
		"a decision id that is not a decision id": decisionArgsWith("-decision-id", "usr_1"),
		"a decision id with a space":              decisionArgsWith("-decision-id", "dec_a b"),
		"a packet hash that is not a hash":        decisionArgsWith("-packet-hash", "sha256:xyz"),
		"a packet hash in upper case":             decisionArgsWith("-packet-hash", "sha256:"+upperHex()),
		"a binding hash with no prefix":           decisionArgsWith("-binding-hash", synthBinding[len("sha256:"):]),
		"a binding hash with a trailing newline":  decisionArgsWith("-binding-hash", synthBinding+"\n"),
		"an ordinary token with a decision id":    {"-decision-id", synthDecision, "-packet-hash", synthPacket, "-binding-hash", synthBinding},
		"an ordinary token with a binding hash":   {"-binding-hash", synthBinding},
		"the approver audience for another role":  {"-aud", "approver", "-role", "audit", "-auth-ago", "1m", "-amr", "pwd", "-decision-id", synthDecision, "-packet-hash", synthPacket, "-binding-hash", synthBinding},
	} {
		if tok, err := mintToken(t, dir, clk, extra...); err == nil || tok != "" {
			t.Errorf("%s: minted %q, %v", name, tok, err)
		}
	}
}

func TestAnApprovalTokenWithoutTheDecisionFlagsKeepsItsEarlierShape(t *testing.T) { // the earlier A828 token is unchanged
	dir := newKeyDir(t)
	clk := clock.NewManual(epoch)
	tok, err := mintToken(t, dir, clk, "-aud", "approver", "-role", "approver", "-auth-ago", "90s", "-amr", "pwd")
	if err != nil {
		t.Fatal(err)
	}
	c := claimsOf(t, tok)
	for _, k := range []string{"jti", "decision_id", "packet_hash", "binding_hash"} {
		if _, ok := c[k]; ok {
			t.Errorf("%s present without the decision flags", k)
		}
	}
	if _, err := approvalVerifier(t, dir, clk).Verify(tok); !errors.Is(err, approval.ErrInvalid) {
		t.Fatalf("the verifier must still refuse a token with no decision claims: %v", err)
	}
}

func decisionArgsWith(flag, value string) []string {
	args := decisionArgs()
	for i := 0; i+1 < len(args); i++ {
		if args[i] == flag {
			args[i+1] = value
		}
	}
	return args
}

func upperHex() string { return "ABCDEFABCDEFABCDEFABCDEFABCDEFABCDEFABCDEFABCDEFABCDEFABCDEFABCD" }

// EL's finding 2 on noema#1608 (PERD 32.3): the bench mints what production will see. A decision id is `dec_` and a 26-character ULID, nothing wider.
func TestADecisionIdIsDecAndAUlidAndNothingWider(t *testing.T) { // PERD 32.3, A1773
	dir := newKeyDir(t)
	clk := clock.NewManual(epoch)
	for name, id := range map[string]string{"too short": "dec_Synth1", "a lower-case ULID": "dec_01arz3ndektsv4rrffq69g5fav", "an I in the ULID": "dec_01ARZ3NDEKTSV4RRFFQ69G5FAI",
		"27 characters": "dec_01ARZ3NDEKTSV4RRFFQ69G5FAVX", "25 characters": "dec_01ARZ3NDEKTSV4RRFFQ69G5FA"} {
		if tok, err := mintToken(t, dir, clk, decisionArgsWith("-decision-id", id)...); err == nil || tok != "" {
			t.Errorf("%s: minted a token for %q, %v", name, id, err)
		}
	}
	if _, err := mintToken(t, dir, clk, decisionArgsWith("-decision-id", "dec_01ARZ3NDEKTSV4RRFFQ69G5FAV")...); err != nil {
		t.Errorf("a dec_ and a 26-character ULID was refused: %v", err)
	}
}

// Codex's list on noema#1608, the part this PR can show: the real verifier of trust/approval refuses what the issuer's token is not. These pin what the verifier already does; they are not
// a red. A replayed jti, a revoked approver and a stale packet need the Trust path that consumes the verifier and the once-only column (A832); nothing calls the verifier yet (A1808).
func TestTheRealVerifierRefusesAnApprovalTokenThatIsNotTheIssuersOrNotInTime(t *testing.T) { // REQ-TRU-009, INV-12, INV-25
	dir := newKeyDir(t)
	clk := clock.NewManual(epoch)
	good, err := mintToken(t, dir, clk, decisionArgs()...)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := approvalVerifier(t, dir, clk).Verify(good); err != nil {
		t.Fatalf("the issuer's own token: %v", err)
	}
	otherAudience, err := mintToken(t, dir, clk) // another audience: the core's, for an end user
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(good, ".")
	var claims map[string]any
	raw, _ := base64.RawURLEncoding.DecodeString(parts[1])
	if err := json.Unmarshal(raw, &claims); err != nil {
		t.Fatal(err)
	}
	claims["binding_hash"] = synthPacket // an altered binding, with the signature of the original
	altered, _ := json.Marshal(claims)
	otherDir := newKeyDir(t) // a key the verifier does not hold
	foreign, err := mintToken(t, otherDir, clk, decisionArgs()...)
	if err != nil {
		t.Fatal(err)
	}
	late := clock.NewManual(epoch.Add(time.Hour)) // past the ten-minute lifetime and the skew
	for name, c := range map[string]struct {
		token string
		clk   clock.Clock
	}{
		"another audience":    {otherAudience, clk},
		"an altered binding":  {parts[0] + "." + base64.RawURLEncoding.EncodeToString(altered) + "." + parts[2], clk},
		"another key":         {foreign, clk},
		"an expired token":    {good, late},
		"a token cut in half": {good[:len(good)/2], clk},
	} {
		if _, err := approvalVerifier(t, dir, c.clk).Verify(c.token); !errors.Is(err, approval.ErrInvalid) {
			t.Errorf("%s: %v; want approval.ErrInvalid", name, err)
		}
	}
}
