package main

// SEC-21 qualsig publish (A2010, CONFLICT 3 of status/SEC-21-qualsig.md; REQ-SEC-005, REQ-OPS-006; INV-29, INV-03; SYNTHETIC keys, AGENT-25): `ops publish-qualification-keys` loads the private
// qualification ring through the same code as the normal start, publishes the public halves exactly as the normal start does (never over a different key, read back and probed as the core would), and
// EXITS. It opens no listener, needs no database or operator-token setting and reads no setting beyond the ring directory, the public directory and the overlap.

import (
	"bytes"
	"context"
	"encoding/hex"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/connector/qualsig"
	"github.com/Noemai-org/noema/services/core/execution/signing"
)

const publishCommand = "publish-qualification-keys"

// recordingEnv serves only the given settings and records every name asked for. ReadDir is nil on purpose: the publish-only mode lists no directory of tenants.
type recordingEnv struct {
	mu    sync.Mutex
	set   map[string]string
	asked map[string]bool
}

func newRecordingEnv(set map[string]string) *recordingEnv {
	return &recordingEnv{set: set, asked: map[string]bool{}}
}

func (r *recordingEnv) env() Env {
	return Env{Getenv: func(name string) string {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.asked[name] = true
		return r.set[name]
	}}
}

func (r *recordingEnv) askedNames() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []string
	for n := range r.asked {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

func publishSettings(priv, pub string) map[string]string {
	return map[string]string{EnvQualificationKeyDir: priv, EnvQualificationPublicKeyDir: pub, EnvQualificationKeyMaxActive: "2"}
}

func wantPub(t *testing.T, priv string, id string) string {
	t.Helper()
	ring, err := signing.LoadRing(qualsig.Identity, priv, signing.Options{MaxActive: 2})
	if err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(ring.PublicKeys()[id]) + "\n"
}

func TestPublishOnlyPublishesThePublicKeysAndExits(t *testing.T) { // A2010, REQ-SEC-005
	priv, pub := provKeys(t), t.TempDir()
	var out bytes.Buffer
	if err := runCommand(context.Background(), []string{publishCommand}, newRecordingEnv(publishSettings(priv, pub)).env(), &out); err != nil {
		t.Fatalf("publish-only: %v", err)
	}
	p := filepath.Join(pub, "qualification.ed25519.1.pub")
	got, err := os.ReadFile(p)
	if err != nil || string(got) != wantPub(t, priv, "qualification.ed25519.1") {
		t.Fatalf("the public file is %q (%v)", got, err)
	}
	if st, _ := os.Stat(p); st.Mode().Perm() != 0o444 {
		t.Errorf("mode %v", st.Mode().Perm())
	}
	if entries, _ := os.ReadDir(pub); len(entries) != 1 {
		t.Errorf("%d files in the public directory; only the .pub of each key", len(entries))
	}
	seed, _ := os.ReadFile(filepath.Join(priv, "qualification.ed25519.1.key"))
	if strings.Contains(string(got), strings.TrimSpace(string(seed))) || strings.Contains(out.String(), strings.TrimSpace(string(seed))) || strings.Contains(out.String(), strings.TrimSpace(string(got))) {
		t.Error("key material in the file or the output")
	}
	if strings.Contains(strings.ToLower(out.String()), "listening") {
		t.Errorf("the output says it listens: %q", out.String())
	}
	v, err := qualsig.Load(pub, 2) // the core's own loader accepts what was published
	if err != nil || v == nil {
		t.Errorf("the core's loader refuses the published directory: %v", err)
	}
}

func TestPublishOnlyReadsNoSettingBeyondTheRingTheDirectoryAndTheOverlap(t *testing.T) { // A2010: no database, no operator token, no listener setting
	priv, pub := provKeys(t), t.TempDir()
	set := publishSettings(priv, pub)
	set[EnvListenAddr] = "not an address" // present and invalid: a normal start would stop on each of these
	set[EnvDSNDir] = filepath.Join(t.TempDir(), "missing")
	set[EnvKeyDir] = filepath.Join(t.TempDir(), "missing")
	set[EnvKeyMaxActive] = "x"
	set[EnvSwitchTimeoutMS] = "-1"
	set["NOEMA_OPS_TLS_CERT_FILE"] = "/nonexistent"
	rec := newRecordingEnv(set)
	if err := runCommand(context.Background(), []string{publishCommand}, rec.env(), &bytes.Buffer{}); err != nil {
		t.Fatalf("publish-only is stopped by a setting it does not use: %v", err)
	}
	want := []string{EnvQualificationKeyDir, EnvQualificationKeyMaxActive, EnvQualificationPublicKeyDir}
	sort.Strings(want)
	if got := rec.askedNames(); strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("it read %v; it may read only %v", got, want)
	}
}

func TestPublishOnlyOpensNoListenerAndReturns(t *testing.T) { // A2010
	// A listener address in the environment is ignored, and nothing binds: the call returns, and the address is still free.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skip("no loopback")
	}
	addr := ln.Addr().String()
	_ = ln.Close()
	priv, pub := provKeys(t), t.TempDir()
	set := publishSettings(priv, pub)
	set[EnvListenAddr] = addr
	done := make(chan error, 1)
	go func() {
		done <- runCommand(context.Background(), []string{publishCommand}, newRecordingEnv(set).env(), &bytes.Buffer{})
	}()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	again, err := net.Listen("tcp", addr)
	if err != nil {
		t.Fatalf("the listener address is bound after publish-only returned: %v", err)
	}
	_ = again.Close()
}

func TestPublishOnlyNeverOverwritesADifferentPublicKey(t *testing.T) { // A2010, INV-03
	priv, pub := provKeys(t), t.TempDir()
	other := t.TempDir()
	if err := os.WriteFile(filepath.Join(other, "qualification.ed25519.1.key"), []byte(strings.Repeat("b2", 32)+"\n"), 0o400); err != nil {
		t.Fatal(err)
	}
	ringOther, err := signing.LoadRing(qualsig.Identity, other, signing.Options{MaxActive: 1})
	if err != nil {
		t.Fatal(err)
	}
	foreign := hex.EncodeToString(ringOther.PublicKeys()["qualification.ed25519.1"]) + "\n"
	p := filepath.Join(pub, "qualification.ed25519.1.pub")
	if err := os.WriteFile(p, []byte(foreign), 0o444); err != nil {
		t.Fatal(err)
	}
	err = runCommand(context.Background(), []string{publishCommand}, newRecordingEnv(publishSettings(priv, pub)).env(), &bytes.Buffer{})
	if err == nil {
		t.Fatal("publish-only exited 0 over a different key")
	}
	if strings.Contains(err.Error(), strings.TrimSpace(foreign)) || strings.Contains(err.Error(), strings.Repeat("a1", 32)) {
		t.Error("the error holds key material")
	}
	if got, _ := os.ReadFile(p); string(got) != foreign {
		t.Errorf("the file was changed: %q", got)
	}
}

func TestPublishOnlyRefusesAMissingOrEmptyOrBadRingAndPublishesNothing(t *testing.T) { // A2010, INV-29
	badMode := t.TempDir()
	if err := os.WriteFile(filepath.Join(badMode, "qualification.ed25519.1.key"), []byte(strings.Repeat("a1", 32)+"\n"), 0o444); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(badMode, "qualification.ed25519.1.key"), 0o644); err != nil { // wrong permission: the ring loader refuses it
		t.Fatal(err)
	}
	notHex := t.TempDir()
	if err := os.WriteFile(filepath.Join(notHex, "qualification.ed25519.1.key"), []byte("zz\n"), 0o400); err != nil {
		t.Fatal(err)
	}
	tooMany := provKeys(t)
	_ = os.WriteFile(filepath.Join(tooMany, "qualification.ed25519.2.key"), []byte(strings.Repeat("c3", 32)+"\n"), 0o400)
	_ = os.WriteFile(filepath.Join(tooMany, "qualification.ed25519.3.key"), []byte(strings.Repeat("d4", 32)+"\n"), 0o400)
	for name, priv := range map[string]string{
		"a missing ring directory":     filepath.Join(t.TempDir(), "missing"),
		"an empty ring directory":      t.TempDir(),
		"a key file of the wrong mode": badMode,
		"a key that is not hex":        notHex,
		"more keys than the overlap":   tooMany,
	} {
		pub := t.TempDir()
		if err := runCommand(context.Background(), []string{publishCommand}, newRecordingEnv(publishSettings(priv, pub)).env(), &bytes.Buffer{}); err == nil {
			t.Errorf("%s: exited 0", name)
		}
		if entries, _ := os.ReadDir(pub); len(entries) != 0 {
			t.Errorf("%s: %d files were published", name, len(entries))
		}
	}
	if err := runCommand(context.Background(), []string{publishCommand}, newRecordingEnv(publishSettings(provKeys(t), filepath.Join(t.TempDir(), "missing"))).env(), &bytes.Buffer{}); err == nil {
		t.Error("exited 0 with no public directory")
	}
}

func TestPublishOnlyRefusesAnArchivedNewestKeyAsTheNormalStartDoes(t *testing.T) { // A2010, INV-03
	priv := provKeys(t)
	pub := t.TempDir()
	line := `{"key_id":"qualification.ed25519.1","public_key":"` + strings.TrimSpace(wantPub(t, priv, "qualification.ed25519.1")) + `","status":"REVOKED","compromised_since":"2026-12-05T07:00:00Z"}` + "\n"
	if err := os.WriteFile(filepath.Join(pub, "archive.jsonl"), []byte(line), 0o444); err != nil {
		t.Fatal(err)
	}
	if err := runCommand(context.Background(), []string{publishCommand}, newRecordingEnv(publishSettings(priv, pub)).env(), &bytes.Buffer{}); err == nil {
		t.Fatal("exited 0 with the newest key revoked")
	}
}

func TestPublishOnlyNamesEverySettingItIsMissingAndRefusesABadOverlap(t *testing.T) { // AGENT-16: no default
	err := runCommand(context.Background(), []string{publishCommand}, newRecordingEnv(map[string]string{}).env(), &bytes.Buffer{})
	if err == nil {
		t.Fatal("exited 0 with no settings")
	}
	for _, n := range []string{EnvQualificationKeyDir, EnvQualificationPublicKeyDir, EnvQualificationKeyMaxActive} {
		if !strings.Contains(err.Error(), n) {
			t.Errorf("the error does not name %s: %v", n, err)
		}
	}
	for _, bad := range []string{"0", "1000", "-1", "x", "1.5", " 2"} {
		set := publishSettings(provKeys(t), t.TempDir())
		set[EnvQualificationKeyMaxActive] = bad
		if err := runCommand(context.Background(), []string{publishCommand}, newRecordingEnv(set).env(), &bytes.Buffer{}); err == nil {
			t.Errorf("an overlap of %q was accepted", bad)
		}
	}
}

func TestPublishOnlyTwiceIsANoOp(t *testing.T) { // A2010: a replay (the stack is brought up again)
	priv, pub := provKeys(t), t.TempDir()
	env := newRecordingEnv(publishSettings(priv, pub)).env()
	if err := runCommand(context.Background(), []string{publishCommand}, env, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(pub, "qualification.ed25519.1.pub")
	before, _ := os.Stat(p)
	first, _ := os.ReadFile(p)
	if err := runCommand(context.Background(), []string{publishCommand}, env, &bytes.Buffer{}); err != nil {
		t.Fatalf("the second run: %v", err)
	}
	after, _ := os.Stat(p)
	second, _ := os.ReadFile(p)
	if !bytes.Equal(first, second) || !before.ModTime().Equal(after.ModTime()) {
		t.Error("the second run changed the file")
	}
	// and the normal start, which publishes the same way, still accepts what the one-shot published
	if _, err := loadQualificationSigner(priv, pub, 2); err != nil {
		t.Errorf("the normal start refuses the one-shot's directory: %v", err)
	}
}

func TestOnlyTheKnownCommandIsRunAndAnythingElseNeverServes(t *testing.T) { // A2010: an argument never falls through to the listener
	for _, args := range [][]string{{"publish-qualification-key"}, {"serve"}, {publishCommand, "extra"}, {publishCommand, publishCommand}, {""}, {"--publish-qualification-keys"}} {
		priv, pub := provKeys(t), t.TempDir()
		set := publishSettings(priv, pub)
		if err := runCommand(context.Background(), args, newRecordingEnv(set).env(), &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "unknown command") {
			t.Errorf("%q was not refused as an unknown command: %v", args, err)
		}
		if entries, _ := os.ReadDir(pub); len(entries) != 0 {
			t.Errorf("%q published %d files", args, len(entries))
		}
	}
}

func TestNoArgumentIsTheNormalStartAndStillRequiresEverySetting(t *testing.T) { // AGENT-16
	err := runCommand(context.Background(), nil, newRecordingEnv(publishSettings(provKeys(t), t.TempDir())).env(), &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), EnvListenAddr) {
		t.Fatalf("the normal start is not reached or does not name its missing settings: %v", err)
	}
}

func TestPublishOnlyUsesTheOverlapItIsGiven(t *testing.T) { // A2010, AGENT-16: the number is the setting's, never the code's
	priv := provKeys(t)
	if err := os.WriteFile(filepath.Join(priv, "qualification.ed25519.2.key"), []byte(strings.Repeat("c3", 32)+"\n"), 0o400); err != nil {
		t.Fatal(err)
	}
	for overlap, accepted := range map[string]bool{"1": false, "2": true, "3": true} {
		pub := t.TempDir()
		set := publishSettings(priv, pub)
		set[EnvQualificationKeyMaxActive] = overlap
		err := runCommand(context.Background(), []string{publishCommand}, newRecordingEnv(set).env(), &bytes.Buffer{})
		if (err == nil) != accepted {
			t.Errorf("an overlap of %s with two keys: accepted=%v, want %v (%v)", overlap, err == nil, accepted, err)
		}
	}
}
