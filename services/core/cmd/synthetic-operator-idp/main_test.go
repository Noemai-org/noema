package main

// BEN-42 (REQ-SEC-001, REQ-TRU-010; INV-12; A1891, A2021): the synthetic identity provider of the benchmark's operator. Each token is for one handoff or one setting of a modes file and nothing else, the core's own verifier accepts them,
// and no image and no profile but the benchmark's knows its key. SYNTHETIC.

import (
	"bytes"
	"crypto/ecdsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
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
	tenant  = "ten_synth"
	handoff = "hof_SYNTH0001"
)

var epoch = time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)

func initialised(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := run([]string{"init", "-ttl=60s"}, dir, &bytes.Buffer{}, clock.NewManual(epoch)); err != nil {
		t.Fatal(err)
	}
	return dir
}

func token(t *testing.T, dir string, clk clock.Clock) string {
	t.Helper()
	var out bytes.Buffer
	if err := run(asked(tenant, handoff), dir, &out, clk); err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(out.String())
}

func asked(ten, ref string) []string {
	return []string{"-action=handoff.open", "-tenant=" + ten, "-handoff=" + ref}
}

// verifier is the core's own, with the key read the way cmd/ops reads its key directory: one file, <kid>.pem.
func verifier(t *testing.T, dir, iss string, clk clock.Clock) *operator.Verifier {
	t.Helper()
	files, err := os.ReadDir(filepath.Join(dir, "operator-keys"))
	if err != nil || len(files) != 1 {
		t.Fatalf("the key directory holds %d files (%v); want one", len(files), err)
	}
	name, isPem := strings.CutSuffix(files[0].Name(), ".pem")
	raw, err := os.ReadFile(filepath.Join(dir, "operator-keys", files[0].Name()))
	if err != nil || !isPem {
		t.Fatalf("%s: %v", files[0].Name(), err)
	}
	pub, err := session.ParsePublicKeyPEM(raw)
	if err != nil {
		t.Fatal(err)
	}
	v, err := operator.NewVerifier(operator.Config{Keys: map[string]*ecdsa.PublicKey{name: pub}, Issuer: iss, MaxLifetime: time.Minute, Profile: operator.ProfileBench, Clock: clk,
		Policy: operator.Policy{MaxAge: time.Hour, AllowedAMR: []string{"pwd", "hwk"}, PossessionAMR: []string{"hwk"}}})
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestTheCoresVerifierAcceptsItsTokenForThatHandoffOnly(t *testing.T) {
	clk := clock.NewManual(epoch)
	dir := initialised(t)
	v, tok := verifier(t, dir, "bench-operator-idp", clk), token(t, dir, clk)
	got, err := v.VerifyOpen(tok, tenant, handoff)
	if err != nil {
		t.Fatal(err)
	}
	if got.Operator.PrincipalID != "operator:op_synthetic_bench" || !slices.Equal(got.Operator.Permissions, []string{operator.PermissionOpen}) || !got.ExpiresAt.Equal(epoch.Add(time.Minute)) {
		t.Errorf("the token says %+v until %v", got.Operator, got.ExpiresAt)
	}
	if got.Operator.Assurance != modes.AssuranceSession {
		t.Errorf("the login counts as %s: a synthetic one is never a step-up", got.Operator.Assurance)
	}
	for _, other := range [][]string{{"ten_other", handoff}, {tenant, "hof_SYNTH0002"}} {
		if _, err := v.VerifyOpen(tok, other[0], other[1]); !errors.Is(err, operator.ErrNotForThisRequest) {
			t.Errorf("for %v: %v", other, err)
		}
	}
	if _, err := v.Verify(tok, tenant, contracts.ModeChangeRequestV1{}); !errors.Is(err, operator.ErrNotForThisRequest) {
		t.Errorf("the token changes a mode: %v", err)
	}
	clk.Advance(time.Minute)
	if _, err := v.VerifyOpen(tok, tenant, handoff); !errors.Is(err, operator.ErrInvalid) {
		t.Errorf("after its lifetime: %v", err)
	}
}

func TestEachTokenHasItsOwnOnceOnlyID(t *testing.T) {
	clk := clock.NewManual(epoch)
	dir := initialised(t)
	v := verifier(t, dir, "bench-operator-idp", clk)
	seen := map[string]bool{}
	for range 200 { // enough to meet both halves of the signature's range: only the low one is accepted
		got, err := v.VerifyOpen(token(t, dir, clk), tenant, handoff)
		if err != nil {
			t.Fatal(err)
		}
		seen[got.Operator.TokenID] = true
	}
	if len(seen) != 200 {
		t.Errorf("200 tokens have %d ids", len(seen))
	}
}

func TestACoreThatIsNotTheBenchmarksRefusesItsToken(t *testing.T) {
	clk := clock.NewManual(epoch)
	dir := initialised(t)
	if _, err := verifier(t, dir, "https://idp.example", clk).VerifyOpen(token(t, dir, clk), tenant, handoff); !errors.Is(err, operator.ErrInvalid) {
		t.Errorf("another issuer's core: %v", err)
	}
	if _, err := verifier(t, initialised(t), "bench-operator-idp", clk).VerifyOpen(token(t, dir, clk), tenant, handoff); !errors.Is(err, operator.ErrInvalid) {
		t.Errorf("the key of another stack: %v", err)
	}
}

func TestTheKeyIsMadeOnceForAStackAndOnlyItsOwnerReadsIt(t *testing.T) {
	dir := initialised(t)
	priv := filepath.Join(dir, "operator", "private.pem")
	first, err := os.ReadFile(priv)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := run([]string{"init", "-ttl=30s"}, dir, &out, clock.NewManual(epoch)); err != nil {
		t.Fatal(err)
	}
	again, err := os.ReadFile(priv)
	if err != nil || !bytes.Equal(first, again) {
		t.Errorf("a second set-up replaced the key a running stack knows (%v)", err)
	}
	for path, want := range map[string]os.FileMode{"operator": 0o700, "operator/private.pem": 0o600, "operator-keys": 0o755, "operator-keys/bench-operator-k1.pem": 0o644} {
		if info, err := os.Stat(filepath.Join(dir, path)); err != nil || info.Mode().Perm() != want {
			t.Errorf("%s: %v %v; want %v", path, info, err, want)
		}
	}
	if strings.Contains(out.String(), "PRIVATE") || strings.Contains(out.String(), strings.Split(string(first), "\n")[1]) {
		t.Error("the set-up prints key material")
	}
	parts := strings.Split(token(t, dir, clock.NewManual(epoch)), ".")
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	var c struct{ Iat, Exp int64 }
	if err != nil || json.Unmarshal(raw, &c) != nil || c.Exp-c.Iat != 30 {
		t.Errorf("the second set-up's lifetime is not used: %+v %v", c, err)
	}
}

func TestItOpensOnlyOneNamedHandoffAtATime(t *testing.T) {
	dir := initialised(t)
	for name, args := range map[string][]string{
		"nothing": nil, "a mode change": {"-action=mode.change", "-tenant=" + tenant, "-handoff=" + handoff}, "no action": {"-tenant=" + tenant, "-handoff=" + handoff},
		"no tenant": {"-action=handoff.open", "-handoff=" + handoff}, "no handoff": {"-action=handoff.open", "-tenant=" + tenant}, "a tenant of another form": asked("tenant", handoff),
		"a tenant with a line end": asked(tenant+"\n", handoff), "a decision": asked(tenant, "dec_SYNTH0001"), "a handoff with a line end": asked(tenant, handoff+"\n"),
		"a further word": append(asked(tenant, handoff), "more"), "a further setting": append(asked(tenant, handoff), "-sub=somebody"),
	} {
		var out bytes.Buffer
		if err := run(args, dir, &out, clock.NewManual(epoch)); err == nil || out.Len() > 0 {
			t.Errorf("%s: %v, %d bytes printed", name, err, out.Len())
		}
	}
}

// EXE-18 (A2209, INV-12): modeinit takes no operator's name, so the benchmark's modes are set by its synthetic operator, with one token for each setting of the committed file.
func TestItSignsTheSettingsOfAModesFileOneTokenEach(t *testing.T) {
	clk := clock.NewManual(epoch)
	dir := initialised(t)
	file := filepath.Join("..", "..", "..", "..", "synthetic", "modes", "bench_modes.synthetic.json")
	raw, err := os.ReadFile(file)
	var seeds []contracts.ModeChangeRequestV1
	if err != nil || json.Unmarshal(raw, &seeds) != nil || len(seeds) == 0 {
		t.Fatalf("%d settings, %v", len(seeds), err)
	}
	var out bytes.Buffer
	if err := run([]string{"-action=mode.change", "-tenant=" + tenant, "-modes-file=" + file}, dir, &out, clk); err != nil {
		t.Fatal(err)
	}
	tokens := strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n")
	if len(tokens) != len(seeds) {
		t.Fatalf("%d tokens for %d settings", len(tokens), len(seeds))
	}
	v, ids := verifier(t, dir, "bench-operator-idp", clk), map[string]bool{}
	for i, tok := range tokens {
		got, err := v.Verify(tok, tenant, seeds[i])
		if err != nil {
			t.Fatal(err)
		}
		if got.Operator.PrincipalID != "operator:op_synthetic_bench" || !slices.Equal(got.Operator.Permissions, []string{modes.PermissionModeChange}) || got.Operator.Assurance != modes.AssuranceSession {
			t.Errorf("%+v: only a policy that names the synthetic factor makes its login a step-up", got.Operator)
		}
		if _, err := v.Verify(tok, "ten_other", seeds[i]); !errors.Is(err, operator.ErrNotForThisRequest) {
			t.Errorf("another tenant: %v", err)
		}
		ids[got.Operator.TokenID] = true
	}
	if len(ids) != len(tokens) {
		t.Errorf("%d ids for %d tokens", len(ids), len(tokens))
	}
	for name, args := range map[string][]string{
		"no file": {"-action=mode.change", "-tenant=" + tenant}, "a file that is not there": {"-action=mode.change", "-tenant=" + tenant, "-modes-file=" + file + "x"},
		"a file that is no modes file": {"-action=mode.change", "-tenant=" + tenant, "-modes-file=main.go"}, "a handoff too": {"-action=mode.change", "-tenant=" + tenant, "-handoff=" + handoff, "-modes-file=" + file},
		"an opening with a file": append(asked(tenant, handoff), "-modes-file="+file), "a tenant of another form": {"-action=mode.change", "-tenant=tenant", "-modes-file=" + file},
	} {
		var out bytes.Buffer
		if err := run(args, dir, &out, clk); err == nil || out.Len() > 0 {
			t.Errorf("%s: %v, %d bytes printed", name, err, out.Len())
		}
	}
}

func TestTheLifetimeIsGivenAndNeverAboveTheCoresCeiling(t *testing.T) {
	for _, args := range [][]string{{"init"}, {"init", "-ttl=0s"}, {"init", "-ttl=-1s"}, {"init", "-ttl=500ms"}, {"init", "-ttl=1500ms"}, {"init", "-ttl=15m1s"}, {"init", "-ttl=60s", "more"}} {
		dir := t.TempDir()
		if err := run(args, dir, &bytes.Buffer{}, clock.NewManual(epoch)); err == nil {
			t.Errorf("%v was accepted", args)
		}
		if left, err := os.ReadDir(dir); err != nil || len(left) > 0 {
			t.Errorf("%v left %v (%v)", args, left, err)
		}
	}
}

func TestWithoutItsOwnKeyItSignsNothing(t *testing.T) {
	spoil := map[string]func(dir string) error{
		"never set up":          func(dir string) error { return os.RemoveAll(filepath.Join(dir, "operator")) },
		"a key others can read": func(dir string) error { return os.Chmod(filepath.Join(dir, "operator", "private.pem"), 0o640) },
		"a key that is none": func(dir string) error {
			return os.WriteFile(filepath.Join(dir, "operator", "private.pem"), []byte("x"), 0o600)
		},
		"no lifetime": func(dir string) error { return os.Remove(filepath.Join(dir, "operator", "ttl")) },
		"a lifetime too long": func(dir string) error {
			return os.WriteFile(filepath.Join(dir, "operator", "ttl"), []byte("1h"), 0o600)
		},
	}
	for name, change := range spoil {
		dir := initialised(t)
		if err := change(dir); err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		if err := run(asked(tenant, handoff), dir, &out, clock.NewManual(epoch)); err == nil || out.Len() > 0 || strings.Contains(err.Error(), "PRIVATE") {
			t.Errorf("%s: %v, %d bytes printed", name, err, out.Len())
		}
	}
}
