// SEC-20 (P2 slice 2; REQ-SEC-005, REQ-SEC-009; INV-03, INV-29; SoT §47.4; SYNTHETIC keys, AGENT-25). Written before the loader exists: the file backend of Trust's
// signing keys. One signing key and, during a rotation, one more; private keys are 0400 regular files of the process's user; nothing prints a seed.
package trustkey_test

import (
	"context"
	"crypto"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/grants/trustkey"
)

func seedOf(v int) []byte {
	s := sha256.Sum256([]byte(fmt.Sprintf("SYNTHETIC trust signing seed %d (AGENT-25)", v)))
	return s[:]
}

func put(t *testing.T, dir, name string, content string, mode os.FileMode) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(p, mode); err != nil {
		t.Fatal(err)
	}
	return p
}

func mount(t *testing.T, versions ...int) string {
	t.Helper()
	dir := t.TempDir()
	for _, v := range versions {
		put(t, dir, fmt.Sprintf("trust.ed25519.%d.key", v), hex.EncodeToString(seedOf(v))+"\n", 0o400)
	}
	return dir
}

func pubOf(v int) ed25519.PublicKey {
	return ed25519.NewKeyFromSeed(seedOf(v)).Public().(ed25519.PublicKey)
}

// REQ-SEC-005: one key signs and its public half verifies; the key ID names the algorithm and the identity.
func TestOneKeySignsAndItsPublicKeyVerifies(t *testing.T) {
	r, err := trustkey.Load(mount(t, 1), trustkey.Options{MaxActive: 1})
	if err != nil {
		t.Fatal(err)
	}
	if r.KeyID() != "trust.ed25519.1" || r.Algorithm() != "ed25519" {
		t.Fatalf("key %q algorithm %q", r.KeyID(), r.Algorithm())
	}
	sig, err := r.Sign(context.Background(), []byte("msg"))
	if err != nil || len(sig) != 128 {
		t.Fatalf("sig %q err %v", sig, err)
	}
	raw, _ := hex.DecodeString(sig)
	if !ed25519.Verify(pubOf(1), []byte("msg"), raw) {
		t.Fatal("the signature does not verify under the public half of the seed")
	}
	if got := r.Public()["trust.ed25519.1"]; !got.Equal(pubOf(1)) || len(r.Public()) != 1 {
		t.Fatalf("public keys %v", r.Public())
	}
}

// REQ-SEC-005: during a rotation the highest version signs and both public keys verify; a retired key is simply absent.
func TestTheNewestKeySignsAndBothVerify(t *testing.T) {
	r, err := trustkey.Load(mount(t, 1, 2), trustkey.Options{MaxActive: 2})
	if err != nil {
		t.Fatal(err)
	}
	if r.KeyID() != "trust.ed25519.2" {
		t.Fatalf("signing key %q, want the newest", r.KeyID())
	}
	sig, _ := r.Sign(context.Background(), []byte("m"))
	raw, _ := hex.DecodeString(sig)
	if !ed25519.Verify(pubOf(2), []byte("m"), raw) || ed25519.Verify(pubOf(1), []byte("m"), raw) {
		t.Fatal("the newest key did not sign")
	}
	if len(r.Public()) != 2 || !r.Public()["trust.ed25519.1"].Equal(pubOf(1)) {
		t.Fatalf("both public keys are expected: %v", r.Public())
	}
}

// Public returns a copy: a caller cannot change what the ring verifies or hands out.
func TestPublicReturnsACopy(t *testing.T) {
	r, err := trustkey.Load(mount(t, 1), trustkey.Options{MaxActive: 1})
	if err != nil {
		t.Fatal(err)
	}
	m := r.Public()
	m["trust.ed25519.1"][0] ^= 0xff
	delete(m, "trust.ed25519.1")
	if !r.Public()["trust.ed25519.1"].Equal(pubOf(1)) {
		t.Fatal("a caller changed the ring through Public")
	}
}

// AGENT-16: the overlap has no default; no key means no signer; more keys than the overlap is refused.
func TestTheOverlapAndTheCountAreChecked(t *testing.T) {
	for name, c := range map[string]struct {
		dir string
		opt trustkey.Options
	}{
		"no overlap":       {mount(t, 1), trustkey.Options{}},
		"negative overlap": {mount(t, 1), trustkey.Options{MaxActive: -1}},
		"no key":           {t.TempDir(), trustkey.Options{MaxActive: 1}},
		"too many keys":    {mount(t, 1, 2, 3), trustkey.Options{MaxActive: 2}},
		"missing dir":      {filepath.Join(t.TempDir(), "absent"), trustkey.Options{MaxActive: 1}},
	} {
		if _, err := trustkey.Load(c.dir, c.opt); err == nil {
			t.Errorf("%s: loaded", name)
		}
	}
}

// INV-29: only a file named trust.ed25519.<version>.key is a signing key. Another identity's key, another algorithm's name, a leading zero, a version of seven digits and a
// version of zero are refused, and so is any *.key file that is not exactly that.
func TestOnlyAWellNamedKeyOfTheIdentityTrustLoads(t *testing.T) {
	seed := hex.EncodeToString(seedOf(1)) + "\n"
	for _, name := range []string{"core-trust.ed25519.1.key", "trust.hmac.1.key", "grant.hmac.1.key", "trust.ed25519.01.key", "trust.ed25519.0.key", "trust.ed25519.1234567.key",
		"trust.ed25519.1.pub.key", "Trust.ed25519.1.key", "trust.ed25519.key", "trust.ed25519.1.key.bak.key"} {
		dir := t.TempDir()
		put(t, dir, name, seed, 0o400)
		if _, err := trustkey.Load(dir, trustkey.Options{MaxActive: 2}); err == nil {
			t.Errorf("%s: loaded", name)
		}
	}
}

// Files that are not *.key are ignored: the public files and the archive live beside the keys in some deployments, and nothing of them is read as a seed.
func TestOtherFilesAreIgnored(t *testing.T) {
	dir := mount(t, 1)
	put(t, dir, "trust.ed25519.1.pub", hex.EncodeToString(pubOf(1))+"\n", 0o444)
	put(t, dir, "archive.jsonl", "{}\n", 0o444)
	put(t, dir, "README", "x", 0o644)
	if _, err := trustkey.Load(dir, trustkey.Options{MaxActive: 1}); err != nil {
		t.Fatal(err)
	}
}

// REQ-SEC-009, INV-29: a seed must be 64 lower-case hex characters, then at most one newline, in a regular 0400 file that is not a link.
func TestABadSeedFileIsRefused(t *testing.T) {
	good := hex.EncodeToString(seedOf(1))
	cases := map[string]struct {
		content string
		mode    os.FileMode
	}{
		"short":         {good[:62] + "\n", 0o400},
		"long":          {good + "00\n", 0o400},
		"upper case":    {strings.ToUpper(good) + "\n", 0o400},
		"not hex":       {strings.Repeat("zz", 32) + "\n", 0o400},
		"two newlines":  {good + "\n\n", 0o400},
		"empty":         {"", 0o400},
		"group read":    {good + "\n", 0o440},
		"owner write":   {good + "\n", 0o600},
		"world read":    {good + "\n", 0o404},
		"no permission": {good + "\n", 0o000},
	}
	for name, c := range cases {
		dir := t.TempDir()
		put(t, dir, "trust.ed25519.1.key", c.content, c.mode)
		_, err := trustkey.Load(dir, trustkey.Options{MaxActive: 1})
		if err == nil {
			t.Errorf("%s: loaded", name)
			continue
		}
		if strings.Contains(err.Error(), good) || strings.Contains(strings.ToLower(err.Error()), strings.ToLower(c.content)) && len(c.content) > 8 {
			t.Errorf("%s: the error holds the file's content: %v", name, err)
		}
	}
}

func TestASymbolicLinkIsRefused(t *testing.T) {
	dir := t.TempDir()
	other := t.TempDir()
	target := put(t, other, "seed", hex.EncodeToString(seedOf(1))+"\n", 0o400)
	if err := os.Symlink(target, filepath.Join(dir, "trust.ed25519.1.key")); err != nil {
		t.Fatal(err)
	}
	if _, err := trustkey.Load(dir, trustkey.Options{MaxActive: 1}); err == nil {
		t.Fatal("a symbolic link was loaded")
	}
}

// AGENT-13, INV-29: no verb, encoder or logger prints a seed, a private key or any part of one.
func TestNothingPrintsAKey(t *testing.T) {
	r, err := trustkey.Load(mount(t, 1, 2), trustkey.Options{MaxActive: 2})
	if err != nil {
		t.Fatal(err)
	}
	var outs []string
	for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%x", "%q", "%d"} {
		outs = append(outs, fmt.Sprintf(verb, r), fmt.Sprintf(verb, *r), fmt.Sprintf(verb, []any{r, *r}))
	}
	j, _ := json.Marshal(r)
	outs = append(outs, string(j))
	var buf strings.Builder
	slog.New(slog.NewJSONHandler(&buf, nil)).Info("ring", "ring", r, "value", *r)
	outs = append(outs, buf.String())
	for _, v := range []int{1, 2} {
		seed := hex.EncodeToString(seedOf(v))
		priv := ed25519.NewKeyFromSeed(seedOf(v))
		for _, o := range outs {
			low := strings.ToLower(o)
			if strings.Contains(low, seed) || strings.Contains(low, hex.EncodeToString(priv)) || strings.Contains(low, fmt.Sprint([]byte(priv))) || strings.Contains(low, fmt.Sprint([]byte(seedOf(v)))) {
				t.Errorf("version %d: %q holds key material", v, o)
			}
		}
	}
	if len(outs) == 0 || !strings.Contains(outs[0], "redacted") {
		t.Errorf("the printed form does not say it is redacted: %q", outs[0])
	}
}

// A key file is read once and its seed is not kept as a string: the ring holds a private key and nothing that spells a seed. (A reflection over the exported surface
// finds no exported field and no method that returns a private key or a seed.)
func TestTheRingHasNoWayToHandOutAPrivateKey(t *testing.T) {
	var methods []string
	rt := reflect.TypeOf(&trustkey.Ring{})
	for i := 0; i < rt.NumMethod(); i++ {
		m := rt.Method(i)
		methods = append(methods, m.Name)
		if m.Name == "MarshalText" || m.Name == "MarshalJSON" { // the marshalers return the redacted text; TestNothingPrintsAKey reads what they print
			continue
		}
		for j := 0; j < m.Type.NumOut(); j++ {
			if out := m.Type.Out(j); out == reflect.TypeOf(ed25519.PrivateKey(nil)) || out == reflect.TypeOf([]byte(nil)) || out == reflect.TypeOf(crypto.Signer(nil)) {
				t.Errorf("method %s returns %v", m.Name, out)
			}
		}
	}
	for _, name := range methods {
		switch name {
		case "KeyID", "Algorithm", "Sign", "Public", "Format", "String", "GoString", "LogValue", "MarshalText", "MarshalJSON":
		default:
			t.Errorf("unexpected method %q: review whether it can hand out a key", name)
		}
	}
	for i := 0; i < rt.Elem().NumField(); i++ {
		if rt.Elem().Field(i).IsExported() {
			t.Errorf("exported field %s", rt.Elem().Field(i).Name)
		}
	}
}

// REQ-SEC-005, INV-03, INV-29 (Codex P2 on noema#1625): the same seed under two key IDs would publish one public key under both IDs, so a retired ID's holder could still sign as the
// active key. The loader refuses it with a typed error that holds no seed.
func TestTheSameSeedUnderTwoKeyIDsIsRefused(t *testing.T) {
	dir := mount(t, 1)
	put(t, dir, "trust.ed25519.2.key", hex.EncodeToString(seedOf(1))+"\n", 0o400)
	r, err := trustkey.Load(dir, trustkey.Options{MaxActive: 2})
	if !errors.Is(err, trustkey.ErrDuplicateKey) || !errors.Is(err, trustkey.ErrKeys) || r != nil {
		t.Fatalf("ring %v err %v: a duplicate seed must fail closed with ErrDuplicateKey", r, err)
	}
	if strings.Contains(err.Error(), hex.EncodeToString(seedOf(1))) {
		t.Fatal("the error holds the seed")
	}
}

// REQ-SEC-005: a rotation overlap of two different seeds still loads, each ID with its own public key.
func TestTwoDifferentSeedsStillLoadWithTwoDifferentPublicKeys(t *testing.T) {
	r, err := trustkey.Load(mount(t, 1, 2), trustkey.Options{MaxActive: 2})
	if err != nil {
		t.Fatal(err)
	}
	pub := r.Public()
	if len(pub) != 2 || pub["trust.ed25519.1"].Equal(pub["trust.ed25519.2"]) || !pub["trust.ed25519.2"].Equal(pubOf(2)) {
		t.Fatalf("public keys %v", pub)
	}
}
