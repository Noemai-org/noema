package main

// TRU-22 (REQ-TRU-017, REQ-SEC-001; INV-12; AGENT-16): the settings of the mode route. They are all given or none: with none the process serves no mode route and changes no mode; with some it does not
// start, and the error names each missing setting and never a value. The step-up policy is the Founders' data and has no default: with none of it no raise is ever accepted. SYNTHETIC.

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"github.com/Noemai-org/noema/services/core/edge/session"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func modeEnv(t *testing.T) envMap {
	t.Helper()
	keys := t.TempDir()
	writeKey(t, keys, "k1.pem", elliptic.P256())
	evidence := t.TempDir()
	return envMap{
		EnvOperatorKeyDir: keys, EnvOperatorIssuer: "x-operator-idp", EnvOperatorMaxLifetimeSeconds: "600", EnvOperatorSkewSeconds: "30",
		EnvModeEvidenceDir: evidence, EnvPackDir: "/run/pack", EnvPackManifest: "manifest.json", EnvPackMaxBytes: "1048576",
	}
}

func writeKey(t *testing.T, dir, name string, curve elliptic.Curve) {
	t.Helper()
	k, err := ecdsa.GenerateKey(curve, rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(&k.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}), 0o444); err != nil {
		t.Fatal(err)
	}
}

func TestWithNoOperatorSettingsThereIsNoModeRoute(t *testing.T) { // AGENT-16
	got, err := loadModeSettings(Env{Getenv: full().get})
	if err != nil || got != nil {
		t.Fatalf("%+v %v", got, err)
	}
}

func TestAllTheOperatorSettingsAreGivenOrNoneAndEachMissingOneIsNamed(t *testing.T) { // AGENT-16
	good := modeEnv(t)
	got, err := loadModeSettings(Env{Getenv: good.get})
	if err != nil || got == nil {
		t.Fatalf("complete settings: %+v %v", got, err)
	}
	if got.maxLifetime != 10*time.Minute || got.skew != 30*time.Second || got.issuer != "x-operator-idp" || got.packs.MaxBytes != 1048576 {
		t.Errorf("%+v", got)
	}
	for name := range good {
		e := modeEnv(t)
		delete(e, name)
		_, err := loadModeSettings(Env{Getenv: e.get})
		if err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("without %s the error is %v; want it named", name, err)
		}
	}
}

func TestAnInvalidOperatorSettingNamesTheSettingAndNotTheValue(t *testing.T) {
	for name, bad := range map[string]string{
		EnvOperatorMaxLifetimeSeconds: "ten-minutes-secret", EnvOperatorSkewSeconds: "-1", EnvPackMaxBytes: "lots-secret", EnvOperatorIssuer: " padded-secret ",
	} {
		e := modeEnv(t)
		e[name] = bad
		_, err := loadModeSettings(Env{Getenv: e.get})
		if err == nil || !strings.Contains(err.Error(), name) || strings.Contains(err.Error(), bad) {
			t.Errorf("%s=%q: error %v; want it to name the setting and not the value", name, bad, err)
		}
	}
	e := modeEnv(t)
	e[EnvOperatorSkewSeconds] = "0"
	if got, err := loadModeSettings(Env{Getenv: e.get}); err != nil || got.skew != 0 {
		t.Errorf("a skew of zero allows no leeway and is valid: %+v %v", got, err)
	}
}

func TestTheStepUpPolicyIsAllOrNoneAndHasNoDefault(t *testing.T) { // AGENT-16, design note section 4
	none := modeEnv(t)
	got, err := loadModeSettings(Env{Getenv: none.get})
	if err != nil || got.policy.MaxAge != 0 || len(got.policy.AllowedAMR) != 0 {
		t.Fatalf("no policy: %+v %v", got.policy, err)
	}
	all := modeEnv(t)
	all[EnvOperatorStepUpMaxAgeSeconds], all[EnvOperatorStepUpAllowedAMR], all[EnvOperatorStepUpPossessionAMR] = "300", "pwd,hwk,otp", "hwk"
	got, err = loadModeSettings(Env{Getenv: all.get})
	if err != nil || got.policy.MaxAge != 5*time.Minute || len(got.policy.AllowedAMR) != 3 || len(got.policy.PossessionAMR) != 1 || got.policy.PossessionAMR[0] != "hwk" {
		t.Fatalf("a policy: %+v %v", got.policy, err)
	}
	for _, name := range []string{EnvOperatorStepUpMaxAgeSeconds, EnvOperatorStepUpAllowedAMR, EnvOperatorStepUpPossessionAMR} {
		e := modeEnv(t)
		e[EnvOperatorStepUpMaxAgeSeconds], e[EnvOperatorStepUpAllowedAMR], e[EnvOperatorStepUpPossessionAMR] = "300", "pwd,hwk", "hwk"
		delete(e, name)
		if _, err := loadModeSettings(Env{Getenv: e.get}); err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("without %s: %v", name, err)
		}
	}
	for name, v := range map[string]string{EnvOperatorStepUpAllowedAMR: "pwd,,hwk", EnvOperatorStepUpPossessionAMR: "hwk, otp"} {
		e := modeEnv(t)
		e[EnvOperatorStepUpMaxAgeSeconds], e[EnvOperatorStepUpAllowedAMR], e[EnvOperatorStepUpPossessionAMR] = "300", "pwd,hwk,otp", "hwk"
		e[name] = v
		if _, err := loadModeSettings(Env{Getenv: e.get}); err == nil || strings.Contains(err.Error(), v) {
			t.Errorf("%s=%q: %v", name, v, err)
		}
	}
}

func TestTheOperatorKeysAreReadByKidAndOnlyP256PublicKeysAreAccepted(t *testing.T) { // INV-12, REQ-SEC-001
	e := modeEnv(t)
	s, err := loadModeSettings(Env{Getenv: e.get})
	if err != nil {
		t.Fatal(err)
	}
	keys, err := loadOperatorKeys(Env{ReadDir: os.ReadDir, ReadFile: os.ReadFile}, s.keyDir)
	if err != nil || len(keys) != 1 || keys["k1"] == nil {
		t.Fatalf("%v %v", keys, err)
	}
	for name, setup := range map[string]func(dir string){
		"a key that is not P-256": func(dir string) { writeKey(t, dir, "k2.pem", elliptic.P384()) },
		"not a PEM":               func(dir string) { _ = os.WriteFile(filepath.Join(dir, "k2.pem"), []byte("not a key"), 0o444) },
		"a private key": func(dir string) {
			_ = os.WriteFile(filepath.Join(dir, "k2.pem"), pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: []byte{1}}), 0o444)
		},
		"a file that is not named for a kid": func(dir string) { writeKey(t, dir, "key one.pem", elliptic.P256()) },
		"a file of another kind":             func(dir string) { writeKey(t, dir, "k2.key", elliptic.P256()) },
		"a directory":                        func(dir string) { _ = os.Mkdir(filepath.Join(dir, "k2.pem"), 0o755) },
		"a link": func(dir string) {
			_ = os.Symlink(filepath.Join(dir, "k1.pem"), filepath.Join(dir, "k2.pem"))
		},
	} {
		d := t.TempDir()
		writeKey(t, d, "k1.pem", elliptic.P256())
		setup(d)
		if _, err := loadOperatorKeys(Env{ReadDir: os.ReadDir, ReadFile: os.ReadFile}, d); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := loadOperatorKeys(Env{ReadDir: os.ReadDir, ReadFile: os.ReadFile}, t.TempDir()); err == nil {
		t.Error("an empty key directory was accepted")
	}
}

func TestTheMainBuildsTheListenerWithTheModeRouteAndNoSettingsMeansNoRoute(t *testing.T) { // REQ-TRU-017, AGENT-16
	mr, err := modeRouteOf(Env{Getenv: full().get}, nil, settings{}, nil, nil)
	if err != nil || mr != nil {
		t.Fatalf("no settings must give a nil interface: %v %v", mr, err)
	}
	// with the settings loadSettings carries them
	e := modeEnv(t)
	for k, v := range full() {
		e[k] = v
	}
	s, err := loadSettings(Env{Getenv: e.get})
	if err != nil || s.modes == nil {
		t.Fatalf("%+v %v", s.modes, err)
	}
	// build hands the route to the listener: the composite literal of opslistener.Config in main.go names the field
	f, err := parser.ParseFile(token.NewFileSet(), "main.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	ast.Inspect(f, func(n ast.Node) bool {
		cl, ok := n.(*ast.CompositeLit)
		if !ok {
			return true
		}
		if sel, ok := cl.Type.(*ast.SelectorExpr); ok && sel.Sel.Name == "Config" {
			for _, el := range cl.Elts {
				if kv, ok := el.(*ast.KeyValueExpr); ok {
					if id, ok := kv.Key.(*ast.Ident); ok && id.Name == "Modes" {
						if v, ok := kv.Value.(*ast.Ident); ok && v.Name == "modeRoute" {
							found = true
						}
					}
				}
			}
		}
		return true
	})
	if !found {
		t.Fatal("build does not give the mode route to the listener")
	}
}

func TestTheOperatorTokenLifetimeIsHeldToTheSessionCeiling(t *testing.T) { // design note section 8: no revocation, so the lifetime is the window
	e := modeEnv(t)
	e[EnvOperatorMaxLifetimeSeconds] = strconv.Itoa(int(session.CeilingLifetime/time.Second) + 1)
	if _, err := loadModeSettings(Env{Getenv: e.get}); err == nil || !strings.Contains(err.Error(), EnvOperatorMaxLifetimeSeconds) {
		t.Fatalf("%v", err)
	}
	e[EnvOperatorMaxLifetimeSeconds] = strconv.Itoa(int(session.CeilingLifetime / time.Second))
	if _, err := loadModeSettings(Env{Getenv: e.get}); err != nil {
		t.Fatalf("the ceiling itself is allowed: %v", err)
	}
}

// A2116: the pack set is given whole or not at all, and half of it is named.
func TestThePackSetIsGivenWholeOrNotAtAll(t *testing.T) {
	both := modeEnv(t)
	both[EnvPackSetRoot], both[EnvPackSetManifests] = "/run/pack-set", "va@1=va/manifest.v3.json"
	if got, err := loadModeSettings(Env{Getenv: both.get}); err != nil || got.packs.SetRoot != "/run/pack-set" || got.packs.SetManifests != "va@1=va/manifest.v3.json" {
		t.Fatalf("%+v %v", got, err)
	}
	for _, name := range []string{EnvPackSetRoot, EnvPackSetManifests} {
		e := modeEnv(t)
		e[name] = both[name]
		if _, err := loadModeSettings(Env{Getenv: e.get}); err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("only %s: %v", name, err)
		}
	}
}
