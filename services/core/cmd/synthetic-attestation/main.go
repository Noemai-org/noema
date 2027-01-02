// Command synthetic-attestation is the SYNTHETIC stand-in for an enterprise's attestation service (design v4.3 §5.2; A2105): test and benchmark equipment,
// never part of the product. The enterprise provides the real service; Noema is never one (A1945). `keygen` makes the service's Ed25519 key pair; `issue`
// writes one signed attestation pass (contracts/schemas/attestation-pass.v1.json) for one synthetic principal in one interaction, and prints it as the value
// of the Noema-Attestation-Pass header (A2213).
//
// It holds synthetic principals only: every ID it writes must contain SYNTHETIC, and it refuses any other. The private key stays in a file only its owner can
// read and is never printed. Time comes from platform/clock (INV-21).
//
// The signature: Ed25519 over the label noema/attestation-pass/v1, a 0x00 byte, and the RFC 8785 form of the pass with sig.value removed and sig.key_id kept,
// as Noema's signed objects are (platform/crypto.SigningMessage), the value in lower-case hex. The header value is the unpadded base64url form of the pass's
// RFC 8785 bytes. Both are the safer reading of a question no contract answers yet; the open-decision entry that records it is not cited by number here (OD-P-329 on docs `main` is another entry, and no other number resolves yet).
package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"flag"
	"fmt"
	"io"
	"math/big"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
)

// Label is the domain label of the pass's signed message.
const Label = "noema/attestation-pass/v1"

// Synthetic is the marker every ID this stand-in writes must carry (A2105, AGENT-25).
const Synthetic = "SYNTHETIC"

const (
	privateFile   = "private.pem"
	publicFile    = "public.pem"
	schemaVersion = "1.0"
	alnum         = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"
)

// keyIDRe is the key ID form of platform/sigverify: <identity>.ed25519.<N>.
var keyIDRe = regexp.MustCompile(`\A[a-z][a-z-]*\.ed25519\.[1-9][0-9]{0,5}\z`)

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stderr, clock.System{}); err != nil {
		fmt.Fprintln(os.Stderr, "synthetic-attestation:", err)
		os.Exit(1)
	}
}

func run(args []string, out, notice io.Writer, clk clock.Clock) error {
	if len(args) == 0 {
		return errors.New("usage: synthetic-attestation keygen -dir DIR | issue -key FILE -key-id ID -issuer ats_… -aud AUD -tenant ten_… -principal usr_… -kind KIND " +
			"-interaction itr_… -channel C -sign-in-issuer idi_… -sign-in-strength S -signed-in-ago D -deployment-key agk_… -ttl D")
	}
	switch args[0] {
	case "keygen":
		return keygen(args[1:], out)
	case "issue":
		return issue(args[1:], out, notice, clk)
	}
	return fmt.Errorf("unknown subcommand %q", args[0])
}

func keygen(args []string, out io.Writer) error {
	fs := flag.NewFlagSet("keygen", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	dir := fs.String("dir", "", "directory to write private.pem and public.pem into")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *dir == "" || fs.NArg() != 0 {
		return errors.New("keygen: -dir is required, and nothing else")
	}
	if err := os.MkdirAll(*dir, 0o700); err != nil {
		return fmt.Errorf("keygen: %w", err)
	}
	priv, pub := filepath.Join(*dir, privateFile), filepath.Join(*dir, publicFile)
	for _, p := range []string{priv, pub} {
		if _, err := os.Stat(p); err == nil {
			return fmt.Errorf("keygen: %s exists; a key is never replaced in place", p)
		}
	}
	pk, sk, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return fmt.Errorf("keygen: %w", err)
	}
	pk8, err := x509.MarshalPKCS8PrivateKey(sk)
	if err != nil {
		return fmt.Errorf("keygen: %w", err)
	}
	pkix, err := x509.MarshalPKIXPublicKey(pk)
	if err != nil {
		return fmt.Errorf("keygen: %w", err)
	}
	if err := writeNew(priv, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: pk8}), 0o600); err != nil {
		return err
	}
	if err := writeNew(pub, pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pkix}), 0o644); err != nil {
		return err
	}
	_, err = fmt.Fprintln(out, "wrote the SYNTHETIC attestation service key", pub, "and the private key beside it")
	return err
}

// writeNew creates a file that must not exist, with the given mode.
func writeNew(path string, data []byte, mode os.FileMode) (err error) {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return fmt.Errorf("keygen: %w", err)
	}
	defer func() {
		if cerr := f.Close(); err == nil && cerr != nil {
			err = fmt.Errorf("keygen: %w", cerr)
		}
	}()
	if _, err = f.Write(data); err != nil {
		return fmt.Errorf("keygen: %w", err)
	}
	return nil
}

// issueFlags are the pass's inputs. Each is required; none has a default.
type issueFlags struct {
	key, keyID, issuer, aud, tenant, principal, kind, interaction, channel, signInIssuer, strength, deploymentKey string
	signedInAgo, ttl                                                                                              time.Duration
}

func parseIssue(args []string) (issueFlags, error) {
	var f issueFlags
	fs := flag.NewFlagSet("issue", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&f.key, "key", "", "the service's private key file (PKCS#8 PEM, Ed25519)")
	fs.StringVar(&f.keyID, "key-id", "", "the key ID Noema knows the service's public key by (<identity>.ed25519.<N>)")
	fs.StringVar(&f.issuer, "issuer", "", "the attestation service ID (ats_…)")
	fs.StringVar(&f.aud, "aud", "", "Noema's configured audience value")
	fs.StringVar(&f.tenant, "tenant", "", "the tenant (ten_…)")
	fs.StringVar(&f.principal, "principal", "", "the acting principal (usr_…)")
	fs.StringVar(&f.kind, "kind", "", "the principal kind: HUMAN, ORGANISATION or SERVICE_IDENTITY")
	fs.StringVar(&f.interaction, "interaction", "", "the interaction (itr_…)")
	fs.StringVar(&f.channel, "channel", "", "the channel, as the enterprise labels it")
	fs.StringVar(&f.signInIssuer, "sign-in-issuer", "", "the enterprise login that signed the principal in (idi_…)")
	fs.StringVar(&f.strength, "sign-in-strength", "", "the sign-in strength label")
	fs.DurationVar(&f.signedInAgo, "signed-in-ago", -1, "how long before now the principal signed in")
	fs.StringVar(&f.deploymentKey, "deployment-key", "", "the one deployment key permitted to carry the pass (agk_…)")
	fs.DurationVar(&f.ttl, "ttl", 0, "how long the pass lasts")
	if err := fs.Parse(args); err != nil {
		return f, err
	}
	if fs.NArg() != 0 {
		return f, errors.New("issue: unexpected arguments")
	}
	return f, nil
}

// The member forms of the pass, as contracts/schemas/agent-access-common.v1.json and common.v3.json state them. The tests check each against those files.
var forms = map[string]*regexp.Regexp{
	"issuer":         regexp.MustCompile(`\Aats_[0-9A-Za-z]{2,32}\z`),
	"tenant":         regexp.MustCompile(`\Aten_[0-9A-Za-z]{2,32}\z`),
	"principal":      regexp.MustCompile(`\Ausr_[0-9A-Za-z]{2,32}\z`),
	"interaction":    regexp.MustCompile(`\Aitr_[0-9A-Za-z]{2,32}\z`),
	"channel":        regexp.MustCompile(`\A[a-z][a-z0-9_.-]*\z`),
	"sign-in-issuer": regexp.MustCompile(`\Aidi_[0-9A-Za-z]{2,32}\z`),
	"strength":       regexp.MustCompile(`\A[A-Za-z0-9][A-Za-z0-9._:-]*\z`),
	"deployment-key": regexp.MustCompile(`\Aagk_[0-9A-Za-z]{2,32}\z`),
}

// validKind is true when kind is one of the contract's principal kinds; the generated type holds the list, so none is written here.
func validKind(kind string) bool {
	raw, err := json.Marshal(kind)
	if err != nil {
		return false
	}
	var k contracts.AgentAccessCommonV1PrincipalKind
	return json.Unmarshal(raw, &k) == nil
}

func (f issueFlags) check() error {
	vals := map[string]string{"issuer": f.issuer, "tenant": f.tenant, "principal": f.principal, "interaction": f.interaction, "channel": f.channel,
		"sign-in-issuer": f.signInIssuer, "strength": f.strength, "deployment-key": f.deploymentKey}
	for name, re := range forms {
		if !re.MatchString(vals[name]) {
			return fmt.Errorf("issue: -%s is required, in the contract's form", name)
		}
	}
	for _, name := range []string{"issuer", "tenant", "principal", "interaction", "sign-in-issuer"} {
		if !strings.Contains(vals[name], Synthetic) {
			return fmt.Errorf("issue: -%s must contain %s: this stand-in holds synthetic principals only (A2105)", name, Synthetic)
		}
	}
	switch {
	case f.key == "" || !keyIDRe.MatchString(f.keyID):
		return errors.New("issue: -key and a -key-id of the form <identity>.ed25519.<N> are required")
	case f.aud == "":
		return errors.New("issue: -aud is required")
	case !validKind(f.kind):
		return errors.New("issue: -kind is HUMAN, ORGANISATION or SERVICE_IDENTITY")
	case f.signedInAgo < 0:
		return errors.New("issue: -signed-in-ago is required, zero or more")
	case f.ttl < time.Second:
		return errors.New("issue: -ttl is required, at least one second")
	}
	return nil
}

func readKey(path string) (ed25519.PrivateKey, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("issue: cannot read the key: %w", err)
	}
	defer func() { _ = f.Close() }() // read-only
	info, err := f.Stat()
	if err != nil {
		return nil, fmt.Errorf("issue: cannot read the key: %w", err)
	}
	if info.Mode().Perm()&0o077 != 0 { // keygen writes 0600; a key file that group or others can reach is not used
		return nil, errors.New("issue: the key file must be readable by its owner only (mode 0600 or 0400)")
	}
	raw, err := io.ReadAll(f)
	if err != nil {
		return nil, fmt.Errorf("issue: cannot read the key: %w", err)
	}
	blk, _ := pem.Decode(raw)
	if blk == nil || blk.Type != "PRIVATE KEY" {
		return nil, errors.New("issue: the key file is not a PKCS#8 PEM private key")
	}
	parsed, err := x509.ParsePKCS8PrivateKey(blk.Bytes)
	if err != nil {
		return nil, errors.New("issue: the key file does not hold a private key")
	}
	sk, ok := parsed.(ed25519.PrivateKey)
	if !ok {
		return nil, errors.New("issue: the key is not an Ed25519 private key")
	}
	return sk, nil
}

// passID is atp_SYNTHETIC followed by 16 random letters and digits.
func passID() (string, error) {
	b := make([]byte, 16)
	for i := range b {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(alnum))))
		if err != nil {
			return "", err
		}
		b[i] = alnum[n.Int64()]
	}
	return "atp_" + Synthetic + string(b), nil
}

func stamp(t time.Time) contracts.CommonV3Timestamp {
	return contracts.CommonV3Timestamp(t.UTC().Format("2006-01-02T15:04:05Z"))
}

func issue(args []string, out, notice io.Writer, clk clock.Clock) error {
	f, err := parseIssue(args)
	if err != nil {
		return err
	}
	if err := f.check(); err != nil {
		return err
	}
	sk, err := readKey(f.key)
	if err != nil {
		return err
	}
	id, err := passID()
	if err != nil {
		return fmt.Errorf("issue: %w", err)
	}
	now := clk.Now().UTC().Truncate(time.Second)
	pass := contracts.AttestationPassV1{
		SchemaVersion: schemaVersion,
		PassId:        contracts.AgentAccessCommonV1AttestationPassId(id),
		Issuer:        contracts.AgentAccessCommonV1AttestationServiceId(f.issuer),
		Audience:      f.aud,
		TenantId:      contracts.CommonV3TenantId(f.tenant),
		ActingPrincipal: contracts.AgentAccessCommonV1PrincipalRef{
			Kind: contracts.AgentAccessCommonV1PrincipalKind(f.kind), PrincipalId: contracts.CommonV3PrincipalId(f.principal),
		},
		InteractionId: contracts.AgentAccessCommonV1InteractionId(f.interaction),
		Channel:       f.channel,
		SignIn: contracts.AgentAccessCommonV1SignInFact{
			Issuer:     contracts.AgentAccessCommonV1IssuerRef(f.signInIssuer),
			Strength:   contracts.AgentAccessCommonV1SignInStrength(f.strength),
			SignedInAt: stamp(now.Add(-f.signedInAgo)),
		},
		PermittedDeploymentKey: contracts.CommonV3AgentKeyId(f.deploymentKey),
		IssuedAt:               stamp(now),
		ExpiresAt:              stamp(now.Add(f.ttl)),
		Sig:                    contracts.CommonV3Sig{KeyId: f.keyID},
	}
	msg, err := SignedMessage(pass)
	if err != nil {
		return fmt.Errorf("issue: %w", err)
	}
	pass.Sig.Value = hex.EncodeToString(ed25519.Sign(sk, msg))
	canon, err := crypto.CanonicalJSON(pass)
	if err != nil {
		return fmt.Errorf("issue: %w", err)
	}
	if _, err := fmt.Fprintln(notice, "SYNTHETIC attestation pass", id, "(test equipment only, never the product; A2105)"); err != nil {
		return err
	}
	_, err = fmt.Fprintln(out, base64.RawURLEncoding.EncodeToString(canon))
	return err
}

// SignedMessage is the message the pass's signature covers: Label, a 0x00 byte, and the RFC 8785 form of the pass with sig.value removed and sig.key_id kept.
func SignedMessage(pass contracts.AttestationPassV1) ([]byte, error) {
	raw, err := json.Marshal(pass)
	if err != nil {
		return nil, err
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, err
	}
	kid, err := json.Marshal(map[string]string{"key_id": pass.Sig.KeyId})
	if err != nil {
		return nil, err
	}
	m["sig"] = kid
	canon, err := crypto.CanonicalJSON(m)
	if err != nil {
		return nil, err
	}
	return crypto.SigningMessage(Label, canon), nil
}
