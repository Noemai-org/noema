package main

// SEC-21-1b (A2276; REQ-SEC-005, REQ-TRU-009; INV-03, INV-29; SoT §47.4, F-5; SYNTHETIC keys). The confirmation stores verify the signature Trust put on a request with what the composition holds of
// Trust's identity: the public key directory custody publishes (EnvGrantPublicKeyDir, the rotation overlap EnvGrantKeyMaxActive), read when the first answer needs it (the directory is written
// when Trust's keys are opened, which may come after the route is built). Without the two settings there is no verifier and no route (a named gap); a directory that cannot be read refuses every
// answer. Nothing signs here.

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/trust/grants"
)

func contractsSig(keyID, value string) contracts.CommonV1Sig {
	return contracts.CommonV1Sig{KeyId: keyID, Value: value}
}

func trustKeys(t *testing.T) (signer grants.Signer, signing, public string) {
	t.Helper()
	signing, public = t.TempDir(), t.TempDir()
	for _, v := range []string{"1", "2"} {
		if err := os.WriteFile(signing+"/trust.ed25519."+v+".key", []byte(strings.Repeat(v+"a", 32)+"\n"), 0o400); err != nil {
			t.Fatal(err)
		}
	}
	s, err := loadGrantSigner(signing, public, 2)
	if err != nil {
		t.Fatal(err)
	}
	return s, signing, public
}

func requestVerifierBody() grants.ConfirmationRequestBody {
	return grants.ConfirmationRequestBody{TenantID: "ten_aa", PrincipalID: "prn_1", RequesterID: "prn_1", IntentID: "int_1", ConfirmationRequestID: "cfr_01SYNTH", BindingHash: "sha256:" + strings.Repeat("ab", 32), CapabilityID: "synth.cap.apply_effect",
		ApproverRequirement: "MAKER_CHECKER", ExpiresAt: grants.RequestExpiry(time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC))}
}

func TestTheRequestVerifierReadsTrustsPublicKeyDirectoryAndVerifiesWhatTrustSigned(t *testing.T) {
	s, _, public := trustKeys(t)
	e := envMap{EnvGrantPublicKeyDir: public, EnvGrantKeyMaxActive: "2"}
	v, err := newRequestVerifier(Env{Getenv: e.get})
	if err != nil {
		t.Fatal(err)
	}
	body := requestVerifierBody()
	sig, err := grants.SignConfirmationRequestBody(context.Background(), s, body)
	if err != nil {
		t.Fatal(err)
	}
	if err := v.VerifyConfirmationRequestBody(body, sig); err != nil {
		t.Fatalf("a request Trust signed: %v", err)
	}
	body.ApprovalPacketHash = "sha256:" + strings.Repeat("cd", 32)
	if err := v.VerifyConfirmationRequestBody(body, sig); !errors.Is(err, grants.ErrSignature) {
		t.Fatalf("a changed body: %v, want ErrSignature", err)
	}
}

func TestTheRequestVerifierNeedsBothSettingsAndRefusesWhenTheDirectoryCannotBeRead(t *testing.T) {
	for name, e := range map[string]envMap{
		"no directory":  {EnvGrantKeyMaxActive: "2"},
		"no overlap":    {EnvGrantPublicKeyDir: t.TempDir()},
		"a bad overlap": {EnvGrantPublicKeyDir: t.TempDir(), EnvGrantKeyMaxActive: "0"},
	} {
		if _, err := newRequestVerifier(Env{Getenv: e.get}); err == nil {
			t.Errorf("%s: a verifier was built", name)
		}
	}
	s, _, _ := trustKeys(t)
	v, err := newRequestVerifier(Env{Getenv: envMap{EnvGrantPublicKeyDir: t.TempDir() + "/absent", EnvGrantKeyMaxActive: "2"}.get})
	if err != nil {
		t.Fatal(err)
	}
	body := requestVerifierBody()
	sig, _ := grants.SignConfirmationRequestBody(context.Background(), s, body)
	if err := v.VerifyConfirmationRequestBody(body, sig); err == nil {
		t.Fatal("a signature verified with no key directory")
	}
}

// The directory is read at the first answer, not when the route is built, and a failure is not cached: a directory that is filled in later is read then.
func TestTheRequestVerifierReadsTheDirectoryAtTheFirstUseAndDoesNotCacheAFailure(t *testing.T) {
	s, signing, _ := trustKeys(t)
	public := t.TempDir() + "/later"
	v, err := newRequestVerifier(Env{Getenv: envMap{EnvGrantPublicKeyDir: public, EnvGrantKeyMaxActive: "2"}.get})
	if err != nil {
		t.Fatal(err)
	}
	body := requestVerifierBody()
	sig, _ := grants.SignConfirmationRequestBody(context.Background(), s, body)
	if err := v.VerifyConfirmationRequestBody(body, sig); err == nil {
		t.Fatal("verified before the directory existed")
	}
	if err := os.MkdirAll(public, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := loadGrantSigner(signing, public, 2); err != nil {
		t.Fatal(err)
	}
	if err := v.VerifyConfirmationRequestBody(body, sig); err != nil {
		t.Fatalf("after the directory was filled: %v", err)
	}
}

// SR M8 (A2276; INV-29): a verifier that was never built accepts nothing. A nil *requestVerifier is what a store holds when the composition could not build one, and it must refuse (fail closed), not accept.
func TestANilRequestVerifierRefusesEveryRequestBody(t *testing.T) {
	var v *requestVerifier
	if err := v.VerifyConfirmationRequestBody(requestVerifierBody(), contractsSig("trust.ed25519.1", strings.Repeat("00", 64))); !errors.Is(err, grants.ErrSignature) {
		t.Fatalf("a nil verifier: %v, want ErrSignature", err)
	}
	if err := v.VerifyConfirmationRequestBody(grants.ConfirmationRequestBody{}, contractsSig("", "")); !errors.Is(err, grants.ErrSignature) {
		t.Fatalf("a nil verifier, an empty body and no signature: %v, want ErrSignature", err)
	}
}
