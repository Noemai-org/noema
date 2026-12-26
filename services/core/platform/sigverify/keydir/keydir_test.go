// SEC-20 (P2 slice 2; REQ-SEC-005, REQ-AUD-006, REQ-EXE-001; INV-03; SoT §47.4; SYNTHETIC keys, AGENT-25). Written before the loader exists: the public-key directory that
// Execution and Outcome read. Active keys are <identity>.ed25519.<N>.pub files; retired and revoked public keys are lines of an append-only archive, so old material still verifies
// in replay and a retired key authorises nothing.
package keydir_test

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/platform/sigverify"
	"github.com/Noemai-org/noema/services/core/platform/sigverify/keydir"
)

func privOf(v int) ed25519.PrivateKey {
	s := sha256.Sum256([]byte(fmt.Sprintf("SYNTHETIC keydir seed %d (AGENT-25)", v)))
	return ed25519.NewKeyFromSeed(s[:])
}

func pubHex(v int) string { return hex.EncodeToString(privOf(v).Public().(ed25519.PublicKey)) }

func put(t *testing.T, dir, name, content string, mode os.FileMode) {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(p, mode); err != nil {
		t.Fatal(err)
	}
}

func active(t *testing.T, versions ...int) string {
	t.Helper()
	dir := t.TempDir()
	for _, v := range versions {
		put(t, dir, fmt.Sprintf("trust.ed25519.%d.pub", v), pubHex(v)+"\n", 0o444)
	}
	return dir
}

var canon = []byte(`{"grant_id":"grt_1","tenant_id":"ten_demo"}`)

func signed(kind sigverify.Kind, v int, at time.Time) sigverify.Signed {
	msg, _ := sigverify.SigningMessage(kind, canon)
	return sigverify.Signed{Kind: kind, Tenant: "ten_demo", KeyID: fmt.Sprintf("trust.ed25519.%d", v), Value: hex.EncodeToString(ed25519.Sign(privOf(v), msg)), Canon: canon, At: at}
}

func line(id string, v int, status, extra string) string {
	return fmt.Sprintf(`{"key_id":%q,"public_key":%q,"status":%q%s}`+"\n", id, pubHex(v), status, extra)
}

const compromised = `,"compromised_since":"2026-12-01T00:00:00Z"`

// REQ-SEC-005: an active key authorises, and a registry has exactly the keys of the directory.
func TestAnActivePublicKeyAuthorises(t *testing.T) {
	r, err := keydir.Load("trust", active(t, 1), keydir.Options{MaxActive: 1})
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Authorise(signed(sigverify.GrantV1, 1, time.Time{})); err != nil {
		t.Fatal(err)
	}
	if err := r.Authorise(signed(sigverify.GrantV1, 2, time.Time{})); !errors.Is(err, sigverify.ErrUnknownKey) {
		t.Fatalf("a key that is not in the directory: %v", err)
	}
}

// REQ-SEC-005: several verifying keys at once during a rotation, up to the overlap.
func TestTwoActiveKeysDuringARotation(t *testing.T) {
	r, err := keydir.Load("trust", active(t, 1, 2), keydir.Options{MaxActive: 2})
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range []int{1, 2} {
		if err := r.Authorise(signed(sigverify.GrantV2, v, time.Time{})); err != nil {
			t.Errorf("key %d: %v", v, err)
		}
	}
}

func TestTheOverlapAndTheCountAreChecked(t *testing.T) {
	for name, c := range map[string]struct {
		dir string
		opt keydir.Options
	}{
		"no overlap":      {active(t, 1), keydir.Options{}},
		"too many keys":   {active(t, 1, 2, 3), keydir.Options{MaxActive: 2}},
		"no active key":   {t.TempDir(), keydir.Options{MaxActive: 1}},
		"missing dir":     {filepath.Join(t.TempDir(), "absent"), keydir.Options{MaxActive: 1}},
		"identity absent": {active(t, 1), keydir.Options{MaxActive: 1}},
		"only the archive": {func() string {
			d := t.TempDir()
			put(t, d, "archive.jsonl", line("trust.ed25519.1", 1, "RETIRED", ""), 0o444)
			return d
		}(), keydir.Options{MaxActive: 1}},
	} {
		identity := "trust"
		if name == "identity absent" {
			identity = "other"
		}
		if _, err := keydir.Load(identity, c.dir, c.opt); err == nil {
			t.Errorf("%s: loaded", name)
		}
	}
}

// INV-03: a public file that is not exactly <identity>.ed25519.<N>.pub holding one usable key is refused, so a mis-mounted or planted file never becomes a verifying key.
func TestABadPublicFileIsRefused(t *testing.T) {
	good := pubHex(1)
	small := "0100000000000000000000000000000000000000000000000000000000000000" // the identity point: small order (crypto.UsableEd25519PublicKey)
	cases := map[string][2]string{
		"another identity":       {"core-trust.ed25519.1.pub", good + "\n"},
		"another algorithm":      {"trust.hmac.1.pub", good + "\n"},
		"leading zero":           {"trust.ed25519.01.pub", good + "\n"},
		"no version":             {"trust.ed25519.pub", good + "\n"},
		"short":                  {"trust.ed25519.1.pub", good[:62] + "\n"},
		"long":                   {"trust.ed25519.1.pub", good + "00\n"},
		"upper case":             {"trust.ed25519.1.pub", strings.ToUpper(good) + "\n"},
		"not hex":                {"trust.ed25519.1.pub", strings.Repeat("zz", 32) + "\n"},
		"small order":            {"trust.ed25519.1.pub", small + "\n"},
		"two keys":               {"trust.ed25519.1.pub", good + "\n" + good + "\n"},
		"empty":                  {"trust.ed25519.1.pub", ""},
		"a private seed's shape": {"trust.ed25519.1.key", good + "\n"}, // a .key file is never read here: it is refused, not skipped, so a private key in a public directory is noticed
	}
	for name, c := range cases {
		dir := t.TempDir()
		put(t, dir, c[0], c[1], 0o444)
		if _, err := keydir.Load("trust", dir, keydir.Options{MaxActive: 2}); err == nil {
			t.Errorf("%s: loaded", name)
		}
	}
}

// INV-03: a public key that anyone can write is a key anyone can plant. A file or the archive that the group or the world can write is refused, and so is a link.
func TestAWritableOrLinkedFileIsRefused(t *testing.T) {
	for _, mode := range []os.FileMode{0o464, 0o446, 0o666, 0o664} {
		dir := t.TempDir()
		put(t, dir, "trust.ed25519.1.pub", pubHex(1)+"\n", mode)
		if _, err := keydir.Load("trust", dir, keydir.Options{MaxActive: 1}); err == nil {
			t.Errorf("a .pub file of mode %v loaded", mode)
		}
		dir = active(t, 1)
		put(t, dir, "archive.jsonl", line("trust.ed25519.2", 2, "RETIRED", ""), mode)
		if _, err := keydir.Load("trust", dir, keydir.Options{MaxActive: 1}); err == nil {
			t.Errorf("an archive of mode %v loaded", mode)
		}
	}
	dir := active(t, 1)
	other := t.TempDir()
	put(t, other, "real", pubHex(2)+"\n", 0o444)
	if err := os.Symlink(filepath.Join(other, "real"), filepath.Join(dir, "trust.ed25519.2.pub")); err != nil {
		t.Fatal(err)
	}
	if _, err := keydir.Load("trust", dir, keydir.Options{MaxActive: 2}); err == nil {
		t.Error("a linked .pub file loaded")
	}
	dir = active(t, 1)
	put(t, other, "arch", line("trust.ed25519.2", 2, "RETIRED", ""), 0o444)
	if err := os.Symlink(filepath.Join(other, "arch"), filepath.Join(dir, "archive.jsonl")); err != nil {
		t.Fatal(err)
	}
	if _, err := keydir.Load("trust", dir, keydir.Options{MaxActive: 1}); err == nil {
		t.Error("a linked archive loaded")
	}
}

// REQ-AUD-006: a retired key stays in the archive so old material still verifies in replay; it authorises nothing.
func TestARetiredKeyReplaysButNeverAuthorises(t *testing.T) {
	dir := active(t, 2)
	put(t, dir, "archive.jsonl", line("trust.ed25519.1", 1, "RETIRED", `,"retired_at":"2026-12-10T00:00:00Z"`), 0o444)
	r, err := keydir.Load("trust", dir, keydir.Options{MaxActive: 1})
	if err != nil {
		t.Fatal(err)
	}
	old := signed(sigverify.GrantV1, 1, time.Time{})
	if err := r.Verify(sigverify.PurposeReplay, old); err != nil {
		t.Fatalf("an old grant did not replay under the archived key: %v", err)
	}
	if err := r.Authorise(old); !errors.Is(err, sigverify.ErrKeyStatus) {
		t.Fatalf("a retired key authorised: %v", err)
	}
	if err := r.Authorise(signed(sigverify.GrantV1, 2, time.Time{})); err != nil {
		t.Fatalf("the active key: %v", err)
	}
}

// SoT §47.4 (revocation): a revoked key is untrusted from compromised_since; before that, replay still verifies; it never authorises.
func TestARevokedKeyIsUntrustedFromTheCompromise(t *testing.T) {
	dir := active(t, 2)
	put(t, dir, "archive.jsonl", line("trust.ed25519.1", 1, "REVOKED", compromised), 0o444)
	r, err := keydir.Load("trust", dir, keydir.Options{MaxActive: 1})
	if err != nil {
		t.Fatal(err)
	}
	since := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	if err := r.Verify(sigverify.PurposeReplay, signed(sigverify.GrantV1, 1, since.Add(-time.Second))); err != nil {
		t.Errorf("before the compromise: %v", err)
	}
	for name, at := range map[string]time.Time{"at": since, "after": since.Add(time.Hour), "no time": {}} {
		if err := r.Verify(sigverify.PurposeReplay, signed(sigverify.GrantV1, 1, at)); !errors.Is(err, sigverify.ErrKeyStatus) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if err := r.Authorise(signed(sigverify.GrantV1, 1, since.Add(-time.Hour))); !errors.Is(err, sigverify.ErrKeyStatus) {
		t.Errorf("a revoked key authorised: %v", err)
	}
}

// Revoking the key that is still mounted as active: the archive wins, so a forgotten .pub file cannot keep a revoked key authorising.
func TestTheArchiveOverridesAMountedActiveKey(t *testing.T) {
	dir := active(t, 1, 2)
	put(t, dir, "archive.jsonl", line("trust.ed25519.1", 1, "REVOKED", compromised), 0o444)
	r, err := keydir.Load("trust", dir, keydir.Options{MaxActive: 2})
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Authorise(signed(sigverify.GrantV1, 1, time.Time{})); !errors.Is(err, sigverify.ErrKeyStatus) {
		t.Fatalf("a revoked key that is still mounted authorised: %v", err)
	}
	if err := r.Authorise(signed(sigverify.GrantV1, 2, time.Time{})); err != nil {
		t.Fatal(err)
	}
	// ... and an archive line that names another public key under a mounted key's ID is a planted key, not a revocation.
	dir = active(t, 1, 2)
	put(t, dir, "archive.jsonl", line("trust.ed25519.1", 3, "RETIRED", ""), 0o444)
	if _, err := keydir.Load("trust", dir, keydir.Options{MaxActive: 2}); err == nil {
		t.Error("an archive line with another public key under a mounted ID loaded")
	}
}

// Append-only: a key is retired once and may later be revoked; nothing goes back. Every other shape of the archive is refused whole.
func TestTheArchiveIsAppendOnlyInEffect(t *testing.T) {
	retired1 := line("trust.ed25519.1", 1, "RETIRED", "")
	revoked1 := line("trust.ed25519.1", 1, "REVOKED", compromised)
	ok := map[string]string{
		"empty":                     "",
		"retired":                   retired1,
		"retired then revoked":      retired1 + revoked1,
		"two keys":                  retired1 + line("trust.ed25519.3", 3, "RETIRED", ""),
		"revoked straight away":     revoked1,
		"interleaved two histories": retired1 + line("trust.ed25519.3", 3, "RETIRED", "") + revoked1,
	}
	for name, content := range ok {
		dir := active(t, 2)
		put(t, dir, "archive.jsonl", content, 0o444)
		if _, err := keydir.Load("trust", dir, keydir.Options{MaxActive: 1}); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	bad := map[string]string{
		"retired twice":                  retired1 + retired1,
		"revoked twice":                  revoked1 + revoked1,
		"revoked then retired":           revoked1 + retired1,
		"the same ID, another key":       retired1 + line("trust.ed25519.1", 3, "REVOKED", compromised),
		"revoked without a time":         line("trust.ed25519.1", 1, "REVOKED", ""),
		"retired with a compromise time": line("trust.ed25519.1", 1, "RETIRED", compromised),
		"active in the archive":          line("trust.ed25519.1", 1, "ACTIVE", ""),
		"unknown status":                 line("trust.ed25519.1", 1, "GONE", ""),
		"another identity":               line("core-trust.ed25519.1", 1, "RETIRED", ""),
		"another algorithm":              line("trust.hmac.1", 1, "RETIRED", ""),
		"an unknown member":              `{"key_id":"trust.ed25519.1","public_key":"` + pubHex(1) + `","status":"RETIRED","note":"x"}` + "\n",
		"a repeated member":              `{"key_id":"trust.ed25519.1","key_id":"trust.ed25519.1","public_key":"` + pubHex(1) + `","status":"RETIRED"}` + "\n",
		"not JSON":                       "retired\n",
		"trailing data on a line":        strings.TrimSuffix(retired1, "\n") + " {}\n",
		"a blank line":                   retired1 + "\n" + revoked1,
		"no final newline":               strings.TrimSuffix(retired1, "\n"),
		"a bad public key":               `{"key_id":"trust.ed25519.1","public_key":"00","status":"RETIRED"}` + "\n",
		"a small-order public key":       `{"key_id":"trust.ed25519.1","public_key":"0100000000000000000000000000000000000000000000000000000000000000","status":"RETIRED"}` + "\n",
		"a bad time":                     line("trust.ed25519.1", 1, "REVOKED", `,"compromised_since":"yesterday"`),
		"a time that is not UTC":         line("trust.ed25519.1", 1, "REVOKED", `,"compromised_since":"2026-12-01T01:00:00+01:00"`),
		"a CRLF":                         strings.ReplaceAll(retired1, "\n", "\r\n"),
		"a NUL":                          retired1 + "\x00",
	}
	for name, content := range bad {
		dir := active(t, 2)
		put(t, dir, "archive.jsonl", content, 0o444)
		if _, err := keydir.Load("trust", dir, keydir.Options{MaxActive: 1}); err == nil {
			t.Errorf("%s: loaded", name)
		}
	}
}

// A huge archive is refused before it is parsed: the limits are fixed, not configuration.
func TestAHugeArchiveIsRefused(t *testing.T) {
	dir := active(t, 2)
	put(t, dir, "archive.jsonl", strings.Repeat(line("trust.ed25519.1", 1, "RETIRED", ""), 100_000), 0o444)
	if _, err := keydir.Load("trust", dir, keydir.Options{MaxActive: 1}); err == nil {
		t.Fatal("a huge archive loaded")
	}
	dir = active(t, 2)
	put(t, dir, "trust.ed25519.9.pub", strings.Repeat("a", 1<<20), 0o444)
	if _, err := keydir.Load("trust", dir, keydir.Options{MaxActive: 2}); err == nil {
		t.Fatal("a huge public file loaded")
	}
}

// Domain separation survives the directory: what the registry verifies is the same message the signers sign (crypto.SigningMessage), and a v1 signature is no v2 grant.
func TestTheRegistryVerifiesTheSignersMessage(t *testing.T) {
	r, err := keydir.Load("trust", active(t, 1), keydir.Options{MaxActive: 1})
	if err != nil {
		t.Fatal(err)
	}
	asV2 := signed(sigverify.GrantV1, 1, time.Time{})
	asV2.Kind = sigverify.GrantV2
	if err := r.Authorise(asV2); !errors.Is(err, sigverify.ErrSignature) {
		t.Errorf("a v1 signature verified as v2: %v", err)
	}
	s := signed(sigverify.GrantV1, 1, time.Time{})
	raw := ed25519.Sign(privOf(1), crypto.GrantSigningMessage(canon))
	if s.Value != hex.EncodeToString(raw) {
		t.Fatal("the test's message is not crypto.GrantSigningMessage")
	}
}

// SEC-20e (REQ-SEC-005, INV-03; SYNTHETIC keys): one Ed25519 public key under two key IDs is refused, whatever the states, so the holder of a retired or revoked key never keeps a valid ACTIVE ID.
func TestOnePublicKeyUnderTwoKeyIDsIsRefused(t *testing.T) {
	two := func() string { // two mounted files with equal content
		d := active(t, 1)
		put(t, d, "trust.ed25519.2.pub", pubHex(1)+"\n", 0o444)
		return d
	}
	withArchive := func(mounted []int, arch string) string {
		d := active(t, mounted...)
		put(t, d, "archive.jsonl", arch, 0o444)
		return d
	}
	cases := map[string]struct {
		dir  string
		max  int
		ids  []string
		hold string
	}{
		"two mounted files, equal content":                        {two(), 2, []string{"trust.ed25519.1", "trust.ed25519.2"}, ""},
		"retired under 1, active under 2":                         {withArchive([]int{2}, line("trust.ed25519.1", 2, "RETIRED", "")), 1, []string{"trust.ed25519.1", "trust.ed25519.2"}, ""},
		"revoked under 1, active under 2":                         {withArchive([]int{2}, line("trust.ed25519.1", 2, "REVOKED", compromised)), 1, []string{"trust.ed25519.1", "trust.ed25519.2"}, ""},
		"retired then revoked under 1, active under 3":            {withArchive([]int{3}, line("trust.ed25519.1", 3, "RETIRED", "")+line("trust.ed25519.1", 3, "REVOKED", compromised)), 1, []string{"trust.ed25519.1", "trust.ed25519.3"}, ""},
		"revoked under 1, active 2 and mounted 1 with other keys": {withArchive([]int{1, 2}, line("trust.ed25519.1", 1, "REVOKED", compromised)+line("trust.ed25519.3", 2, "RETIRED", "")), 2, []string{"trust.ed25519.2", "trust.ed25519.3"}, ""},
		"two archived IDs, one key":                               {withArchive([]int{2}, line("trust.ed25519.1", 1, "RETIRED", "")+line("trust.ed25519.3", 1, "REVOKED", compromised)), 1, []string{"trust.ed25519.1", "trust.ed25519.3"}, ""},
	}
	for name, c := range cases {
		_, err := keydir.Load("trust", c.dir, keydir.Options{MaxActive: c.max})
		if !errors.Is(err, keydir.ErrDuplicatePublicKey) || !errors.Is(err, keydir.ErrKeyDir) {
			t.Errorf("%s: err %v: a public key under two key IDs must fail closed with ErrDuplicatePublicKey", name, err)
			continue
		}
		for _, id := range c.ids {
			if !strings.Contains(err.Error(), id) {
				t.Errorf("%s: the error does not name %s: %v", name, id, err)
			}
		}
		for v := 1; v <= 3; v++ {
			if strings.Contains(err.Error(), pubHex(v)) {
				t.Errorf("%s: the error holds key bytes", name)
			}
		}
	}
}

// SEC-20e: the cases that must still load: distinct keys, a retired key archived and mounted under the SAME ID, a rotation overlap, a revoked key beside a different active key.
func TestDistinctKeysAndASameIDArchiveStillLoad(t *testing.T) {
	if _, err := keydir.Load("trust", active(t, 1, 2), keydir.Options{MaxActive: 2}); err != nil {
		t.Errorf("rotation overlap with two different keys: %v", err)
	}
	d := active(t, 1, 2)
	put(t, d, "archive.jsonl", line("trust.ed25519.1", 1, "RETIRED", ""), 0o444)
	r, err := keydir.Load("trust", d, keydir.Options{MaxActive: 2})
	if err != nil {
		t.Fatalf("a retired key archived and mounted under the same ID: %v", err)
	}
	if err := r.Authorise(signed(sigverify.GrantV1, 1, time.Time{})); !errors.Is(err, sigverify.ErrKeyStatus) {
		t.Errorf("the retired key authorised: %v", err)
	}
	if err := r.Authorise(signed(sigverify.GrantV1, 2, time.Time{})); err != nil {
		t.Errorf("the active key: %v", err)
	}
	d = active(t, 2)
	put(t, d, "archive.jsonl", line("trust.ed25519.1", 1, "RETIRED", "")+line("trust.ed25519.1", 1, "REVOKED", compromised)+line("trust.ed25519.3", 3, "RETIRED", ""), 0o444)
	if _, err := keydir.Load("trust", d, keydir.Options{MaxActive: 1}); err != nil {
		t.Errorf("distinct archived keys and a different active key: %v", err)
	}
}
