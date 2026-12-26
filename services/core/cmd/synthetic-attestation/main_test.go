package main

// The SYNTHETIC attestation stand-in (design v4.3 §5.2; A2105; REQ-SEC-011; INV-12; AGENT-25). The tests check what it writes against the contract files
// themselves (contracts/schemas), not against the stand-in's own copy of their forms, and check the signature with the service's public key only.

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
)

var epoch = time.Date(2026, 12, 25, 9, 0, 0, 0, time.UTC)

func keyDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	var out bytes.Buffer
	if err := run([]string{"keygen", "-dir", dir}, &out, &out, clock.NewManual(epoch)); err != nil {
		t.Fatal(err)
	}
	return dir
}

func publicKey(t *testing.T, dir string) ed25519.PublicKey {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, publicFile))
	if err != nil {
		t.Fatal(err)
	}
	blk, _ := pem.Decode(b)
	if blk == nil {
		t.Fatal("public.pem is not PEM")
	}
	k, err := x509.ParsePKIXPublicKey(blk.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	pk, ok := k.(ed25519.PublicKey)
	if !ok {
		t.Fatalf("public key is %T, want Ed25519", k)
	}
	return pk
}

// args is a complete, valid issue; over replaces flags by name.
func args(dir string, over map[string]string) []string {
	base := [][2]string{
		{"-key", filepath.Join(dir, privateFile)}, {"-key-id", "ats.ed25519.1"}, {"-issuer", "ats_SYNTHETIC01"}, {"-aud", "synthetic-noema"},
		{"-tenant", "ten_SYNTHETIC01"}, {"-principal", "usr_SYNTHETIC01"}, {"-kind", "HUMAN"}, {"-interaction", "itr_SYNTHETIC01"},
		{"-channel", "synthetic.chat"}, {"-sign-in-issuer", "idi_SYNTHETIC01"}, {"-sign-in-strength", "synthetic.strong"}, {"-signed-in-ago", "2m"},
		{"-deployment-key", "agk_SYNTHETICKEY"}, {"-ttl", "5m"},
	}
	out := []string{"issue"}
	for _, kv := range base {
		v, ok := over[kv[0]]
		if !ok {
			v = kv[1]
		}
		if v == "<omit>" {
			continue
		}
		out = append(out, kv[0], v)
	}
	return out
}

func issueOne(t *testing.T, dir string, over map[string]string) (contracts.AttestationPassV1, []byte, string) {
	t.Helper()
	var out, notice bytes.Buffer
	if err := run(args(dir, over), &out, &notice, clock.NewManual(epoch)); err != nil {
		t.Fatalf("issue: %v", err)
	}
	header := strings.TrimSuffix(out.String(), "\n")
	raw, err := base64.RawURLEncoding.DecodeString(header)
	if err != nil {
		t.Fatalf("the header value is not unpadded base64url: %v", err)
	}
	var p contracts.AttestationPassV1
	if err := json.Unmarshal(raw, &p); err != nil {
		t.Fatalf("the pass does not decode into attestation-pass.v1: %v", err)
	}
	return p, raw, notice.String()
}

// schemaPattern reads a $defs pattern from a contract file, so the test checks against the contract, not against main.go's copy.
func schemaPattern(t *testing.T, file, def string) *regexp.Regexp {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "contracts", "schemas", file))
	if err != nil {
		t.Fatal(err)
	}
	var s struct {
		Defs map[string]struct {
			Pattern string   `json:"pattern"`
			Enum    []string `json:"enum"`
		} `json:"$defs"`
		Props map[string]struct {
			Pattern string `json:"pattern"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(b, &s); err != nil {
		t.Fatal(err)
	}
	p := s.Defs[def].Pattern
	if p == "" {
		p = s.Props[def].Pattern
	}
	if p == "" {
		t.Fatalf("%s has no pattern for %s", file, def)
	}
	return regexp.MustCompile(p)
}

// A2105: the pass it issues is a valid attestation-pass.v1, every member in the contract's own form.
func TestThePassIsAnAttestationPassInTheContractsForm(t *testing.T) {
	dir := keyDir(t)
	p, raw, _ := issueOne(t, dir, nil)
	const common, v3, pass = "agent-access-common.v1.json", "common.v3.json", "attestation-pass.v1.json"
	checks := []struct {
		file, def, val string
	}{
		{common, "AttestationPassId", string(p.PassId)}, {common, "AttestationServiceId", string(p.Issuer)}, {v3, "TenantId", string(p.TenantId)},
		{v3, "PrincipalId", string(p.ActingPrincipal.PrincipalId)}, {common, "InteractionId", string(p.InteractionId)}, {pass, "channel", p.Channel},
		{common, "IssuerRef", string(p.SignIn.Issuer)}, {common, "SignInStrength", string(p.SignIn.Strength)},
		{v3, "AgentKeyId", string(p.PermittedDeploymentKey)}, {v3, "Timestamp", string(p.IssuedAt)}, {v3, "Timestamp", string(p.ExpiresAt)},
		{v3, "Timestamp", string(p.SignIn.SignedInAt)}, {pass, "schema_version", p.SchemaVersion},
	}
	for _, c := range checks {
		if !schemaPattern(t, c.file, c.def).MatchString(c.val) {
			t.Errorf("%s = %q is not in the form %s#/$defs/%s states", c.def, c.val, c.file, c.def)
		}
	}
	if p.IssuedAt != "2026-12-25T09:00:00Z" || p.ExpiresAt != "2026-12-25T09:05:00Z" || p.SignIn.SignedInAt != "2026-12-25T08:58:00Z" {
		t.Errorf("times from the injected clock: issued %s, expires %s, signed in %s", p.IssuedAt, p.ExpiresAt, p.SignIn.SignedInAt)
	}
	canon, err := crypto.CanonicalJSON(p)
	if err != nil || !bytes.Equal(canon, raw) {
		t.Errorf("the header holds the pass's RFC 8785 bytes, exactly (err %v)", err)
	}
}

// A2105, design §5.2: signed by the service with its own key; the service's public key verifies it, over the label, a 0x00 byte and the pass without sig.value.
func TestThePassIsSignedByTheServiceKey(t *testing.T) {
	dir := keyDir(t)
	p, _, _ := issueOne(t, dir, nil)
	sig, err := hex.DecodeString(p.Sig.Value)
	if err != nil || len(sig) != ed25519.SignatureSize || p.Sig.Value != strings.ToLower(p.Sig.Value) {
		t.Fatalf("sig.value is %d bytes of lower-case hex (err %v)", len(sig), err)
	}
	if p.Sig.KeyId != "ats.ed25519.1" {
		t.Fatalf("sig.key_id %q", p.Sig.KeyId)
	}
	body, err := crypto.CanonicalJSON(map[string]any{
		"schema_version": p.SchemaVersion, "pass_id": p.PassId, "issuer": p.Issuer, "audience": p.Audience, "tenant_id": p.TenantId,
		"acting_principal": p.ActingPrincipal, "interaction_id": p.InteractionId, "channel": p.Channel, "sign_in": p.SignIn,
		"permitted_deployment_key": p.PermittedDeploymentKey, "issued_at": p.IssuedAt, "expires_at": p.ExpiresAt, "sig": map[string]string{"key_id": p.Sig.KeyId},
	})
	if err != nil {
		t.Fatal(err)
	}
	msg := append(append([]byte("noema/attestation-pass/v1"), 0x00), body...)
	pk := publicKey(t, dir)
	if !ed25519.Verify(pk, msg, sig) {
		t.Fatal("the service's public key does not verify the pass over label, 0x00 and the pass without sig.value")
	}
	// Any change to a signed member breaks the signature: the agent that carries the pass cannot change it (design §5.2).
	for name, mutate := range map[string]func(*contracts.AttestationPassV1){
		"principal":      func(q *contracts.AttestationPassV1) { q.ActingPrincipal.PrincipalId = "usr_SYNTHETIC02" },
		"tenant":         func(q *contracts.AttestationPassV1) { q.TenantId = "ten_SYNTHETIC02" },
		"interaction":    func(q *contracts.AttestationPassV1) { q.InteractionId = "itr_SYNTHETIC02" },
		"deployment key": func(q *contracts.AttestationPassV1) { q.PermittedDeploymentKey = "agk_SYNTHETICOTHER" },
		"expiry":         func(q *contracts.AttestationPassV1) { q.ExpiresAt = "2026-12-25T10:05:00Z" },
		"sign-in":        func(q *contracts.AttestationPassV1) { q.SignIn.Strength = "synthetic.stronger" },
		"key id":         func(q *contracts.AttestationPassV1) { q.Sig.KeyId = "ats.ed25519.2" },
		"kind":           func(q *contracts.AttestationPassV1) { q.ActingPrincipal.Kind = "SERVICE_IDENTITY" },
		"audience":       func(q *contracts.AttestationPassV1) { q.Audience = "elsewhere" },
	} {
		q := p
		mutate(&q)
		m, err := SignedMessage(q)
		if err != nil {
			t.Fatal(err)
		}
		if ed25519.Verify(pk, m, sig) {
			t.Errorf("a pass with its %s changed still verifies", name)
		}
	}
	if m, _ := SignedMessage(p); !bytes.Equal(m, msg) {
		t.Error("SignedMessage is not label, 0x00 and the pass without sig.value")
	}
}

// A2105: synthetic principals only, and every output says SYNTHETIC.
func TestItHoldsSyntheticPrincipalsOnly(t *testing.T) {
	dir := keyDir(t)
	for _, flagName := range []string{"-issuer", "-tenant", "-principal", "-interaction", "-sign-in-issuer"} {
		real := map[string]string{"-issuer": "ats_acme01", "-tenant": "ten_acme01", "-principal": "usr_88213", "-interaction": "itr_42abc", "-sign-in-issuer": "idi_corp01"}[flagName]
		var out bytes.Buffer
		err := run(args(dir, map[string]string{flagName: real}), &out, &out, clock.NewManual(epoch))
		if err == nil || out.Len() != 0 {
			t.Errorf("%s %s without SYNTHETIC: issued (err %v, output %q)", flagName, real, err, out.String())
		}
	}
	p, _, notice := issueOne(t, dir, nil)
	if !strings.HasPrefix(string(p.PassId), "atp_SYNTHETIC") || !strings.HasPrefix(notice, "SYNTHETIC attestation pass "+string(p.PassId)) {
		t.Errorf("the pass ID %q and the notice %q must both say SYNTHETIC", p.PassId, notice)
	}
}

// Every input is required; none has a default (A2101). A malformed one is refused, and nothing is printed.
func TestEveryInputIsRequired(t *testing.T) {
	dir := keyDir(t)
	cases := map[string]map[string]string{
		"no key": {"-key": "<omit>"}, "no key id": {"-key-id": "<omit>"}, "an hmac key id": {"-key-id": "ats.hmac.1"}, "no audience": {"-aud": "<omit>"},
		"no kind": {"-kind": "<omit>"}, "an unknown kind": {"-kind": "ROBOT"}, "no interaction": {"-interaction": "<omit>"}, "no channel": {"-channel": "<omit>"},
		"an upper-case channel": {"-channel": "Chat"}, "no strength": {"-sign-in-strength": "<omit>"}, "no sign-in time": {"-signed-in-ago": "<omit>"},
		"a sign-in in the future": {"-signed-in-ago": "-1m"}, "no deployment key": {"-deployment-key": "<omit>"}, "a bad deployment key": {"-deployment-key": "agk_x"},
		"no ttl": {"-ttl": "<omit>"}, "a ttl under a second": {"-ttl": "500ms"}, "a principal with a newline": {"-principal": "usr_SYNTHETIC01\n"},
	}
	for name, over := range cases {
		var out, notice bytes.Buffer
		if err := run(args(dir, over), &out, &notice, clock.NewManual(epoch)); err == nil || out.Len() != 0 {
			t.Errorf("%s: issued (err %v, output %q)", name, err, out.String())
		}
	}
	var out bytes.Buffer
	if err := run(append(args(dir, nil), "extra"), &out, &out, clock.NewManual(epoch)); err == nil {
		t.Error("an extra argument is accepted")
	}
}

// The key: Ed25519 only, never replaced in place, the private file readable by its owner only, and never printed.
func TestTheKey(t *testing.T) {
	dir := keyDir(t)
	fi, err := os.Stat(filepath.Join(dir, privateFile))
	if err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("private.pem mode %v (err %v)", fi.Mode().Perm(), err)
	}
	var out bytes.Buffer
	if err := run([]string{"keygen", "-dir", dir}, &out, &out, clock.NewManual(epoch)); err == nil {
		t.Error("keygen replaced a key in place")
	}
	priv, _ := os.ReadFile(filepath.Join(dir, privateFile))
	var all bytes.Buffer
	if err := run(args(dir, nil), &all, &all, clock.NewManual(epoch)); err != nil {
		t.Fatal(err)
	}
	blk, _ := pem.Decode(priv)
	if bytes.Contains(all.Bytes(), priv) || bytes.Contains(all.Bytes(), []byte(base64.StdEncoding.EncodeToString(blk.Bytes))) {
		t.Error("the private key appears in the output")
	}
	other := t.TempDir()
	if err := os.WriteFile(filepath.Join(other, privateFile), pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: ecdsaPKCS8(t)}), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := run(args(other, nil), &out, &out, clock.NewManual(epoch)); err == nil {
		t.Error("a P-256 key signs a pass; only Ed25519 may")
	}
}

// A2105: never in the product. The core image does not build it, and no core package names it.
func TestItIsNeverInTheProduct(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "Dockerfile"))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(b, []byte("synthetic-attestation")) || bytes.Contains(b, []byte("./cmd/...")) {
		t.Error("the core image builds the stand-in")
	}
	root := filepath.Join("..", "..")
	err = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.Contains(filepath.ToSlash(path), "cmd/synthetic-attestation/") {
			return nil
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if bytes.Contains(src, []byte("cmd/synthetic-attestation")) {
			t.Errorf("%s names the stand-in", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func ecdsaPKCS8(t *testing.T) []byte {
	t.Helper()
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	b, err := x509.MarshalPKCS8PrivateKey(k)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
